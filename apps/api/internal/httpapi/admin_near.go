package httpapi

// Admin: the "near me" campaign (near.go).

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type adminNearCoupon struct {
	ID     string   `json:"id"`
	Places []string `json:"places"` // where it is shown
	Hidden bool     `json:"hidden"` // taken out by an admin
}

// GET /v1/admin/near — also the coupons that have a place, drafts too.
func (s *Server) adminNear(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := struct {
		nearInfo
		I18n    translations      `json:"i18n"`
		Active  bool              `json:"active"`
		Coupons []adminNearCoupon `json:"coupons"`
	}{Coupons: []adminNearCoupon{}}
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT name, image_url, description, active, i18n, nearby_km::float8 FROM near_campaign`).
			Scan(&out.Name, &out.ImageURL, &out.Description, &out.Active, &out.I18n, &out.NearbyKm); err != nil {
			return err
		}
		return inWorkspaces(ctx, tx, func(ws string) error {
			rows, err := tx.Query(ctx, `
				SELECT c.id::text, array_agg(DISTINCT p.name ORDER BY p.name), EXISTS (SELECT 1 FROM near_hidden n WHERE n.campaign_id = c.id)
				FROM campaigns c
				JOIN branches b ON b.workspace_id = c.workspace_id
				JOIN places p ON p.id = b.place_id
				WHERE c.workspace_id = $1 AND c.status <> 'closed' AND c.closes_at > now() AND `+nearBranch+`
				GROUP BY c.id`, ws)
			if err != nil {
				return err
			}
			list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[adminNearCoupon])
			out.Coupons = append(out.Coupons, list...)
			return err
		})
	})
	if err != nil {
		s.internal(w, "admin near", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// PUT /v1/admin/near
func (s *Server) adminSaveNear(w http.ResponseWriter, r *http.Request) {
	var in struct {
		nearInfo
		I18n   translations `json:"i18n"` // nil = unchanged
		Active bool         `json:"active"`
		Hide   []string     `json:"hide"` // coupons to take out
		Show   []string     `json:"show"` // and to put back
	}
	if !readJSON(w, r, &in) {
		return
	}
	name, ok := cleanSeries(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	msg := ""
	switch {
	case !ok:
		msg = badSeries
	case name == "":
		msg = "กรุณาใส่ชื่อแคมเปญ"
	case !(in.NearbyKm >= 0 && in.NearbyKm <= 50):
		msg = "ระยะใกล้คุณต้องอยู่ระหว่าง 0–50 กม."
	case utf8.RuneCountInString(in.Description) > 1000:
		msg = "รายละเอียดยาวได้ไม่เกิน 1,000 ตัวอักษร"
	case len(in.Hide) > maxSeriesChange || len(in.Show) > maxSeriesChange:
		msg = "เปลี่ยนได้ครั้งละไม่เกิน 500 คูปอง"
	case !s.validImageURL(in.ImageURL):
		msg = s.imageURLMessage()
	default:
		msg = s.cleanI18n(in.I18n, maxI18nTitle, 2000)
	}
	for _, id := range append(append([]string{}, in.Hide...), in.Show...) {
		if !uuidRe.MatchString(id) {
			msg = "คูปองไม่ถูกต้อง"
		}
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE near_campaign SET name = $1, image_url = $2, description = $3, active = $4, i18n = COALESCE($5::jsonb, i18n), nearby_km = round($6::numeric, 1)`,
			name, in.ImageURL, in.Description, in.Active, in.I18n, in.NearbyKm); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM near_hidden WHERE campaign_id = ANY ($1::uuid[])`, in.Show); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO near_hidden (campaign_id) SELECT unnest($1::uuid[]) ON CONFLICT DO NOTHING`, in.Hide)
		return err
	})
	if err != nil {
		s.homeWriteErr(w, "save near", err)
		return
	}
	s.home.forget()
	s.auditAs(r, "near_save", name, map[string]any{"active": in.Active, "nearbyKm": in.NearbyKm, "hidden": len(in.Hide), "shown": len(in.Show)})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
