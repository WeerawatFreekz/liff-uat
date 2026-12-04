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
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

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
	RedeemCode string `json:"redeemCode"`
}

type adminCampaign struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspaceId"`
	WorkspaceName string    `json:"workspaceName"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	ImageURL      string    `json:"imageUrl"`
	Capacity      int       `json:"capacity"`
	Granted       int       `json:"granted"`
	Queued        int64     `json:"queued"` // people who pressed the button (queue numbers handed out)
	OpensAt       time.Time `json:"opensAt"`
	ClosesAt      time.Time `json:"closesAt"`
	Status        string    `json:"status"` // draft | open | closed
	Phase         string    `json:"phase"`  // draft | upcoming | open | full | closed
	CreatedAt     time.Time `json:"createdAt"`
	RedeemDays    *int      `json:"redeemDays"` // coupon valid this many days after it was won; null = until the campaign closes
	Redeemed      int       `json:"redeemed"`   // coupons stamped used
}

func (s *Server) listWorkspaces(ctx context.Context) ([]adminWorkspace, error) {
	rows, err := s.DB.Query(ctx, `SELECT id::text, slug, name, redeem_code FROM workspaces ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminWorkspace, error) {
		var w adminWorkspace
		return w, r.Scan(&w.ID, &w.Slug, &w.Name, &w.RedeemCode)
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

const adminCampaignCols = `id::text, workspace_id::text, title, description, image_url, capacity,
	granted_count, opens_at, closes_at, status, created_at, redeem_days,
	(SELECT count(*) FROM claims x WHERE x.campaign_id = campaigns.id AND x.redeemed_at IS NOT NULL)`

func scanAdminCampaign(row pgx.Row, c *adminCampaign) error {
	return row.Scan(&c.ID, &c.WorkspaceID, &c.Title, &c.Description, &c.ImageURL, &c.Capacity,
		&c.Granted, &c.OpensAt, &c.ClosesAt, &c.Status, &c.CreatedAt, &c.RedeemDays, &c.Redeemed)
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

func validImageURL(u string) bool {
	if u == "" {
		return true
	}
	p, err := url.Parse(u)
	return err == nil && p.Scheme == "https" && p.Host != ""
}

// PATCH /v1/admin/workspaces/{ws}/campaigns/{id}
//
// Text, image, closing time and status can change at any time. Seats and the
// opening time are locked once anyone has queued: changing them then would
// make the queue unfair to people already in it.
func (s *Server) adminUpdateCampaign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title       *string    `json:"title"`
		Description *string    `json:"description"`
		ImageURL    *string    `json:"imageUrl"`
		Capacity    *int       `json:"capacity"`
		OpensAt     *time.Time `json:"opensAt"`
		ClosesAt    *time.Time `json:"closesAt"`
		Status      *string    `json:"status"`
		RedeemDays  *int       `json:"redeemDays"` // 0 = no limit (until the campaign closes)
	}
	if !readJSON(w, r, &in) {
		return
	}
	switch {
	case in.Title != nil && strings.TrimSpace(*in.Title) == "":
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาใส่ชื่อแคมเปญ")
		return
	case in.ImageURL != nil && !validImageURL(*in.ImageURL):
		writeErr(w, http.StatusBadRequest, "bad_request", "ลิงก์รูปต้องขึ้นต้นด้วย https://")
		return
	case in.Capacity != nil && *in.Capacity <= 0:
		writeErr(w, http.StatusBadRequest, "bad_request", "จำนวนสิทธิ์ต้องมากกว่า 0")
		return
	case in.Status != nil && *in.Status != "draft" && *in.Status != "open" && *in.Status != "closed":
		writeErr(w, http.StatusBadRequest, "bad_request", "สถานะไม่ถูกต้อง")
		return
	case in.RedeemDays != nil && (*in.RedeemDays < 0 || *in.RedeemDays > 3650):
		writeErr(w, http.StatusBadRequest, "bad_request", "อายุคูปองต้องอยู่ระหว่าง 1–3650 วัน")
		return
	}

	ctx := r.Context()
	wsID, id := r.PathValue("ws"), r.PathValue("id")
	queued, _ := s.Redis.Get(ctx, "q:{"+id+"}:seq").Int64()
	started := queued > 0
	if started && (in.Capacity != nil || in.OpensAt != nil) {
		writeErr(w, http.StatusConflict, "already_started", "มีคนเข้าคิวแล้ว แก้จำนวนสิทธิ์หรือเวลาเปิดไม่ได้")
		return
	}
	if started && in.Status != nil && *in.Status == "draft" {
		writeErr(w, http.StatusConflict, "already_started", "มีคนเข้าคิวแล้ว เปลี่ยนเป็นฉบับร่างไม่ได้")
		return
	}

	var c adminCampaign
	err := platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		return scanAdminCampaign(tx.QueryRow(ctx, `
			UPDATE campaigns SET
			  title       = COALESCE($3, title),
			  description = COALESCE($4, description),
			  image_url   = COALESCE($5, image_url),
			  capacity    = COALESCE($6, capacity),
			  opens_at    = COALESCE($7, opens_at),
			  closes_at   = COALESCE($8, closes_at),
			  status      = COALESCE($9, status),
			  redeem_days = CASE WHEN $10::int IS NULL THEN redeem_days ELSE NULLIF($10::int, 0) END
			WHERE id = $1 AND workspace_id = $2
			RETURNING `+adminCampaignCols,
			id, wsID, in.Title, in.Description, in.ImageURL, in.Capacity, in.OpensAt, in.ClosesAt, in.Status, in.RedeemDays), &c)
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแคมเปญนี้")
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
	s.auditAs(r, "campaign_update", id, changedFields(in.Title != nil, in.Description != nil, in.ImageURL != nil,
		in.Capacity != nil, in.OpensAt != nil, in.ClosesAt != nil, in.RedeemDays != nil, in.Status))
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
	State      string     `json:"state"` // ready | used | expired (granted only)
}

// $1 workspace, $2 filter: granted | full | used | unused | all.
const adminClaimSelect = `
	SELECT cl.id::text, cl.queue_no, cl.code, cl.status, u.display_name, u.phone_enc, cl.created_at,
	       ` + expiresSQL + `, cl.redeemed_at
	FROM claims cl
	JOIN users u ON u.id = cl.user_id
	JOIN campaigns c ON c.id = cl.campaign_id
	WHERE cl.workspace_id = $1 AND (
	      $2::text = 'all' OR cl.status = $2::text
	   OR ($2::text = 'used'   AND cl.status = 'granted' AND cl.redeemed_at IS NOT NULL)
	   OR ($2::text = 'unused' AND cl.status = 'granted' AND cl.redeemed_at IS NULL))`

func (s *Server) scanAdminClaim(row pgx.Row, c *adminClaim, now time.Time) error {
	var enc []byte
	if err := row.Scan(&c.ID, &c.QueueNo, &c.Code, &c.Status, &c.Name, &enc, &c.ClaimedAt, &c.ExpiresAt, &c.RedeemedAt); err != nil {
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
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแคมเปญนี้")
		return
	}
	if err != nil {
		s.internal(w, "list claims", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func changedFields(title, desc, image, capacity, opens, closes, redeemDays bool, status *string) map[string]any {
	var f []string
	for name, on := range map[string]bool{"title": title, "description": desc, "imageUrl": image,
		"capacity": capacity, "opensAt": opens, "closesAt": closes, "redeemDays": redeemDays} {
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
