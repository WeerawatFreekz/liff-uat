package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
)

type campaignView struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Conditions  string    `json:"conditions"`
	ImageURL    string    `json:"imageUrl"`
	ShopName    string    `json:"shopName"`
	ShopPrivate bool      `json:"shopPrivate,omitempty"` // the app shows this shop only
	ShareURL    string    `json:"shareUrl"`              // its page on the web, whose preview is share.go
	Capacity    int       `json:"capacity"`
	Remaining   int       `json:"remaining"`
	OpensAt     time.Time `json:"opensAt"`
	ClosesAt    time.Time `json:"closesAt"`
	Phase       string    `json:"phase"`     // upcoming | open | full | closed
	ClaimMode   string    `json:"claimMode"` // queue | instant
	Provinces   []string  `json:"provinces"` // where it can be used; empty = everywhere
	// Seats per branch: the customer chooses one and sees only its seats.
	// Capacity and Remaining are 0 then, so no screen can show the total.
	ByBranch bool         `json:"byBranch"`
	Branches []viewBranch `json:"branches"` // where it can be used; empty = not tied to branches
	Paused   bool         `json:"paused"`   // no coupon can be claimed for now (Admin, สถานะระบบ)
	Now      time.Time    `json:"now"`      // server time, so the countdown is not off by the phone's clock

	// Minutes to use it after claiming; 0 = until it closes.
	UseMinutes int `json:"useMinutes"`
	useTimer

	Badges []badgeTag `json:"badges,omitempty"` // of the shop, and why it has them

	Me *queue.State `json:"me,omitempty"`
}

type viewBranch struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Place     string `json:"place"`
	Quota     int    `json:"quota"` // 0 = shares the coupon's seats
	Remaining int    `json:"remaining"`
}

// campaignMeta is the part of a campaign the claim endpoint needs. It is
// cached in Redis for a few seconds so a burst of clicks does not become a
// burst of database queries.
type campaignMeta struct {
	Capacity int
	OpensAt  time.Time
	ClosesAt time.Time
	Status   string
	Mode     string // claim_mode: queue | instant
	ShopFull bool   // the shop takes no new claims now (trial.go)
	// Seats of each branch; nil = not per branch.
	Branches map[string]int
}

func (s *Server) loadMeta(ctx context.Context, id string) (campaignMeta, error) {
	key := "camp:" + id
	if v, err := s.Redis.HGetAll(ctx, key).Result(); err == nil && len(v) > 0 {
		c, _ := strconv.Atoi(v["cap"])
		o, _ := strconv.ParseInt(v["open"], 10, 64)
		cl, _ := strconv.ParseInt(v["close"], 10, 64)
		return campaignMeta{Capacity: c, OpensAt: time.Unix(o, 0), ClosesAt: time.Unix(cl, 0), Status: v["st"], Mode: v["mode"], ShopFull: v["sf"] == "1",
			Branches: parseSeats(v["br"])}, nil
	}
	var m campaignMeta
	var seats string
	err := s.DB.QueryRow(ctx,
		`SELECT capacity, opens_at, closes_at, status, claim_mode,
		        COALESCE((SELECT string_agg(branch_id || '=' || quota, ',') FROM campaign_branches
		                  WHERE campaign_id = campaigns.id AND quota IS NOT NULL), ''),
		        (SELECT `+shopFullSQL+` FROM workspaces w WHERE w.id = campaigns.workspace_id)
		 FROM campaigns WHERE id = $1`, id,
	).Scan(&m.Capacity, &m.OpensAt, &m.ClosesAt, &m.Status, &m.Mode, &seats, &m.ShopFull)
	if err != nil {
		return m, err
	}
	m.Branches = parseSeats(seats)
	pipe := s.Redis.TxPipeline()
	pipe.HSet(ctx, key, "cap", m.Capacity, "open", m.OpensAt.Unix(), "close", m.ClosesAt.Unix(), "st", m.Status, "mode", m.Mode, "br", seats, "sf", m.ShopFull)
	pipe.Expire(ctx, key, 10*time.Second)
	_, _ = pipe.Exec(ctx)
	return m, nil
}

// parseSeats reads "branch=seats,branch=seats"; "" = nil.
func parseSeats(s string) map[string]int {
	if s == "" {
		return nil
	}
	out := map[string]int{}
	for _, p := range strings.Split(s, ",") {
		id, n, _ := strings.Cut(p, "=")
		out[id], _ = strconv.Atoi(n)
	}
	return out
}

func phaseOf(now, opens, closes time.Time, status string, full bool) string {
	switch {
	case status == "closed" || !now.Before(closes):
		return "closed"
	case full:
		return "full"
	case now.Before(opens):
		return "upcoming"
	default:
		return "open"
	}
}

// GET /v1/campaigns/{id}
func (s *Server) getCampaign(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx := r.Context()
	row, err := s.campaigns.get(ctx, id, s.loadCampaignRow)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
			writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้")
			return
		}
		s.internal(w, "load campaign", err)
		return
	}
	lang := langOf(r)
	c := campaignView{
		ID: row.ID, Title: row.I18n.title(lang, row.Title), Description: row.I18n.description(lang, row.Description),
		Conditions: row.I18n.conditions(lang, row.Conditions), ImageURL: row.I18n.image(lang, row.ImageURL), ShopName: row.ShopI18n.title(lang, row.ShopName), ShopPrivate: row.ShopPrivate,
		ShareURL: s.WebURL + "/?c=" + row.ID,
		Capacity: row.Capacity, OpensAt: row.OpensAt, ClosesAt: row.ClosesAt, ClaimMode: row.ClaimMode, Provinces: row.Provinces,
		ByBranch: row.ByBranch, Branches: make([]viewBranch, len(row.Branches)), UseMinutes: row.UseMinutes, useTimer: row.useTimer,
		Badges: s.badges().coupon(row.ShopID, row.ID),
	}
	for i, b := range row.Branches {
		c.Branches[i] = viewBranch{ID: b.ID, Name: b.I18n.title(lang, b.Name), Place: b.PlaceI18n.title(lang, b.Place)}
		if b.Quota != nil {
			c.Branches[i].Quota, c.Branches[i].Remaining = *b.Quota, max(*b.Quota-b.Granted, 0)
		}
	}
	c.Paused = s.paused.Load()
	granted, status := row.Granted, row.Status
	c.Now = time.Now()
	c.Remaining = max(c.Capacity-granted, 0)

	var full bool
	if sess, ok := sessionFrom(r); ok {
		s.count("view", row.ID, claimSource(r))
		// "For you" shelf: remember what this person looks at. Off the
		// request path, and a failure only loses a recommendation.
		go func(user string) {
			c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			if err := recs.RecordView(c, s.Redis, user, row.ID); err != nil {
				s.Log.Warn("record view", "err", err)
			}
		}(sess.UserID)
		st, err := s.state(ctx, id, sess.UserID)
		if err == nil {
			c.Me = &st
			full = st.Full
		}
	} else {
		full, _ = s.Queue.IsFull(ctx, id)
	}
	c.Phase = phaseOf(c.Now, c.OpensAt, c.ClosesAt, status, full || row.ShopFull || c.Remaining == 0)
	if c.ByBranch {
		c.Capacity, c.Remaining = 0, 0
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) loadCampaignRow(ctx context.Context, id string) (campaignRow, error) {
	var r campaignRow
	err := s.DB.QueryRow(ctx, `
		SELECT id::text, title, description, conditions, image_url, capacity, granted_count, opens_at, closes_at, status, claim_mode, provinces, branch_quota, i18n, COALESCE(use_minutes, 0), COALESCE(timer_minutes, 0), timer_end,
		       (SELECT name FROM workspaces w WHERE w.id = campaigns.workspace_id), (SELECT i18n FROM workspaces w WHERE w.id = campaigns.workspace_id),
		       `+campaignBranchesSQL+`,
		       (SELECT `+shopFullSQL+` FROM workspaces w WHERE w.id = campaigns.workspace_id),
		       (SELECT private FROM workspaces w WHERE w.id = campaigns.workspace_id), workspace_id::text
		FROM campaigns WHERE id = $1`, id,
	).Scan(&r.ID, &r.Title, &r.Description, &r.Conditions, &r.ImageURL, &r.Capacity, &r.Granted, &r.OpensAt, &r.ClosesAt, &r.Status, &r.ClaimMode, &r.Provinces, &r.ByBranch, &r.I18n, &r.UseMinutes, &r.TimerMinutes, &r.TimerEnd, &r.ShopName, &r.ShopI18n, &r.Branches, &r.ShopFull, &r.ShopPrivate, &r.ShopID)
	return r, err
}

// forgetCampaign drops cached copies after an admin change. Other API
// instances catch up within campaignTTL.
func (s *Server) forgetCampaign(ctx context.Context, id string) {
	s.campaigns.forget(id)
	s.Redis.Del(ctx, "camp:"+id)
}

// POST /v1/campaigns/{id}/claim — the hot path. Queue campaigns: Redis only,
// no database; the worker decides. Instant campaigns: the seat is handed out
// here and the answer is the result (200 instead of 202).
func (s *Server) claim(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	if !sess.PhoneVerified {
		writeErr(w, http.StatusForbidden, "phone_required", "กรุณายืนยันเบอร์โทรศัพท์ก่อนรับสิทธิ์")
		return
	}
	if s.paused.Load() {
		writeErr(w, http.StatusServiceUnavailable, "claims_paused", claimsPausedText)
		return
	}
	id := r.PathValue("id")
	ctx := r.Context()
	if human, err := s.isHuman(ctx, sess.UserID); err != nil { // one Redis read; Cloudflare was asked earlier
		s.checkUnavailable(w, "claim human check", err)
		return
	} else if !human {
		writeHumanRequired(w)
		return
	}
	m, err := s.loadMeta(ctx, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้")
		return
	}
	now := time.Now()
	switch {
	case m.Status != "open" || !now.Before(m.ClosesAt):
		writeErr(w, http.StatusConflict, "closed", "คูปองนี้ปิดรับแล้ว")
		return
	case now.Before(m.OpensAt):
		writeErr(w, http.StatusConflict, "not_open", "ยังไม่ถึงเวลาเปิดรับสิทธิ์")
		return
	case m.ShopFull:
		// Before the queue, where "full" is kept: once the shop has a package
		// the same person can press again. One who holds a coupon sees it.
		st, err := s.state(ctx, id, sess.UserID)
		if err != nil {
			s.internal(w, "claim state", err)
			return
		}
		if st.Status == "" {
			st.Status, st.Full = queue.StatusFull, true
		}
		writeJSON(w, http.StatusOK, st)
		return
	}

	// Seats per branch: ?branch= is the one chosen. Otherwise it means nothing.
	branch, seats := "", m.Capacity
	if m.Branches != nil {
		var ok bool
		branch = r.URL.Query().Get("branch")
		if seats, ok = m.Branches[branch]; !ok {
			writeErr(w, http.StatusBadRequest, "branch_required", "กรุณาเลือกสาขา")
			return
		}
		if paused, err := s.branchPaused(ctx, branch); err != nil {
			s.internal(w, "branch paused", err)
			return
		} else if paused {
			writeErr(w, http.StatusConflict, "branch_paused", "สาขานี้ปิดชั่วคราว เลือกสาขาอื่น")
			return
		}
	}

	if m.Mode == "instant" {
		st, err := s.Queue.ClaimNow(ctx, s.DB, id, sess.UserID, claimSource(r), branch)
		if err != nil {
			s.internal(w, "claim now", err)
			return
		}
		if st.Status == queue.StatusGranted {
			s.countLinkClaim(r, id, sess.UserID)
		}
		writeJSON(w, http.StatusOK, st)
		return
	}

	// Exactly as many people as there are seats get into the queue, so a
	// place in it is a coupon; everyone after is told "full" right away.
	n, fresh, err := s.Queue.Enqueue(ctx, id, sess.UserID, claimSource(r), branch, seats, func() (queue.Seed, error) {
		return s.queueSeed(ctx, id)
	})
	if errors.Is(err, queue.ErrBranchFull) {
		writeJSON(w, http.StatusOK, queue.State{Status: queue.StatusBranchFull})
		return
	}
	if errors.Is(err, queue.ErrFull) {
		writeJSON(w, http.StatusOK, queue.State{Status: queue.StatusFull, Full: true})
		return
	}
	if err != nil {
		s.internal(w, "enqueue", err)
		return
	}
	if fresh {
		s.countLinkClaim(r, id, sess.UserID)
	}
	st, err := s.state(ctx, id, sess.UserID)
	if err != nil {
		st = queue.State{QueueNo: n, Status: queue.StatusQueued}
	}
	writeJSON(w, http.StatusAccepted, st)
}

// queueSeed: the seats a campaign has already given, overall and per branch.
func (s *Server) queueSeed(ctx context.Context, id string) (queue.Seed, error) {
	var sd queue.Seed
	var br, back []byte
	err := s.DB.QueryRow(ctx, `
		SELECT granted_count, released_count,
		       COALESCE((SELECT jsonb_object_agg(branch_id::text, granted) FROM campaign_branches
		                 WHERE campaign_id = c.id AND quota IS NOT NULL), '{}'),
		       COALESCE((SELECT jsonb_object_agg(branch_id::text, released) FROM campaign_branches
		                 WHERE campaign_id = c.id AND quota IS NOT NULL), '{}')
		FROM campaigns c WHERE id = $1`, id).Scan(&sd.Granted, &sd.Released, &br, &back)
	if err != nil {
		return sd, err
	}
	if err := json.Unmarshal(br, &sd.Branches); err != nil {
		return sd, err
	}
	return sd, json.Unmarshal(back, &sd.BranchReleased)
}

// GET /v1/campaigns/{id}/status — polled by the queue screen.
func (s *Server) claimStatus(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	st, err := s.state(r.Context(), r.PathValue("id"), sess.UserID)
	if err != nil {
		s.internal(w, "status", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// state reads the queue state from Redis, falling back to the stored
// result in Postgres (e.g. after Redis data was lost).
func (s *Server) state(ctx context.Context, campaignID, userID string) (queue.State, error) {
	st, err := s.Queue.State(ctx, campaignID, userID)
	if err != nil || st.Status != "" {
		return st, err
	}
	err = platform.WithUser(ctx, s.DB, userID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT `+queue.StatusSQL+`, queue_no, COALESCE(branch_id::text, '') FROM claims WHERE campaign_id = $1 AND user_id = $2`,
			campaignID, userID).Scan(&st.Status, &st.QueueNo, &st.Branch)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	return st, err
}

const badUseMinutes = "เวลาที่ต้องใช้หลังกดรับต้องอยู่ระหว่าง 1 นาที ถึง 3650 วัน"

func validUseMinutes(n int) bool { return n >= 0 && n <= 3650*1440 }

// Out of range stays out of range, whatever its size.
func daysToMinutes(d int) int { return max(-1, min(d, 3651)) * 1440 }

const longDescription = "รายละเอียดยาวได้ไม่เกิน 30,000 ตัวอักษร"
const longConditions = "เงื่อนไขยาวได้ไม่เกิน 30,000 ตัวอักษร"

// newCampaign: a coupon to create, from the form, a script or an import.
type newCampaign struct {
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Conditions  string       `json:"conditions"`
	ImageURL    string       `json:"imageUrl"`
	I18n        translations `json:"i18n"`
	Capacity    int          `json:"capacity"`
	OpensAt     time.Time    `json:"opensAt"`
	ClosesAt    time.Time    `json:"closesAt"`
	Status      string       `json:"status"`     // draft | open (default open)
	UseMinutes  int          `json:"useMinutes"` // to use it after claiming; 0 = until the campaign closes
	RedeemDays  int          `json:"redeemDays"` // the same in days, from before useMinutes
	ShowOnHome  *bool        `json:"showOnHome"` // default true
	Category    string       `json:"category"`
	ClaimMode   string       `json:"claimMode"` // queue (default) | instant
	Tags        []string     `json:"tags"`
	Series      string       `json:"series"`
	Provinces   []string     `json:"provinces"`
	// When given, they decide the provinces, and their seats the capacity.
	Branches []branchChoice `json:"branches"`
	codeSettings
	useSettings

	// Set by check: the code settings with their defaults.
	mode, prefix, shared, display string
	length                        int
	perBranch                     bool
	// Set by cleanUse; nil = shown at the shop.
	useMode, useURL *string
}

// check fills in defaults; it returns a message for the user.
func (c *newCampaign) check(s *Server) string {
	if msg := c.normalize(); msg != "" {
		return msg
	}
	// Defaults: 10 random characters, shown as QR + barcode + text.
	c.mode, c.prefix, c.length, c.shared, c.display = "random", "", defaultCodeLen, "", "all"
	if c.Mode != nil {
		c.mode = *c.Mode
	}
	if c.Prefix != nil {
		c.prefix = *c.Prefix
	}
	if c.Length != nil {
		c.length = *c.Length
	}
	if c.Shared != nil {
		c.shared = *c.Shared
	}
	if c.Display != nil {
		c.display = *c.Display
	}
	switch {
	case c.mode == "import" && c.Codes == nil:
		return "กรุณาเลือกไฟล์รหัสที่จะนำเข้า"
	case c.mode != "import" && c.Codes != nil:
		return "นำเข้ารหัสได้เฉพาะคูปองแบบนำเข้ารหัส"
	case c.mode == "shared" && c.shared == "":
		return "กรุณาใส่รหัสที่ใช้ร่วมกัน"
	case c.mode == "import":
		c.Capacity = len(c.Codes) // one seat per imported code
	}
	total, perBranch, msg := branchSeats(c.Branches)
	if msg != "" {
		return msg
	}
	c.perBranch = perBranch
	if perBranch && c.mode != "import" {
		c.Capacity = total
	}
	if c.Status == "" {
		c.Status = "open"
	}
	if c.Status != "draft" && c.Status != "open" {
		return "สถานะเริ่มต้นต้องเป็น draft หรือ open"
	}
	var ok bool
	c.Tags, msg = cleanWords(c.Tags, maxTags)
	if msg != "" {
		return "แท็ก: " + msg
	}
	if c.Tags == nil {
		c.Tags = []string{}
	}
	if c.Series, ok = cleanSeries(c.Series); !ok {
		return badSeries
	}
	if c.Provinces, ok = cleanProvinces(c.Provinces); !ok {
		return badProvince
	}
	if c.ClaimMode == "" {
		c.ClaimMode = "queue"
	}
	if !validClaimMode(c.ClaimMode) {
		return "วิธีรับสิทธิ์ต้องเป็น queue หรือ instant"
	}
	if !campaignCategories[c.Category] {
		return "หมวดหมู่ไม่ถูกต้อง"
	}
	if c.ConfirmBy != nil && !confirmBys[*c.ConfirmBy] {
		return badConfirmBy
	}
	if msg := c.badTimer(); msg != "" {
		return msg
	}
	if c.UseMinutes == 0 {
		c.UseMinutes = daysToMinutes(c.RedeemDays)
	}
	if !validUseMinutes(c.UseMinutes) {
		return badUseMinutes
	}
	if utf8.RuneCountInString(c.Description) > maxDescription {
		return longDescription
	}
	if utf8.RuneCountInString(c.Conditions) > maxDescription {
		return longConditions
	}
	if !s.validImageURL(c.ImageURL) {
		return s.imageURLMessage()
	}
	if msg := s.cleanI18n(c.I18n, maxI18nTitle, maxDescription); msg != "" {
		return msg
	}
	if c.Title == "" || c.Capacity <= 0 || !c.ClosesAt.After(c.OpensAt) {
		return "ต้องมีชื่อคูปอง จำนวนสิทธิ์มากกว่า 0 และเวลาปิดหลังเวลาเปิด"
	}
	return ""
}

// insert adds a checked coupon, without its pool of codes. tx must already be
// scoped to the workspace.
func (c *newCampaign) insert(ctx context.Context, tx pgx.Tx, wsID string) (id string, err error) {
	err = tx.QueryRow(ctx, `
		INSERT INTO campaigns (workspace_id, title, description, image_url, capacity, opens_at, closes_at, status, use_minutes,
		                       code_mode, code_prefix, code_length, shared_code, code_display, show_on_home, category, claim_mode, tags,
		                       series, provinces, i18n, use_mode, use_url, conditions, confirm_by, timer_minutes, timer_end)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9::int, 0), $10, $11, $12, $13, $14, COALESCE($15, true), $16, $17, $18, $19, $20, COALESCE($21::jsonb, '{}'),
		        COALESCE($22, 'qr'), COALESCE($23, ''), $24, COALESCE($25, 'both'), NULLIF($26::int, 0), COALESCE($27, 'used')) RETURNING id::text`,
		wsID, c.Title, c.Description, c.ImageURL, c.Capacity, c.OpensAt, c.ClosesAt, c.Status, c.UseMinutes,
		c.mode, c.prefix, c.length, c.shared, c.display, c.ShowOnHome, c.Category, c.ClaimMode, c.Tags, c.Series, c.Provinces, c.I18n,
		c.useMode, c.useURL, c.Conditions, c.ConfirmBy, c.TimerMinutes, c.TimerEnd,
	).Scan(&id)
	if err != nil {
		return "", err
	}
	if err := setBranches(ctx, tx, wsID, id, c.Branches, c.perBranch); err != nil {
		return "", err
	}
	return id, checkSeats(ctx, tx, id)
}

func (c *newCampaign) pool(ctx context.Context, tx pgx.Tx, wsID, id string) error {
	return rebuildPool(ctx, tx, id, wsID, c.mode, c.prefix, c.length, c.Capacity, c.Codes)
}

// POST /v1/admin/campaigns — the admin form, and scripts with ADMIN_TOKEN.
func (s *Server) adminCreateCampaign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		WorkspaceSlug string `json:"workspaceSlug"`
		WorkspaceName string `json:"workspaceName"`
		newCampaign
	}
	if !readJSONMax(w, r, &in, maxCodesBody) {
		return
	}
	if msg := in.check(s); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if in.WorkspaceSlug == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "ต้องมี workspaceSlug")
		return
	}
	if in.WorkspaceName == "" {
		in.WorkspaceName = in.WorkspaceSlug
	}
	ctx := r.Context()
	var msg string
	var err error
	if in.useMode, in.useURL, msg, err = s.cleanUse(ctx, in.useSettings, "qr", ""); err != nil {
		s.internal(w, "link domains", err)
		return
	} else if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	var wsID, id string
	if err := s.DB.QueryRow(ctx, `
		INSERT INTO workspaces (slug, name) VALUES ($1, $2)
		ON CONFLICT (slug) DO UPDATE SET name = workspaces.name
		RETURNING id::text`, in.WorkspaceSlug, in.WorkspaceName).Scan(&wsID); err != nil {
		s.internal(w, "upsert workspace", err)
		return
	}
	err = platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) (err error) {
		if id, err = in.insert(ctx, tx, wsID); err != nil {
			return err
		}
		return in.pool(ctx, tx, wsID, id)
	})
	if msg, ok := asBadInput(err); ok {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if err != nil {
		s.internal(w, "create campaign", err)
		return
	}
	s.home.forget()
	s.search.forget()
	s.auditAs(r, "campaign_create", id, map[string]any{"title": in.Title, "capacity": in.Capacity, "status": in.Status,
		"codeMode": in.mode, "claimMode": in.ClaimMode})
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "workspaceId": wsID})
}
