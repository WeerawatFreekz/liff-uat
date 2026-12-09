package httpapi

// Admin: campaigns, which for people are groups of coupons. A campaign is the
// name its coupons share (campaigns.series) and its row in series_info; one
// without coupons yet has only the row, one typed in a coupon's form only the
// name.

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type adminSeriesInfo struct {
	Name        string       `json:"name"`
	ImageURL    string       `json:"imageUrl"`
	Description string       `json:"description"`
	I18n        translations `json:"i18n"`  // in a request: nil = unchanged
	Boost       *boostInfo   `json:"boost"` // its level on the Homepage now (GET only; set with /boosts)
}

// GET /v1/admin/series
func (s *Server) adminSeries(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `SELECT name, image_url, description, i18n, `+boostCols+` FROM series_info ORDER BY name`)
	if err != nil {
		s.internal(w, "series", err)
		return
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminSeriesInfo, error) {
		var i adminSeriesInfo
		var level int
		var until *time.Time
		var by string
		err := r.Scan(&i.Name, &i.ImageURL, &i.Description, &i.I18n, &level, &until, &by)
		i.Boost = boostOf(level, until, by)
		return i, err
	})
	if err != nil {
		s.internal(w, "series", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// inWorkspaces runs fn for every shop in one transaction: coupons sit behind
// Row-Level Security, a campaign's coupons belong to several shops.
func inWorkspaces(ctx context.Context, tx pgx.Tx, fn func(ws string) error) error {
	rows, err := tx.Query(ctx, `SELECT id::text FROM workspaces ORDER BY id`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, ws := range ids {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", ws); err != nil {
			return err
		}
		if err := fn(ws); err != nil {
			return err
		}
	}
	return nil
}

const maxSeriesChange = 500

type seriesInput struct {
	adminSeriesInfo
	Was    string   `json:"was"`    // PUT: the name until now; "" = not renamed
	Add    []string `json:"add"`    // coupons to put in (they leave the campaign they are in)
	Remove []string `json:"remove"` // coupons to take out
}

func (in *seriesInput) check() string {
	var ok bool
	if in.Name, ok = cleanSeries(in.Name); !ok {
		return badSeries
	}
	in.Was, _ = cleanSeries(in.Was)
	in.Description = strings.TrimSpace(in.Description)
	slices.Sort(in.Add)
	in.Add = slices.Compact(in.Add)
	switch {
	case in.Name == "":
		return "กรุณาใส่ชื่อแคมเปญ"
	case len([]rune(in.Description)) > 1000:
		return "รายละเอียดยาวได้ไม่เกิน 1,000 ตัวอักษร"
	case len(in.Add) > maxSeriesChange || len(in.Remove) > maxSeriesChange:
		return "เปลี่ยนได้ครั้งละไม่เกิน 500 คูปอง"
	}
	for _, id := range append(slices.Clone(in.Add), in.Remove...) {
		if !uuidRe.MatchString(id) {
			return "คูปองไม่ถูกต้อง"
		}
	}
	return ""
}

// POST /v1/admin/series (new) and PUT /v1/admin/series (change, rename)
func (s *Server) adminSaveSeries(w http.ResponseWriter, r *http.Request) {
	create := r.Method == http.MethodPost
	var in seriesInput
	if !readJSON(w, r, &in) {
		return
	}
	msg := in.check()
	if msg == "" && !s.validImageURL(in.ImageURL) {
		msg = s.imageURLMessage()
	}
	if msg == "" {
		msg = s.cleanI18n(in.I18n, maxI18nTitle, 2000)
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if create || in.Was == "" {
		in.Was = in.Name
	}
	rename := in.Was != in.Name
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if create || rename { // two campaigns must not run into one
			tag, err := tx.Exec(ctx, `INSERT INTO series_info (name) VALUES ($1) ON CONFLICT DO NOTHING`, in.Name)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return badInput{"มีแคมเปญชื่อนี้อยู่แล้ว"}
			}
		}
		added := 0
		if err := inWorkspaces(ctx, tx, func(ws string) error {
			if create || rename {
				var taken bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaigns WHERE workspace_id = $1 AND series = $2)`,
					ws, in.Name).Scan(&taken); err != nil {
					return err
				}
				if taken {
					return badInput{"มีแคมเปญชื่อนี้อยู่แล้ว"}
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE campaigns SET series = '' WHERE workspace_id = $1 AND id = ANY($2::uuid[]) AND series = $3`,
				ws, in.Remove, in.Was); err != nil {
				return err
			}
			if rename {
				if _, err := tx.Exec(ctx, `UPDATE campaigns SET series = $3 WHERE workspace_id = $1 AND series = $2`,
					ws, in.Was, in.Name); err != nil {
					return err
				}
			}
			tag, err := tx.Exec(ctx, `UPDATE campaigns SET series = $3 WHERE workspace_id = $1 AND id = ANY($2::uuid[])`,
				ws, in.Add, in.Name)
			added += int(tag.RowsAffected())
			return err
		}); err != nil {
			return err
		}
		if added != len(in.Add) {
			return badInput{"ไม่พบคูปองบางใบที่เลือก โหลดหน้านี้ใหม่แล้วลองอีกครั้ง"}
		}
		if rename {
			for _, q := range []string{
				`UPDATE series_info SET was = array_append(COALESCE((SELECT o.was FROM series_info o WHERE o.name = $1), '{}'), $1),
					i18n = COALESCE((SELECT o.i18n FROM series_info o WHERE o.name = $1), '{}'),
					boost = COALESCE((SELECT o.boost FROM series_info o WHERE o.name = $1), 0),
					boost_until = (SELECT o.boost_until FROM series_info o WHERE o.name = $1),
					boost_by = COALESCE((SELECT o.boost_by FROM series_info o WHERE o.name = $1), '') WHERE name = $2`,
				`DELETE FROM series_info WHERE name = $1 AND $2::text <> ''`,
				`UPDATE home_banners SET series = $2 WHERE series = $1`,
				`UPDATE home_shelves SET series = array_replace(series, $1, $2) WHERE $1 = ANY(series)`,
			} {
				if _, err := tx.Exec(ctx, q, in.Was, in.Name); err != nil {
					return err
				}
			}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO series_info (name, image_url, description, i18n) VALUES ($1, $2, $3, COALESCE($4::jsonb, '{}'))
			ON CONFLICT (name) DO UPDATE SET image_url = $2, description = $3, i18n = COALESCE($4::jsonb, series_info.i18n), updated_at = now()`,
			in.Name, in.ImageURL, in.Description, in.I18n)
		return err
	})
	if msg, ok := asBadInput(err); ok {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if err != nil {
		s.internal(w, "save series", err)
		return
	}
	s.home.forget()
	s.auditAs(r, "series_save", in.Name, map[string]any{
		"create": create, "was": in.Was, "added": len(in.Add), "removed": len(in.Remove),
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// DELETE /v1/admin/series?name= — its coupons stay, in no campaign. Banners
// and shelves of it are hidden, like those of a campaign with nothing open.
func (s *Server) adminDeleteSeries(w http.ResponseWriter, r *http.Request) {
	name, _ := cleanSeries(r.URL.Query().Get("name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาใส่ชื่อแคมเปญ")
		return
	}
	ctx := r.Context()
	var n int64
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM series_info WHERE name = $1`, name)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return inWorkspaces(ctx, tx, func(ws string) error {
			tag, err := tx.Exec(ctx, `UPDATE campaigns SET series = '' WHERE workspace_id = $1 AND series = $2`, ws, name)
			n += tag.RowsAffected()
			return err
		})
	})
	if err != nil {
		s.internal(w, "delete series", err)
		return
	}
	if n == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแคมเปญนี้")
		return
	}
	s.home.forget()
	s.auditAs(r, "series_delete", name, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
