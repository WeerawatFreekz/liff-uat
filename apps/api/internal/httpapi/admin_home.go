package httpapi

// Admin: Homepage banners and shelves, and their view / tap statistics.

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var shelfKinds = map[string]bool{
	"manual": true, "open_now": true, "upcoming": true, "ending_soon": true, "newest": true,
	"popular": true, "for_you": true,
}

type adminBanner struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	ImageURL   string     `json:"imageUrl"`
	CampaignID *string    `json:"campaignId"`
	StartsAt   *time.Time `json:"startsAt"`
	EndsAt     *time.Time `json:"endsAt"`
	Sort       int        `json:"sort"`
	Active     bool       `json:"active"`
	Views30    int        `json:"views30"` // last 30 days
	Clicks30   int        `json:"clicks30"`
}

type adminShelf struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Kind        string     `json:"kind"`
	MaxItems    int        `json:"maxItems"`
	StartsAt    *time.Time `json:"startsAt"`
	EndsAt      *time.Time `json:"endsAt"`
	Sort        int        `json:"sort"`
	Active      bool       `json:"active"`
	CampaignIDs []string   `json:"campaignIds"` // manual shelves, in order
	Views30     int        `json:"views30"`
	Clicks30    int        `json:"clicks30"`
}

const stats30 = `
	COALESCE((SELECT sum(views) FROM home_stats s WHERE s.item_id = x.id AND s.day > current_date - 30), 0),
	COALESCE((SELECT sum(clicks) FROM home_stats s WHERE s.item_id = x.id AND s.day > current_date - 30), 0)`

// GET /v1/admin/home
func (s *Server) adminHome(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := struct {
		Banners []adminBanner `json:"banners"`
		Shelves []adminShelf  `json:"shelves"`
	}{}
	rows, err := s.DB.Query(ctx, `SELECT x.id::text, x.title, x.image_url, x.campaign_id::text, x.starts_at, x.ends_at,
		x.sort, x.active,`+stats30+` FROM home_banners x ORDER BY x.sort, x.created_at`)
	if err == nil {
		out.Banners, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminBanner, error) {
			var b adminBanner
			return b, r.Scan(&b.ID, &b.Title, &b.ImageURL, &b.CampaignID, &b.StartsAt, &b.EndsAt, &b.Sort, &b.Active, &b.Views30, &b.Clicks30)
		})
	}
	if err == nil {
		rows, err = s.DB.Query(ctx, `SELECT x.id::text, x.title, x.kind, x.max_items, x.starts_at, x.ends_at, x.sort, x.active,
			ARRAY(SELECT i.campaign_id::text FROM home_shelf_items i WHERE i.shelf_id = x.id ORDER BY i.sort),`+stats30+`
			FROM home_shelves x ORDER BY x.sort, x.created_at`)
	}
	if err == nil {
		out.Shelves, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminShelf, error) {
			var sh adminShelf
			return sh, r.Scan(&sh.ID, &sh.Title, &sh.Kind, &sh.MaxItems, &sh.StartsAt, &sh.EndsAt, &sh.Sort, &sh.Active,
				&sh.CampaignIDs, &sh.Views30, &sh.Clicks30)
		})
	}
	if err != nil {
		s.internal(w, "admin home", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// Fields shared by banner and shelf create / update. Pointers: nil = unchanged.
type homeItemInput struct {
	Title    *string    `json:"title"`
	StartsAt *time.Time `json:"startsAt"`
	EndsAt   *time.Time `json:"endsAt"`
	Sort     *int       `json:"sort"`
	Active   *bool      `json:"active"`
	// Clear the dates (pointers cannot say "set to null").
	NoStart bool `json:"noStart"`
	NoEnd   bool `json:"noEnd"`
}

func (in *homeItemInput) check(create bool) string {
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		in.Title = &t
	}
	switch {
	case create && (in.Title == nil || *in.Title == ""), in.Title != nil && *in.Title == "":
		return "กรุณาใส่ชื่อ"
	case in.Title != nil && len([]rune(*in.Title)) > 120:
		return "ชื่อยาวเกิน 120 ตัวอักษร"
	case in.StartsAt != nil && in.EndsAt != nil && !in.EndsAt.After(*in.StartsAt):
		return "เวลาสิ้นสุดต้องอยู่หลังเวลาเริ่ม"
	}
	return ""
}

func (s *Server) homeWriteErr(w http.ResponseWriter, what string, err error) {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายการนี้")
	case errors.As(err, &pg) && pg.Code == "23503": // campaign does not exist
		writeErr(w, http.StatusBadRequest, "bad_request", "ไม่พบแคมเปญที่เลือก")
	case errors.As(err, &pg) && pg.Code == "23514":
		writeErr(w, http.StatusBadRequest, "bad_request", "เวลาสิ้นสุดต้องอยู่หลังเวลาเริ่ม")
	default:
		s.internal(w, what, err)
	}
}

// POST /v1/admin/home/banners and PATCH /v1/admin/home/banners/{id}
func (s *Server) adminSaveBanner(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	create := id == ""
	var in struct {
		homeItemInput
		ImageURL   *string `json:"imageUrl"`
		CampaignID *string `json:"campaignId"` // "" = picture only
	}
	if !readJSON(w, r, &in) {
		return
	}
	msg := in.check(create)
	switch {
	case msg != "":
	case create && (in.ImageURL == nil || *in.ImageURL == ""), in.ImageURL != nil && (*in.ImageURL == "" || !validImageURL(*in.ImageURL)):
		msg = "ลิงก์รูปต้องขึ้นต้นด้วย https://"
	case in.CampaignID != nil && *in.CampaignID != "" && !uuidRe.MatchString(*in.CampaignID):
		msg = "แคมเปญไม่ถูกต้อง"
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx := r.Context()
	setCampaign, campaign := in.CampaignID != nil, (*string)(nil)
	if setCampaign && *in.CampaignID != "" {
		campaign = in.CampaignID
	}
	var err error
	if create {
		err = s.DB.QueryRow(ctx, `
			INSERT INTO home_banners (title, image_url, campaign_id, starts_at, ends_at, sort, active)
			VALUES ($1, $2, $3, $4, $5, COALESCE($6, 0), COALESCE($7, true)) RETURNING id::text`,
			in.Title, in.ImageURL, campaign, in.StartsAt, in.EndsAt, in.Sort, in.Active).Scan(&id)
	} else {
		var tag pgconn.CommandTag
		tag, err = s.DB.Exec(ctx, `
			UPDATE home_banners SET
			  title       = COALESCE($2, title),
			  image_url   = COALESCE($3, image_url),
			  campaign_id = CASE WHEN $4 THEN $5::uuid ELSE campaign_id END,
			  starts_at   = CASE WHEN $6 THEN NULL ELSE COALESCE($7, starts_at) END,
			  ends_at     = CASE WHEN $8 THEN NULL ELSE COALESCE($9, ends_at) END,
			  sort        = COALESCE($10, sort),
			  active      = COALESCE($11, active)
			WHERE id = $1`,
			id, in.Title, in.ImageURL, setCampaign, campaign, in.NoStart, in.StartsAt, in.NoEnd, in.EndsAt, in.Sort, in.Active)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
	}
	if err != nil {
		s.homeWriteErr(w, "save banner", err)
		return
	}
	s.home.forget()
	s.auditAs(r, "home_banner_save", id, map[string]any{"create": create})
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// POST /v1/admin/home/shelves and PATCH /v1/admin/home/shelves/{id}
func (s *Server) adminSaveShelf(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	create := id == ""
	var in struct {
		homeItemInput
		Kind        *string  `json:"kind"`
		MaxItems    *int     `json:"maxItems"`
		CampaignIDs []string `json:"campaignIds"` // manual: replaces the list (nil = unchanged)
	}
	if !readJSON(w, r, &in) {
		return
	}
	msg := in.check(create)
	switch {
	case msg != "":
	case in.Kind != nil && !shelfKinds[*in.Kind]:
		msg = "ประเภท Shelf ไม่ถูกต้อง"
	case in.MaxItems != nil && (*in.MaxItems < 1 || *in.MaxItems > 50):
		msg = "จำนวนสูงสุดต้องอยู่ระหว่าง 1–50"
	case len(in.CampaignIDs) > 50:
		msg = "เลือกได้ไม่เกิน 50 แคมเปญ"
	}
	for _, c := range in.CampaignIDs {
		if !uuidRe.MatchString(c) {
			msg = "แคมเปญไม่ถูกต้อง"
		}
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if create {
			if err := tx.QueryRow(ctx, `
				INSERT INTO home_shelves (title, kind, max_items, starts_at, ends_at, sort, active)
				VALUES ($1, COALESCE($2, 'manual'), COALESCE($3, 12), $4, $5, COALESCE($6, 0), COALESCE($7, true))
				RETURNING id::text`,
				in.Title, in.Kind, in.MaxItems, in.StartsAt, in.EndsAt, in.Sort, in.Active).Scan(&id); err != nil {
				return err
			}
		} else {
			tag, err := tx.Exec(ctx, `
				UPDATE home_shelves SET
				  title     = COALESCE($2, title),
				  kind      = COALESCE($3, kind),
				  max_items = COALESCE($4, max_items),
				  starts_at = CASE WHEN $5 THEN NULL ELSE COALESCE($6, starts_at) END,
				  ends_at   = CASE WHEN $7 THEN NULL ELSE COALESCE($8, ends_at) END,
				  sort      = COALESCE($9, sort),
				  active    = COALESCE($10, active)
				WHERE id = $1`,
				id, in.Title, in.Kind, in.MaxItems, in.NoStart, in.StartsAt, in.NoEnd, in.EndsAt, in.Sort, in.Active)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
		}
		if in.CampaignIDs == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM home_shelf_items WHERE shelf_id = $1`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO home_shelf_items (shelf_id, campaign_id, sort)
			SELECT $1, c, n FROM unnest($2::uuid[]) WITH ORDINALITY AS t(c, n)
			ON CONFLICT DO NOTHING`, id, in.CampaignIDs)
		return err
	})
	if err != nil {
		s.homeWriteErr(w, "save shelf", err)
		return
	}
	s.home.forget()
	s.auditAs(r, "home_shelf_save", id, map[string]any{"create": create})
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// DELETE /v1/admin/home/{kind}/{id} (kind: banners | shelves). Statistics are kept.
func (s *Server) adminDeleteHomeItem(w http.ResponseWriter, r *http.Request) {
	table := map[string]string{"banners": "home_banners", "shelves": "home_shelves"}[r.PathValue("kind")]
	id := r.PathValue("id")
	if table == "" || !uuidRe.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายการนี้")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM `+table+` WHERE id = $1`, id)
	if err != nil {
		s.internal(w, "delete home item", err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายการนี้")
		return
	}
	s.home.forget()
	s.auditAs(r, "home_"+r.PathValue("kind")+"_delete", id, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /v1/admin/home/stats/{id}?days=30 — per day, for the shop's report.
func (s *Server) adminHomeStats(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days < 1 || days > 366 {
		days = 30
	}
	if !uuidRe.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายการนี้")
		return
	}
	type dayStat struct {
		Day    string `json:"day"`
		Views  int    `json:"views"`
		Clicks int    `json:"clicks"`
	}
	rows, err := s.DB.Query(r.Context(), `
		SELECT to_char(day, 'YYYY-MM-DD'), views, clicks FROM home_stats
		WHERE item_id = $1 AND day > current_date - $2::int ORDER BY day`, id, days)
	if err != nil {
		s.internal(w, "home stats", err)
		return
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dayStat, error) {
		var d dayStat
		return d, r.Scan(&d.Day, &d.Views, &d.Clicks)
	})
	if err != nil {
		s.internal(w, "home stats", err)
		return
	}
	if out == nil {
		out = []dayStat{}
	}
	writeJSON(w, http.StatusOK, out)
}
