package httpapi

// Admin: Homepage banners and shelves, and their view / tap statistics.

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var shelfKinds = map[string]bool{
	"manual": true, "open_now": true, "upcoming": true, "ending_soon": true, "newest": true,
	"popular": true, "for_you": true, "wallet": true,
	"series_cards": true, "series": true, "category_cards": true, "category": true, "shops": true,
}

type adminBanner struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	ImageURL    string       `json:"imageUrl"`
	Target      string       `json:"target"` // none | coupon | coupons | series
	CampaignID  *string      `json:"campaignId"`
	CampaignIDs []string     `json:"campaignIds"` // coupons, in order
	Series      string       `json:"series"`
	StartsAt    *time.Time   `json:"startsAt"`
	EndsAt      *time.Time   `json:"endsAt"`
	Sort        int          `json:"sort"`
	Active      bool         `json:"active"`
	I18n        translations `json:"i18n"`
	Views30     int          `json:"views30"` // last 30 days
	Clicks30    int          `json:"clicks30"`
}

type adminShelf struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Kind        string       `json:"kind"`
	MaxItems    int          `json:"maxItems"`
	StartsAt    *time.Time   `json:"startsAt"`
	EndsAt      *time.Time   `json:"endsAt"`
	Sort        int          `json:"sort"`
	Active      bool         `json:"active"`
	CampaignIDs []string     `json:"campaignIds"` // manual shelves, in order
	Series      []string     `json:"series"`      // series_cards (none = all), series (one)
	Category    string       `json:"category"`
	Buttons     []homeButton `json:"buttons"` // category_cards; null = one per category
	I18n        translations `json:"i18n"`
	Views30     int          `json:"views30"`
	Clicks30    int          `json:"clicks30"`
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
	rows, err := s.DB.Query(ctx, `SELECT x.id::text, x.title, x.image_url, x.target, x.campaign_id::text,
		ARRAY(SELECT i.campaign_id::text FROM home_banner_items i WHERE i.banner_id = x.id ORDER BY i.sort),
		x.series, x.starts_at, x.ends_at, x.sort, x.active, x.i18n,`+stats30+` FROM home_banners x ORDER BY x.sort, x.created_at`)
	if err == nil {
		out.Banners, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminBanner, error) {
			var b adminBanner
			return b, r.Scan(&b.ID, &b.Title, &b.ImageURL, &b.Target, &b.CampaignID, &b.CampaignIDs, &b.Series,
				&b.StartsAt, &b.EndsAt, &b.Sort, &b.Active, &b.I18n, &b.Views30, &b.Clicks30)
		})
	}
	if err == nil {
		rows, err = s.DB.Query(ctx, `SELECT x.id::text, x.title, x.kind, x.max_items, x.starts_at, x.ends_at, x.sort, x.active,
			ARRAY(SELECT i.campaign_id::text FROM home_shelf_items i WHERE i.shelf_id = x.id ORDER BY i.sort),
			x.series, x.category, x.buttons, x.i18n,`+stats30+`
			FROM home_shelves x ORDER BY x.sort, x.created_at`)
	}
	if err == nil {
		out.Shelves, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminShelf, error) {
			var sh adminShelf
			return sh, r.Scan(&sh.ID, &sh.Title, &sh.Kind, &sh.MaxItems, &sh.StartsAt, &sh.EndsAt, &sh.Sort, &sh.Active,
				&sh.CampaignIDs, &sh.Series, &sh.Category, &sh.Buttons, &sh.I18n, &sh.Views30, &sh.Clicks30)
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
	Title    *string      `json:"title"`
	StartsAt *time.Time   `json:"startsAt"`
	EndsAt   *time.Time   `json:"endsAt"`
	Sort     *int         `json:"sort"`
	Active   *bool        `json:"active"`
	I18n     translations `json:"i18n"`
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
		writeErr(w, http.StatusBadRequest, "bad_request", "ไม่พบคูปองที่เลือก")
	case errors.As(err, &pg) && pg.Code == "23514":
		writeErr(w, http.StatusBadRequest, "bad_request", "เวลาสิ้นสุดต้องอยู่หลังเวลาเริ่ม")
	default:
		s.internal(w, what, err)
	}
}

const maxPicked = 50

func checkPicked(ids []string) string {
	if len(ids) > maxPicked {
		return "เลือกได้ไม่เกิน 50 คูปอง"
	}
	for _, id := range ids {
		if !uuidRe.MatchString(id) {
			return "คูปองไม่ถูกต้อง"
		}
	}
	return ""
}

// Where a banner leads. Target nil = unchanged; otherwise the whole answer is
// replaced, so nothing of the old one stays behind.
type bannerTarget struct {
	Target      *string  `json:"target"`     // none | coupon | coupons | series
	CampaignID  *string  `json:"campaignId"` // coupon
	CampaignIDs []string `json:"campaignIds"`
	Series      string   `json:"series"`
}

// check also drops what the chosen target does not use.
func (t *bannerTarget) check() string {
	if t.Target == nil {
		if t.CampaignID == nil {
			return ""
		}
		// An admin page opened before targets existed: "" = picture only.
		kind := "coupon"
		if *t.CampaignID == "" {
			kind = "none"
		}
		t.Target = &kind
	}
	out := bannerTarget{Target: t.Target}
	msg := ""
	switch *t.Target {
	case "none":
	case "coupon":
		if t.CampaignID == nil || !uuidRe.MatchString(*t.CampaignID) {
			msg = "กรุณาเลือกคูปอง"
		}
		out.CampaignID = t.CampaignID
	case "coupons":
		if msg = checkPicked(t.CampaignIDs); len(t.CampaignIDs) == 0 {
			msg = "กรุณาเลือกคูปองอย่างน้อย 1 ใบ"
		}
		out.CampaignIDs = t.CampaignIDs
	case "series":
		name, ok := cleanSeries(t.Series)
		if !ok && name != nearKey {
			msg = badSeries
		} else if name == "" {
			msg = "กรุณาเลือกแคมเปญ"
		}
		out.Series = name
	default:
		msg = "ปลายทางของแบนเนอร์ไม่ถูกต้อง"
	}
	*t = out
	return msg
}

// POST /v1/admin/home/banners and PATCH /v1/admin/home/banners/{id}
func (s *Server) adminSaveBanner(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	create := id == ""
	var in struct {
		homeItemInput
		bannerTarget
		ImageURL *string `json:"imageUrl"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	msg := in.homeItemInput.check(create)
	if msg == "" {
		msg = s.cleanI18n(in.I18n, maxI18nTitle, 0)
	}
	switch {
	case msg != "":
	case create && (in.ImageURL == nil || *in.ImageURL == ""), in.ImageURL != nil && (*in.ImageURL == "" || !s.validImageURL(*in.ImageURL)):
		msg = s.imageURLMessage()
	default:
		msg = in.bannerTarget.check()
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if create {
			if err := tx.QueryRow(ctx, `
				INSERT INTO home_banners (title, image_url, starts_at, ends_at, sort, active, i18n)
				VALUES ($1, $2, $3, $4, COALESCE($5, (SELECT max(sort) + 10 FROM home_banners), 0), COALESCE($6, true), COALESCE($7::jsonb, '{}')) RETURNING id::text`,
				in.Title, in.ImageURL, in.StartsAt, in.EndsAt, in.Sort, in.Active, in.I18n).Scan(&id); err != nil {
				return err
			}
		} else {
			tag, err := tx.Exec(ctx, `
				UPDATE home_banners SET
				  title     = COALESCE($2, title),
				  image_url = COALESCE($3, image_url),
				  starts_at = CASE WHEN $4 THEN NULL ELSE COALESCE($5, starts_at) END,
				  ends_at   = CASE WHEN $6 THEN NULL ELSE COALESCE($7, ends_at) END,
				  sort      = COALESCE($8, sort),
				  active    = COALESCE($9, active),
				  i18n      = COALESCE($10::jsonb, i18n)
				WHERE id = $1`,
				id, in.Title, in.ImageURL, in.NoStart, in.StartsAt, in.NoEnd, in.EndsAt, in.Sort, in.Active, in.I18n)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
		}
		if in.Target == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE home_banners SET target = $2, campaign_id = $3, series = $4 WHERE id = $1`,
			id, in.Target, in.CampaignID, in.Series); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM home_banner_items WHERE banner_id = $1`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO home_banner_items (banner_id, campaign_id, sort)
			SELECT $1, c, n FROM unnest($2::uuid[]) WITH ORDINALITY AS t(c, n)
			ON CONFLICT DO NOTHING`, id, in.CampaignIDs)
		return err
	})
	if err != nil {
		s.homeWriteErr(w, "save banner", err)
		return
	}
	s.home.forget()
	s.auditAs(r, "home_banner_save", id, map[string]any{"create": create})
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// cleanSeriesList: names as they are kept on coupons, each once.
func cleanSeriesList(in []string) ([]string, string) {
	if len(in) > maxPicked {
		return nil, "เลือกได้ไม่เกิน 50 แคมเปญ"
	}
	out := []string{}
	for _, v := range in {
		name, ok := cleanSeries(v)
		if !ok && name != nearKey {
			return nil, badSeries
		}
		if name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, ""
}

// POST /v1/admin/home/shelves and PATCH /v1/admin/home/shelves/{id}
func (s *Server) adminSaveShelf(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	create := id == ""
	var in struct {
		homeItemInput
		Kind        *string         `json:"kind"`
		MaxItems    *int            `json:"maxItems"`
		CampaignIDs []string        `json:"campaignIds"` // manual: replaces the list (nil = unchanged)
		Series      []string        `json:"series"`      // series_cards, series (nil = unchanged)
		Category    *string         `json:"category"`
		Buttons     json.RawMessage `json:"buttons"` // category_cards: absent = unchanged, null = one per category
	}
	if !readJSON(w, r, &in) {
		return
	}
	msg := in.check(create)
	if msg == "" {
		msg = s.cleanI18n(in.I18n, maxI18nTitle, 0)
	}
	switch {
	case msg != "":
	case in.Kind != nil && !shelfKinds[*in.Kind]:
		msg = "ประเภท Shelf ไม่ถูกต้อง"
	case in.MaxItems != nil && (*in.MaxItems < 1 || *in.MaxItems > 50):
		msg = "จำนวนสูงสุดต้องอยู่ระหว่าง 1–50"
	case in.Category != nil && !campaignCategories[*in.Category]:
		msg = "หมวดหมู่ไม่ถูกต้อง"
	case in.Kind != nil && *in.Kind == "category" && (in.Category == nil || *in.Category == ""):
		msg = "กรุณาเลือกหมวดหมู่"
	default:
		msg = checkPicked(in.CampaignIDs)
	}
	if msg == "" && in.Series != nil {
		in.Series, msg = cleanSeriesList(in.Series)
	}
	if msg == "" && in.Kind != nil && *in.Kind == "series" && (len(in.Series) == 0 || in.Series[0] == nearKey) {
		msg = "กรุณาเลือกแคมเปญ"
	}
	var setButtons bool
	var buttons []homeButton
	if msg == "" {
		setButtons, buttons, msg = s.cleanButtons(in.Buttons)
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if create {
			if err := tx.QueryRow(ctx, `
				INSERT INTO home_shelves (title, kind, max_items, starts_at, ends_at, sort, active, series, category, i18n, buttons)
				VALUES ($1, COALESCE($2, 'manual'), COALESCE($3, 12), $4, $5, COALESCE($6, (SELECT max(sort) + 10 FROM home_shelves), 0), COALESCE($7, true),
				        COALESCE($8::text[], '{}'), COALESCE($9, ''), COALESCE($10::jsonb, '{}'), $11::jsonb)
				RETURNING id::text`,
				in.Title, in.Kind, in.MaxItems, in.StartsAt, in.EndsAt, in.Sort, in.Active, in.Series, in.Category, in.I18n, jsonOrNull(buttons)).Scan(&id); err != nil {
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
				  active    = COALESCE($10, active),
				  series    = COALESCE($11::text[], series),
				  category  = COALESCE($12, category),
				  i18n      = COALESCE($13::jsonb, i18n),
				  buttons   = CASE WHEN $14 THEN $15::jsonb ELSE buttons END
				WHERE id = $1`,
				id, in.Title, in.Kind, in.MaxItems, in.NoStart, in.StartsAt, in.NoEnd, in.EndsAt, in.Sort, in.Active,
				in.Series, in.Category, in.I18n, setButtons, jsonOrNull(buttons))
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

// PUT /v1/admin/home/{kind}/order (kind: banners | shelves) with every id of
// that kind, top first. A list that is not exactly the current one is refused,
// so an admin working from an old page cannot drop or reorder what someone
// else just added.
func (s *Server) adminOrderHome(w http.ResponseWriter, r *http.Request) {
	table := map[string]string{"banners": "home_banners", "shelves": "home_shelves"}[r.PathValue("kind")]
	if table == "" {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายการนี้")
		return
	}
	var in struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.IDs == nil {
		in.IDs = []string{}
	}
	for _, id := range in.IDs {
		if !uuidRe.MatchString(id) {
			writeErr(w, http.StatusBadRequest, "bad_request", "รายการไม่ถูกต้อง")
			return
		}
	}
	ctx := r.Context()
	stale := false
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var same bool
		if err := tx.QueryRow(ctx, `
			WITH cur AS (SELECT id FROM `+table+` FOR UPDATE)
			SELECT (SELECT count(*) FROM cur) = cardinality($1::uuid[])
			   AND (SELECT count(DISTINCT x) FROM unnest($1::uuid[]) x) = cardinality($1::uuid[])
			   AND NOT EXISTS (SELECT 1 FROM unnest($1::uuid[]) x WHERE x NOT IN (SELECT id FROM cur))`,
			in.IDs).Scan(&same); err != nil {
			return err
		}
		if !same {
			stale = true
			return nil
		}
		_, err := tx.Exec(ctx, `
			UPDATE `+table+` t SET sort = o.n * 10
			FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, n)
			WHERE t.id = o.id`, in.IDs)
		return err
	})
	if err != nil {
		s.internal(w, "order home items", err)
		return
	}
	if stale {
		writeErr(w, http.StatusConflict, "changed", "รายการเพิ่งถูกเปลี่ยน โหลดหน้าใหม่แล้วลองอีกครั้ง")
		return
	}
	s.home.forget()
	s.auditAs(r, "home_"+r.PathValue("kind")+"_order", "", map[string]any{"ids": in.IDs})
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
