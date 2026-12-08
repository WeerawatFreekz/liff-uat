package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
)

type campaignView struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	ImageURL    string    `json:"imageUrl"`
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
	Now      time.Time    `json:"now"`      // server time, so the countdown is not off by the phone's clock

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
	// Seats of each branch; nil = not per branch.
	Branches map[string]int
}

func (s *Server) loadMeta(ctx context.Context, id string) (campaignMeta, error) {
	key := "camp:" + id
	if v, err := s.Redis.HGetAll(ctx, key).Result(); err == nil && len(v) > 0 {
		c, _ := strconv.Atoi(v["cap"])
		o, _ := strconv.ParseInt(v["open"], 10, 64)
		cl, _ := strconv.ParseInt(v["close"], 10, 64)
		return campaignMeta{Capacity: c, OpensAt: time.Unix(o, 0), ClosesAt: time.Unix(cl, 0), Status: v["st"], Mode: v["mode"],
			Branches: parseSeats(v["br"])}, nil
	}
	var m campaignMeta
	var seats string
	err := s.DB.QueryRow(ctx,
		`SELECT capacity, opens_at, closes_at, status, claim_mode,
		        COALESCE((SELECT string_agg(branch_id || '=' || quota, ',') FROM campaign_branches
		                  WHERE campaign_id = campaigns.id AND quota IS NOT NULL), '')
		 FROM campaigns WHERE id = $1`, id,
	).Scan(&m.Capacity, &m.OpensAt, &m.ClosesAt, &m.Status, &m.Mode, &seats)
	if err != nil {
		return m, err
	}
	m.Branches = parseSeats(seats)
	pipe := s.Redis.TxPipeline()
	pipe.HSet(ctx, key, "cap", m.Capacity, "open", m.OpensAt.Unix(), "close", m.ClosesAt.Unix(), "st", m.Status, "mode", m.Mode, "br", seats)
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
			writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแคมเปญนี้")
			return
		}
		s.internal(w, "load campaign", err)
		return
	}
	c := campaignView{
		ID: row.ID, Title: row.Title, Description: row.Description, ImageURL: row.ImageURL,
		Capacity: row.Capacity, OpensAt: row.OpensAt, ClosesAt: row.ClosesAt, ClaimMode: row.ClaimMode, Provinces: row.Provinces,
		ByBranch: row.ByBranch, Branches: make([]viewBranch, len(row.Branches)),
	}
	for i, b := range row.Branches {
		c.Branches[i] = viewBranch{ID: b.ID, Name: b.Name, Place: b.Place}
		if b.Quota != nil {
			c.Branches[i].Quota, c.Branches[i].Remaining = *b.Quota, max(*b.Quota-b.Granted, 0)
		}
	}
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
	c.Phase = phaseOf(c.Now, c.OpensAt, c.ClosesAt, status, full || c.Remaining == 0)
	if c.ByBranch {
		c.Capacity, c.Remaining = 0, 0
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) loadCampaignRow(ctx context.Context, id string) (campaignRow, error) {
	var r campaignRow
	err := s.DB.QueryRow(ctx, `
		SELECT id::text, title, description, image_url, capacity, granted_count, opens_at, closes_at, status, claim_mode, provinces, branch_quota,
		       `+campaignBranchesSQL+`
		FROM campaigns WHERE id = $1`, id,
	).Scan(&r.ID, &r.Title, &r.Description, &r.ImageURL, &r.Capacity, &r.Granted, &r.OpensAt, &r.ClosesAt, &r.Status, &r.ClaimMode, &r.Provinces, &r.ByBranch, &r.Branches)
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
	id := r.PathValue("id")
	ctx := r.Context()
	if !s.isHuman(ctx, sess.UserID) { // one Redis read; Cloudflare was asked earlier
		writeHumanRequired(w)
		return
	}
	m, err := s.loadMeta(ctx, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแคมเปญนี้")
		return
	}
	now := time.Now()
	switch {
	case m.Status != "open" || !now.Before(m.ClosesAt):
		writeErr(w, http.StatusConflict, "closed", "แคมเปญนี้ปิดรับแล้ว")
		return
	case now.Before(m.OpensAt):
		writeErr(w, http.StatusConflict, "not_open", "ยังไม่ถึงเวลาเปิดรับสิทธิ์")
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
	}

	if m.Mode == "instant" {
		st, err := s.Queue.ClaimNow(ctx, s.DB, id, sess.UserID, claimSource(r), branch)
		if err != nil {
			s.internal(w, "claim now", err)
			return
		}
		writeJSON(w, http.StatusOK, st)
		return
	}

	// Accept up to twice the seats into the queue; later arrivals cannot get
	// a seat anyway, so they are told "full" right away.
	limit := seats*2 + 50
	n, _, err := s.Queue.Enqueue(ctx, id, sess.UserID, claimSource(r), branch, limit)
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
	st, err := s.state(ctx, id, sess.UserID)
	if err != nil {
		st = queue.State{QueueNo: n, Status: queue.StatusQueued}
	}
	writeJSON(w, http.StatusAccepted, st)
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
			`SELECT status, queue_no, COALESCE(branch_id::text, '') FROM claims WHERE campaign_id = $1 AND user_id = $2`,
			campaignID, userID).Scan(&st.Status, &st.QueueNo, &st.Branch)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	return st, err
}

// POST /v1/admin/campaigns — temporary way to create campaigns during UAT,
// until the Admin console has a form. Requires ADMIN_TOKEN.
func (s *Server) adminCreateCampaign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		WorkspaceSlug string    `json:"workspaceSlug"`
		WorkspaceName string    `json:"workspaceName"`
		Title         string    `json:"title"`
		Description   string    `json:"description"`
		ImageURL      string    `json:"imageUrl"`
		Capacity      int       `json:"capacity"`
		OpensAt       time.Time `json:"opensAt"`
		ClosesAt      time.Time `json:"closesAt"`
		Status        string    `json:"status"`     // draft | open (default open)
		RedeemDays    int       `json:"redeemDays"` // 0 = coupon usable until the campaign closes
		ShowOnHome    *bool     `json:"showOnHome"` // default true
		Category      string    `json:"category"`
		ClaimMode     string    `json:"claimMode"` // queue (default) | instant
		Tags          []string  `json:"tags"`
		Series        string    `json:"series"`
		Provinces     []string  `json:"provinces"`
		// When given, they decide the provinces, and their seats the capacity.
		Branches []branchChoice `json:"branches"`
		codeSettings
	}
	if !readJSONMax(w, r, &in, maxCodesBody) {
		return
	}
	if msg := in.normalize(); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	// Defaults: 10 random characters, shown as QR + barcode + text.
	mode, prefix, length, shared, display := "random", "", defaultCodeLen, "", "all"
	if in.Mode != nil {
		mode = *in.Mode
	}
	if in.Prefix != nil {
		prefix = *in.Prefix
	}
	if in.Length != nil {
		length = *in.Length
	}
	if in.Shared != nil {
		shared = *in.Shared
	}
	if in.Display != nil {
		display = *in.Display
	}
	switch {
	case mode == "import" && in.Codes == nil:
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาเลือกไฟล์รหัสที่จะนำเข้า")
		return
	case mode != "import" && in.Codes != nil:
		writeErr(w, http.StatusBadRequest, "bad_request", "นำเข้ารหัสได้เฉพาะแคมเปญแบบนำเข้ารหัส")
		return
	case mode == "shared" && shared == "":
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาใส่รหัสที่ใช้ร่วมกัน")
		return
	case mode == "import":
		in.Capacity = len(in.Codes) // one seat per imported code
	}
	branchTotal, perBranch, branchMsg := branchSeats(in.Branches)
	if branchMsg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", branchMsg)
		return
	}
	if perBranch && mode != "import" {
		in.Capacity = branchTotal
	}
	if in.Status == "" {
		in.Status = "open"
	}
	if in.Status != "draft" && in.Status != "open" {
		writeErr(w, http.StatusBadRequest, "bad_request", "สถานะเริ่มต้นต้องเป็น draft หรือ open")
		return
	}
	tags, msg := cleanWords(in.Tags, maxTags)
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "แท็ก: "+msg)
		return
	}
	if tags == nil {
		tags = []string{}
	}
	series, ok := cleanSeries(in.Series)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", badSeries)
		return
	}
	provinces, ok := cleanProvinces(in.Provinces)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_request", badProvince)
		return
	}
	if in.ClaimMode == "" {
		in.ClaimMode = "queue"
	}
	if !validClaimMode(in.ClaimMode) {
		writeErr(w, http.StatusBadRequest, "bad_request", "วิธีรับสิทธิ์ต้องเป็น queue หรือ instant")
		return
	}
	if !campaignCategories[in.Category] {
		writeErr(w, http.StatusBadRequest, "bad_request", "หมวดหมู่ไม่ถูกต้อง")
		return
	}
	if in.RedeemDays < 0 || in.RedeemDays > 3650 {
		writeErr(w, http.StatusBadRequest, "bad_request", "อายุคูปองต้องอยู่ระหว่าง 1–3650 วัน")
		return
	}
	if !s.validImageURL(in.ImageURL) {
		writeErr(w, http.StatusBadRequest, "bad_request", s.imageURLMessage())
		return
	}
	if in.WorkspaceSlug == "" || in.Title == "" || in.Capacity <= 0 || !in.ClosesAt.After(in.OpensAt) {
		writeErr(w, http.StatusBadRequest, "bad_request", "ต้องมี workspaceSlug, title, capacity > 0 และ closesAt หลัง opensAt")
		return
	}
	if in.WorkspaceName == "" {
		in.WorkspaceName = in.WorkspaceSlug
	}
	ctx := r.Context()
	var wsID, id string
	if err := s.DB.QueryRow(ctx, `
		INSERT INTO workspaces (slug, name) VALUES ($1, $2)
		ON CONFLICT (slug) DO UPDATE SET name = workspaces.name
		RETURNING id::text`, in.WorkspaceSlug, in.WorkspaceName).Scan(&wsID); err != nil {
		s.internal(w, "upsert workspace", err)
		return
	}
	err := platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO campaigns (workspace_id, title, description, image_url, capacity, opens_at, closes_at, status, redeem_days,
			                       code_mode, code_prefix, code_length, shared_code, code_display, show_on_home, category, claim_mode, tags,
			                       series, provinces)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9::int, 0), $10, $11, $12, $13, $14, COALESCE($15, true), $16, $17, $18, $19, $20) RETURNING id::text`,
			wsID, in.Title, in.Description, in.ImageURL, in.Capacity, in.OpensAt, in.ClosesAt, in.Status, in.RedeemDays,
			mode, prefix, length, shared, display, in.ShowOnHome, in.Category, in.ClaimMode, tags, series, provinces,
		).Scan(&id); err != nil {
			return err
		}
		if err := setBranches(ctx, tx, wsID, id, in.Branches, perBranch); err != nil {
			return err
		}
		if err := checkSeats(ctx, tx, id); err != nil {
			return err
		}
		return rebuildPool(ctx, tx, id, wsID, mode, prefix, length, in.Capacity, in.Codes)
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
		"codeMode": mode, "claimMode": in.ClaimMode})
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "workspaceId": wsID})
}
