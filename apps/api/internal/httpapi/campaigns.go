package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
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
	Phase       string    `json:"phase"` // upcoming | open | full | closed
	Now         time.Time `json:"now"`   // server time, so the countdown is not off by the phone's clock

	Me *queue.State `json:"me,omitempty"`
}

// campaignMeta is the part of a campaign the claim endpoint needs. It is
// cached in Redis for a few seconds so a burst of clicks does not become a
// burst of database queries.
type campaignMeta struct {
	Capacity int
	OpensAt  time.Time
	ClosesAt time.Time
	Status   string
}

func (s *Server) loadMeta(ctx context.Context, id string) (campaignMeta, error) {
	key := "camp:" + id
	if v, err := s.Redis.HGetAll(ctx, key).Result(); err == nil && len(v) > 0 {
		c, _ := strconv.Atoi(v["cap"])
		o, _ := strconv.ParseInt(v["open"], 10, 64)
		cl, _ := strconv.ParseInt(v["close"], 10, 64)
		return campaignMeta{Capacity: c, OpensAt: time.Unix(o, 0), ClosesAt: time.Unix(cl, 0), Status: v["st"]}, nil
	}
	var m campaignMeta
	err := s.DB.QueryRow(ctx,
		`SELECT capacity, opens_at, closes_at, status FROM campaigns WHERE id = $1`, id,
	).Scan(&m.Capacity, &m.OpensAt, &m.ClosesAt, &m.Status)
	if err != nil {
		return m, err
	}
	pipe := s.Redis.TxPipeline()
	pipe.HSet(ctx, key, "cap", m.Capacity, "open", m.OpensAt.Unix(), "close", m.ClosesAt.Unix(), "st", m.Status)
	pipe.Expire(ctx, key, 10*time.Second)
	_, _ = pipe.Exec(ctx)
	return m, nil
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
		Capacity: row.Capacity, OpensAt: row.OpensAt, ClosesAt: row.ClosesAt,
	}
	granted, status := row.Granted, row.Status
	c.Now = time.Now()
	c.Remaining = max(c.Capacity-granted, 0)

	var full bool
	if sess, ok := sessionFrom(r); ok {
		st, err := s.state(ctx, id, sess.UserID)
		if err == nil {
			c.Me = &st
			full = st.Full
		}
	} else {
		full, _ = s.Queue.IsFull(ctx, id)
	}
	c.Phase = phaseOf(c.Now, c.OpensAt, c.ClosesAt, status, full || c.Remaining == 0)
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) loadCampaignRow(ctx context.Context, id string) (campaignRow, error) {
	var r campaignRow
	err := s.DB.QueryRow(ctx, `
		SELECT id::text, title, description, image_url, capacity, granted_count, opens_at, closes_at, status
		FROM campaigns WHERE id = $1`, id,
	).Scan(&r.ID, &r.Title, &r.Description, &r.ImageURL, &r.Capacity, &r.Granted, &r.OpensAt, &r.ClosesAt, &r.Status)
	return r, err
}

// forgetCampaign drops cached copies after an admin change. Other API
// instances catch up within campaignTTL.
func (s *Server) forgetCampaign(ctx context.Context, id string) {
	s.campaigns.forget(id)
	s.Redis.Del(ctx, "camp:"+id)
}

// POST /v1/campaigns/{id}/claim — the hot path: Redis only, no database.
func (s *Server) claim(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	if !sess.PhoneVerified {
		writeErr(w, http.StatusForbidden, "phone_required", "กรุณายืนยันเบอร์โทรศัพท์ก่อนรับสิทธิ์")
		return
	}
	id := r.PathValue("id")
	ctx := r.Context()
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

	// Accept up to twice the seats into the queue; later arrivals cannot get
	// a seat anyway, so they are told "full" right away.
	limit := m.Capacity*2 + 50
	n, _, err := s.Queue.Enqueue(ctx, id, sess.UserID, limit)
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
			`SELECT status, queue_no FROM claims WHERE campaign_id = $1 AND user_id = $2`,
			campaignID, userID).Scan(&st.Status, &st.QueueNo)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	return st, err
}

type myClaim struct {
	CampaignID string    `json:"campaignId"`
	Title      string    `json:"title"`
	ImageURL   string    `json:"imageUrl"`
	QueueNo    int64     `json:"queueNo"`
	ClaimedAt  time.Time `json:"claimedAt"`
	ClosesAt   time.Time `json:"closesAt"`
}

// GET /v1/me/claims — seats the user has won, across all shops.
func (s *Server) myClaims(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	out := []myClaim{}
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT c.id::text, c.title, c.image_url, cl.queue_no, cl.created_at, c.closes_at
			FROM claims cl JOIN campaigns c ON c.id = cl.campaign_id
			WHERE cl.user_id = $1 AND cl.status = 'granted'
			ORDER BY cl.created_at DESC LIMIT 100`, sess.UserID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m myClaim
			if err := rows.Scan(&m.CampaignID, &m.Title, &m.ImageURL, &m.QueueNo, &m.ClaimedAt, &m.ClosesAt); err != nil {
				return err
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	if err != nil {
		s.internal(w, "my claims", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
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
		Status        string    `json:"status"` // draft | open (default open)
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Status == "" {
		in.Status = "open"
	}
	if in.Status != "draft" && in.Status != "open" {
		writeErr(w, http.StatusBadRequest, "bad_request", "สถานะเริ่มต้นต้องเป็น draft หรือ open")
		return
	}
	if !validImageURL(in.ImageURL) {
		writeErr(w, http.StatusBadRequest, "bad_request", "ลิงก์รูปต้องขึ้นต้นด้วย https://")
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
		return tx.QueryRow(ctx, `
			INSERT INTO campaigns (workspace_id, title, description, image_url, capacity, opens_at, closes_at, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id::text`,
			wsID, in.Title, in.Description, in.ImageURL, in.Capacity, in.OpensAt, in.ClosesAt, in.Status,
		).Scan(&id)
	})
	if err != nil {
		s.internal(w, "create campaign", err)
		return
	}
	s.auditAs(r, "campaign_create", id, map[string]any{"title": in.Title, "capacity": in.Capacity, "status": in.Status})
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "workspaceId": wsID})
}
