package httpapi

// Platform-owner admin endpoints, behind ADMIN_TOKEN (requireAdmin).
//
// Campaigns and claims are protected by row-level security per workspace, so
// every query here runs inside platform.WithWorkspace AND names the workspace
// in its WHERE clause: the public-read policy would otherwise also return
// other workspaces' published campaigns.

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

type adminWorkspace struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	// The code staff type on the customer's phone to mark a coupon used.
	RedeemCode string       `json:"redeemCode"`
	I18n       translations `json:"i18n"` // its name
	// Trial: the most coupons the shop may hand out in all; nil = no cap.
	ClaimCap    *int `json:"claimCap"`
	ClaimsTaken int  `json:"claimsTaken"` // handed out so far, all coupons
}

const adminWorkspaceCols = `id::text, slug, name, redeem_code, i18n, claim_cap, claims_taken`

func scanAdminWorkspace(row pgx.Row, w *adminWorkspace) error {
	return row.Scan(&w.ID, &w.Slug, &w.Name, &w.RedeemCode, &w.I18n, &w.ClaimCap, &w.ClaimsTaken)
}

type adminCampaign struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	WorkspaceName string    `json:"workspaceName"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	Conditions    string    `json:"conditions"`
	ImageURL      string    `json:"imageUrl"`
	Capacity      int       `json:"capacity"`
	Granted       int       `json:"granted"`
	Queued        int64     `json:"queued"` // people who pressed the button (queue numbers handed out)
	OpensAt       time.Time `json:"opensAt"`
	ClosesAt      time.Time `json:"closesAt"`
	Status        string    `json:"status"` // draft | open | closed
	Phase         string    `json:"phase"`  // draft | upcoming | open | full | closed
	CreatedAt     time.Time `json:"createdAt"`
	UseMinutes    *int      `json:"useMinutes"` // to use it after claiming; null = until the campaign closes
	Released      int       `json:"released"`   // claims not used in time, seats given back
	Redeemed      int       `json:"redeemed"`   // coupons stamped used

	CodeMode      string     `json:"codeMode"`    // random | shared | import
	CodePrefix    string     `json:"codePrefix"`  // random
	CodeLength    int        `json:"codeLength"`  // random: characters after the prefix
	SharedCode    string     `json:"sharedCode"`  // shared
	CodeDisplay   string     `json:"codeDisplay"` // all | qr | barcode | text
	CodesTotal    int        `json:"codesTotal"`  // codes in the pool
	CodesAssigned int        `json:"codesAssigned"`
	ShowOnHome    bool       `json:"showOnHome"` // listed on the LIFF Homepage shelves
	Boost         *boostInfo `json:"boost"`      // its level on the Homepage now; null = normal
	Category      string     `json:"category"`   // one of campaignCategories; "" = not set
	ClaimMode     string     `json:"claimMode"`  // queue | instant
	Tags          []string   `json:"tags"`       // extra words the campaign is found by in search
	Series        string     `json:"series"`     // the promotion it belongs to; "" = none
	Provinces     []string   `json:"provinces"`  // where it can be used; empty = everywhere

	ByBranch  bool             `json:"byBranch"` // seats per branch
	Branches  []campaignBranch `json:"branches"`
	I18n      translations     `json:"i18n"`
	UseMode   string           `json:"useMode"`   // qr | link | app (use_link.go)
	ConfirmBy string           `json:"confirmBy"` // both | code
	useTimer
	UseURL string `json:"useUrl"`
}

// Campaign categories (the admin form has the same list with Thai labels).
// Used by the Homepage "For you" shelf to find related campaigns.
func validClaimMode(m string) bool { return m == "queue" || m == "instant" }

var campaignCategories = map[string]bool{
	"": true, "food": true, "drink": true, "dessert": true, "beauty": true,
	"fashion": true, "travel": true, "lifestyle": true, "other": true,
}

func (s *Server) listWorkspaces(ctx context.Context) ([]adminWorkspace, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+adminWorkspaceCols+` FROM workspaces ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminWorkspace, error) {
		var w adminWorkspace
		return w, scanAdminWorkspace(r, &w)
	})
}

// GET /v1/admin/workspaces
func (s *Server) adminWorkspaces(w http.ResponseWriter, r *http.Request) {
	ws, err := s.listWorkspaces(r.Context())
	if err != nil {
		s.internal(w, "list workspaces", err)
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

const adminCampaignCols = `id::text, workspace_id::text, title, description, conditions, image_url, capacity,
	granted_count, opens_at, closes_at, status, created_at, use_minutes, released_count,
	(SELECT count(*) FROM claims x WHERE x.campaign_id = campaigns.id AND x.redeemed_at IS NOT NULL),
	code_mode, code_prefix, code_length, shared_code, code_display,
	(SELECT count(*) FROM coupon_codes p WHERE p.campaign_id = campaigns.id),
	(SELECT count(*) FROM coupon_codes p WHERE p.campaign_id = campaigns.id AND p.claim_id IS NOT NULL),
	show_on_home, category, claim_mode, tags, series, provinces, branch_quota, i18n, use_mode, use_url, confirm_by, COALESCE(timer_minutes, 0), timer_end, ` + boostCols + `, ` + campaignBranchesSQL

func scanAdminCampaign(row pgx.Row, c *adminCampaign) error {
	var level int
	var until *time.Time
	var by string
	err := row.Scan(&c.ID, &c.WorkspaceID, &c.Title, &c.Description, &c.Conditions, &c.ImageURL, &c.Capacity,
		&c.Granted, &c.OpensAt, &c.ClosesAt, &c.Status, &c.CreatedAt, &c.UseMinutes, &c.Released, &c.Redeemed,
		&c.CodeMode, &c.CodePrefix, &c.CodeLength, &c.SharedCode, &c.CodeDisplay, &c.CodesTotal, &c.CodesAssigned, &c.ShowOnHome, &c.Category, &c.ClaimMode, &c.Tags, &c.Series, &c.Provinces, &c.ByBranch, &c.I18n, &c.UseMode, &c.UseURL, &c.ConfirmBy, &c.TimerMinutes, &c.TimerEnd,
		&level, &until, &by, &c.Branches)
	c.Boost = boostOf(level, until, by)
	return err
}

// fillLive adds queue size from Redis and the phase shown in the list.
func (s *Server) fillLive(ctx context.Context, cs []adminCampaign) {
	if len(cs) == 0 {
		return
	}
	pipe := s.Redis.Pipeline()
	seqs := make([]*redis.StringCmd, len(cs))
	for i, c := range cs {
		seqs[i] = pipe.Get(ctx, "q:{"+c.ID+"}:seq")
	}
	_, _ = pipe.Exec(ctx) // a missing key just means nobody queued yet
	now := time.Now()
	for i := range cs {
		cs[i].Queued, _ = strconv.ParseInt(seqs[i].Val(), 10, 64)
		if cs[i].Status == "draft" {
			cs[i].Phase = "draft"
		} else {
			cs[i].Phase = phaseOf(now, cs[i].OpensAt, cs[i].ClosesAt, cs[i].Status, cs[i].Granted >= cs[i].Capacity)
		}
	}
}

// GET /v1/admin/campaigns — every campaign of every workspace, newest first.
func (s *Server) adminListCampaigns(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wss, err := s.listWorkspaces(ctx)
	if err != nil {
		s.internal(w, "list workspaces", err)
		return
	}
	out := []adminCampaign{}
	for _, ws := range wss {
		err := platform.WithWorkspace(ctx, s.DB, ws.ID, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT `+adminCampaignCols+`
				FROM campaigns WHERE workspace_id = $1 ORDER BY opens_at DESC LIMIT 200`, ws.ID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				c := adminCampaign{WorkspaceName: ws.Name}
				if err := scanAdminCampaign(rows, &c); err != nil {
					return err
				}
				out = append(out, c)
			}
			return rows.Err()
		})
		if err != nil {
			s.internal(w, "list campaigns", err)
			return
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].OpensAt.After(out[b].OpensAt) })
	s.fillLive(ctx, out)
	writeJSON(w, http.StatusOK, out)
}

// PATCH /v1/admin/workspaces/{ws}/campaigns/{id}
//
// Text, image, closing time, status and how the code is shown can change at
// any time. Seats, the opening time and how codes are made are locked once
// anyone has queued: changing them then would make the queue unfair to
// people already in it, or hand out codes the shop did not plan for.
func (s *Server) adminUpdateCampaign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title       *string      `json:"title"`
		Description *string      `json:"description"`
		Conditions  *string      `json:"conditions"`
		ImageURL    *string      `json:"imageUrl"`
		Capacity    *int         `json:"capacity"`
		OpensAt     *time.Time   `json:"opensAt"`
		ClosesAt    *time.Time   `json:"closesAt"`
		Status      *string      `json:"status"`
		UseMinutes  *int         `json:"useMinutes"` // 0 = no limit (until the campaign closes)
		RedeemDays  *int         `json:"redeemDays"` // the same in days, from a page opened before useMinutes
		ShowOnHome  *bool        `json:"showOnHome"`
		Category    *string      `json:"category"`
		ClaimMode   *string      `json:"claimMode"` // queue | instant
		Tags        *[]string    `json:"tags"`
		Series      *string      `json:"series"`
		Provinces   *[]string    `json:"provinces"`
		I18n        translations `json:"i18n"` // all of it; nil = unchanged
		// All of them; [] = not tied to branches.
		Branches *[]branchChoice `json:"branches"`
		codeSettings
		useSettings
	}
	if !readJSONMax(w, r, &in, maxCodesBody) {
		return
	}
	if msg := in.normalize(); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if in.UseMinutes == nil && in.RedeemDays != nil {
		n := daysToMinutes(*in.RedeemDays)
		in.UseMinutes = &n
	}
	switch {
	case in.Title != nil && strings.TrimSpace(*in.Title) == "":
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาใส่ชื่อคูปอง")
		return
	case in.Description != nil && utf8.RuneCountInString(*in.Description) > maxDescription:
		writeErr(w, http.StatusBadRequest, "bad_request", longDescription)
		return
	case in.Conditions != nil && utf8.RuneCountInString(*in.Conditions) > maxDescription:
		writeErr(w, http.StatusBadRequest, "bad_request", longConditions)
		return
	case in.ImageURL != nil && !s.validImageURL(*in.ImageURL):
		writeErr(w, http.StatusBadRequest, "bad_request", s.imageURLMessage())
		return
	case in.Capacity != nil && *in.Capacity <= 0:
		writeErr(w, http.StatusBadRequest, "bad_request", "จำนวนสิทธิ์ต้องมากกว่า 0")
		return
	case in.Status != nil && *in.Status != "draft" && *in.Status != "open" && *in.Status != "closed":
		writeErr(w, http.StatusBadRequest, "bad_request", "สถานะไม่ถูกต้อง")
		return
	case in.UseMinutes != nil && !validUseMinutes(*in.UseMinutes):
		writeErr(w, http.StatusBadRequest, "bad_request", badUseMinutes)
		return
	case in.ClaimMode != nil && !validClaimMode(*in.ClaimMode):
		writeErr(w, http.StatusBadRequest, "bad_request", "วิธีรับสิทธิ์ต้องเป็น queue หรือ instant")
		return
	case in.Category != nil && !campaignCategories[*in.Category]:
		writeErr(w, http.StatusBadRequest, "bad_request", "หมวดหมู่ไม่ถูกต้อง")
		return
	case in.ConfirmBy != nil && !confirmBys[*in.ConfirmBy]:
		writeErr(w, http.StatusBadRequest, "bad_request", badConfirmBy)
		return
	case in.badTimer() != "":
		writeErr(w, http.StatusBadRequest, "bad_request", in.badTimer())
		return
	}
	if msg := s.cleanI18n(in.I18n, maxI18nTitle, maxDescription); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	var tags []string
	if in.Tags != nil {
		var msg string
		if tags, msg = cleanWords(*in.Tags, maxTags); msg != "" {
			writeErr(w, http.StatusBadRequest, "bad_request", "แท็ก: "+msg)
			return
		}
		if tags == nil {
			tags = []string{}
		}
	}
	if in.Series != nil {
		v, ok := cleanSeries(*in.Series)
		if !ok {
			writeErr(w, http.StatusBadRequest, "bad_request", badSeries)
			return
		}
		in.Series = &v
	}
	var provinces []string // nil = leave as it is
	if in.Provinces != nil {
		var ok bool
		if provinces, ok = cleanProvinces(*in.Provinces); !ok {
			writeErr(w, http.StatusBadRequest, "bad_request", badProvince)
			return
		}
	}
	perBranch, branchTotal := false, 0
	if in.Branches != nil {
		var msg string
		if branchTotal, perBranch, msg = branchSeats(*in.Branches); msg != "" {
			writeErr(w, http.StatusBadRequest, "bad_request", msg)
			return
		}
	}
	codesChanged := in.Mode != nil || in.Prefix != nil || in.Length != nil || in.Shared != nil || in.Codes != nil

	ctx := r.Context()
	wsID, id := r.PathValue("ws"), r.PathValue("id")
	queued, _ := s.Redis.Get(ctx, "q:{"+id+"}:seq").Int64()
	started := queued > 0
	if started && (in.Capacity != nil || in.OpensAt != nil || codesChanged || in.ClaimMode != nil) {
		writeErr(w, http.StatusConflict, "already_started", "มีคนกดรับสิทธิ์แล้ว แก้จำนวนสิทธิ์ เวลาเปิด วิธีรับสิทธิ์ หรือวิธีสร้างรหัสไม่ได้")
		return
	}
	if started && in.Status != nil && *in.Status == "draft" {
		writeErr(w, http.StatusConflict, "already_started", "มีคนเข้าคิวแล้ว เปลี่ยนเป็นฉบับร่างไม่ได้")
		return
	}

	var c adminCampaign
	err := platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		var before adminCampaign
		if err := scanAdminCampaign(tx.QueryRow(ctx, `SELECT `+adminCampaignCols+`
			FROM campaigns WHERE id = $1 AND workspace_id = $2 FOR UPDATE`, id, wsID), &before); err != nil {
			return err
		}
		mode := before.CodeMode
		if in.Mode != nil {
			mode = *in.Mode
		}
		switch {
		case in.Codes != nil && mode != "import":
			return badInput{"นำเข้ารหัสได้เฉพาะคูปองแบบนำเข้ารหัส"}
		case in.Codes != nil:
			n := len(in.Codes)
			in.Capacity = &n // one seat per imported code
		case mode == "import" && in.Capacity != nil:
			return badInput{"แบบนำเข้ารหัส จำนวนสิทธิ์เท่ากับจำนวนรหัสในไฟล์"}
		case mode == "import" && before.CodeMode != "import":
			return badInput{"กรุณาเลือกไฟล์รหัสที่จะนำเข้า"}
		}
		// Shared seats: branches can come and go. Seats of a branch are fixed
		// once anyone has pressed, like the coupon's.
		if in.Branches != nil && started && (before.ByBranch || perBranch) {
			return badInput{"มีคนกดรับสิทธิ์แล้ว แก้สาขาหรือจำนวนสิทธิ์ต่อสาขาไม่ได้"}
		}
		if perBranch && mode != "import" {
			in.Capacity = &branchTotal
		}
		useMode, useURL, msg, err := s.cleanUse(ctx, in.useSettings, before.UseMode, before.UseURL)
		if err != nil {
			return err
		} else if msg != "" {
			return badInput{msg}
		}

		if err := scanAdminCampaign(tx.QueryRow(ctx, `
			UPDATE campaigns SET
			  title        = COALESCE($3, title),
			  description  = COALESCE($4, description),
			  image_url    = COALESCE($5, image_url),
			  capacity     = COALESCE($6, capacity),
			  opens_at     = COALESCE($7, opens_at),
			  closes_at    = COALESCE($8, closes_at),
			  status       = COALESCE($9, status),
			  shop_stopped = shop_stopped AND $9::text IS NULL,
			  use_minutes  = CASE WHEN $10::int IS NULL THEN use_minutes ELSE NULLIF($10::int, 0) END,
			  code_mode    = COALESCE($11, code_mode),
			  code_prefix  = COALESCE($12, code_prefix),
			  code_length  = COALESCE($13, code_length),
			  shared_code  = COALESCE($14, shared_code),
			  code_display = COALESCE($15, code_display),
			  show_on_home = COALESCE($16, show_on_home),
			  category     = COALESCE($17, category),
			  claim_mode   = COALESCE($18, claim_mode),
			  tags         = COALESCE($19, tags),
			  series       = COALESCE($20, series),
			  provinces    = COALESCE($21, provinces),
			  i18n         = COALESCE($22::jsonb, i18n),
			  use_mode     = COALESCE($23, use_mode),
			  use_url      = COALESCE($24, use_url),
			  conditions   = COALESCE($25, conditions),
			  confirm_by   = COALESCE($26, confirm_by),
			  timer_minutes = CASE WHEN $27::int IS NULL THEN timer_minutes ELSE NULLIF($27::int, 0) END,
			  timer_end    = COALESCE($28, timer_end)
			WHERE id = $1 AND workspace_id = $2
			RETURNING `+adminCampaignCols,
			id, wsID, in.Title, in.Description, in.ImageURL, in.Capacity, in.OpensAt, in.ClosesAt, in.Status, in.UseMinutes,
			in.Mode, in.Prefix, in.Length, in.Shared, in.Display, in.ShowOnHome, in.Category, in.ClaimMode, tags,
			in.Series, provinces, in.I18n, useMode, useURL, in.Conditions, in.ConfirmBy, in.TimerMinutes, in.TimerEnd), &c); err != nil {
			return err
		}

		if in.Branches != nil {
			if err := setBranches(ctx, tx, wsID, id, *in.Branches, perBranch); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE campaigns SET every_branch = false WHERE id = $1`, id); err != nil {
				return err // the branches named are the ones it works at
			}
		} else if in.Provinces != nil {
			if err := syncProvinces(ctx, tx, wsID); err != nil { // branches decide, if there are any
				return err
			}
		}
		if err := checkSeats(ctx, tx, id); err != nil {
			return err
		}
		rebuild := false
		switch c.CodeMode {
		case "shared":
			if c.SharedCode == "" {
				return badInput{"กรุณาใส่รหัสที่ใช้ร่วมกัน"}
			}
			rebuild = before.CodeMode != "shared" // drop the old pool
		case "import":
			rebuild = in.Codes != nil
		case "random":
			rebuild = in.Mode != nil || in.Prefix != nil || in.Length != nil || in.Capacity != nil
		}
		if rebuild {
			if err := rebuildPool(ctx, tx, id, wsID, c.CodeMode, c.CodePrefix, c.CodeLength, c.Capacity, in.Codes); err != nil {
				return err
			}
		}
		return scanAdminCampaign(tx.QueryRow(ctx, `SELECT `+adminCampaignCols+` FROM campaigns WHERE id = $1`, id), &c)
	})
	if msg, ok := asBadInput(err); ok {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้")
		return
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23514" { // CHECK constraint
		writeErr(w, http.StatusBadRequest, "bad_request", "เวลาปิดต้องอยู่หลังเวลาเปิด")
		return
	}
	if err != nil {
		s.internal(w, "update campaign", err)
		return
	}
	s.forgetCampaign(ctx, id)
	s.home.forget()
	s.search.forget()
	extra := in.codeSettings.changed()
	if in.ShowOnHome != nil {
		extra = append(extra, "showOnHome")
	}
	if in.Category != nil {
		extra = append(extra, "category")
	}
	if in.ClaimMode != nil {
		extra = append(extra, "claimMode")
	}
	if in.UseMode != nil || in.UseURL != nil {
		extra = append(extra, "use")
	}
	if in.TimerMinutes != nil || in.TimerEnd != nil {
		extra = append(extra, "useTimer")
	}
	if in.Tags != nil {
		extra = append(extra, "tags")
	}
	if in.Series != nil {
		extra = append(extra, "series")
	}
	if in.Provinces != nil {
		extra = append(extra, "provinces")
	}
	if in.I18n != nil {
		extra = append(extra, "i18n")
	}
	if in.Conditions != nil {
		extra = append(extra, "conditions")
	}
	if in.Branches != nil {
		extra = append(extra, "branches")
	}
	s.auditAs(r, "campaign_update", id, changedFields(in.Title != nil, in.Description != nil, in.ImageURL != nil,
		in.Capacity != nil, in.OpensAt != nil, in.ClosesAt != nil, in.UseMinutes != nil, in.Status,
		extra...))
	list := []adminCampaign{c}
	s.fillLive(ctx, list)
	writeJSON(w, http.StatusOK, list[0])
}

type adminClaim struct {
	ID         string     `json:"id"`
	QueueNo    int64      `json:"queueNo"`
	Code       string     `json:"code"`
	Status     string     `json:"status"`
	Name       string     `json:"name"`
	Phone      string     `json:"phone"` // masked: 081-XXX-5678
	ClaimedAt  time.Time  `json:"claimedAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	RedeemedAt *time.Time `json:"redeemedAt"`
	State      string     `json:"state"`    // ready | used | expired (granted only)
	TimedOut   bool       `json:"timedOut"` // expired because it was not used in time after claiming
	// Where it was used; "" = not known.
	UsedProvince string `json:"usedProvince"`
	Branch       string `json:"branch"`     // chosen when claiming; "" = none
	UsedBranch   string `json:"usedBranch"` // "" = not known
	UsedHow      string `json:"usedHow"`    // redemption_events.method of the last "used"; "" = not known
	// Being used now: its time (use_timer.go) runs until then.
	UsingUntil *time.Time `json:"usingUntil"`
	SeatKept   bool       `json:"seatKept"` // timed out, and its seat does not go back to the coupon
}

// $1 workspace, $2 filter: granted | full | used | unused | timeout | all.
const adminClaimSelect = `
	SELECT cl.id::text, cl.queue_no, cl.code, cl.status, u.display_name, u.phone_enc, cl.created_at,
	       ` + expiresSQL + `, ` + redeemedSQL + `, ` + limitedSQL + `, cl.used_province,
	       COALESCE((SELECT name FROM branches WHERE id = cl.branch_id), ''),
	       COALESCE((SELECT name FROM branches WHERE id = cl.used_branch_id), ''),
	       CASE WHEN cl.redeemed_at IS NULL THEN '' ELSE COALESCE((SELECT e.method FROM redemption_events e
	            WHERE e.claim_id = cl.id AND e.action = 'used' ORDER BY e.id DESC LIMIT 1), '') END,
	       CASE WHEN cl.use_started_at IS NOT NULL THEN COALESCE(cl.auto_used_at, cl.expires_at) END, cl.seat_kept
	FROM claims cl
	JOIN users u ON u.id = cl.user_id
	JOIN campaigns c ON c.id = cl.campaign_id
	WHERE cl.workspace_id = $1 AND (
	      $2::text = 'all' OR cl.status = $2::text
	   OR ($2::text = 'used'   AND cl.status = 'granted' AND cl.redeemed_at IS NOT NULL)
	   OR ($2::text = 'unused' AND cl.status = 'granted' AND cl.redeemed_at IS NULL AND ` + expiresSQL + ` > now())
	   OR ($2::text = 'timeout' AND cl.status = 'granted' AND cl.redeemed_at IS NULL AND cl.expires_at <= now()))`

func (s *Server) scanAdminClaim(row pgx.Row, c *adminClaim, now time.Time) error {
	var enc []byte
	if err := row.Scan(&c.ID, &c.QueueNo, &c.Code, &c.Status, &c.Name, &enc, &c.ClaimedAt, &c.ExpiresAt, &c.RedeemedAt, &c.TimedOut, &c.UsedProvince,
		&c.Branch, &c.UsedBranch, &c.UsedHow, &c.UsingUntil, &c.SeatKept); err != nil {
		return err
	}
	c.Phone = "-"
	if len(enc) > 0 {
		if e164, err := s.Phone.Decrypt(enc); err == nil {
			c.Phone = phone.Mask(e164)
		}
	}
	if c.Status == "granted" {
		c.State = couponState(c.RedeemedAt, c.ExpiresAt, now)
	}
	c.TimedOut = c.TimedOut && c.State == "expired"
	c.SeatKept = c.SeatKept && c.TimedOut
	if c.State != "ready" {
		c.UsingUntil = nil
	}
	return nil
}

// GET /v1/admin/workspaces/{ws}/campaigns/{id}/claims?status=granted
func (s *Server) adminClaims(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wsID, id := r.PathValue("ws"), r.PathValue("id")
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "granted"
	}
	now := time.Now()
	out := []adminClaim{}
	err := platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, adminClaimSelect+`
			AND cl.campaign_id = $3 ORDER BY cl.queue_no LIMIT 2000`, wsID, status, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c adminClaim
			if err := s.scanAdminClaim(rows, &c, now); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	if isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้")
		return
	}
	if err != nil {
		s.internal(w, "list claims", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func changedFields(title, desc, image, capacity, opens, closes, useMinutes bool, status *string, extra ...string) map[string]any {
	f := extra
	for name, on := range map[string]bool{"title": title, "description": desc, "imageUrl": image,
		"capacity": capacity, "opensAt": opens, "closesAt": closes, "useMinutes": useMinutes} {
		if on {
			f = append(f, name)
		}
	}
	sort.Strings(f)
	d := map[string]any{"fields": f}
	if status != nil {
		d["status"] = *status
	}
	return d
}
