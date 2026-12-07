package httpapi

// The admin's search dictionary beyond word groups: brands, and what the
// language model made of search texts, to be turned into dictionary entries.

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/search"
)

type searchBrand struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases"`
	Sells    []string `json:"sells"`
	Category string   `json:"category"`
}

// searchInterp: a text the model read, how often, and what came of it.
type searchInterp struct {
	Query   string                `json:"query"`
	Result  search.Interpretation `json:"result"`
	Times   int                   `json:"times"`
	Clicked int                   `json:"clicked"` // searches of this text with a result opened (30 days)
	Claimed int                   `json:"claimed"`
	Model   string                `json:"model"`
	Version string                `json:"version"`
}

func (s *Server) adminBrands(r *http.Request) ([]searchBrand, error) {
	rows, err := s.DB.Query(r.Context(), `SELECT id::text, name, aliases, sells, category FROM search_brands ORDER BY name`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (searchBrand, error) {
		var b searchBrand
		return b, r.Scan(&b.ID, &b.Name, &b.Aliases, &b.Sells, &b.Category)
	})
	if out == nil {
		out = []searchBrand{}
	}
	return out, err
}

// consoleInterpretation: a stored answer for the console. The model often
// names nothing related (or no keyword): an empty list, never null.
func consoleInterpretation(raw []byte) search.Interpretation {
	res, _ := search.ParseInterpretation(string(raw))
	if res.Keywords == nil {
		res.Keywords = []string{}
	}
	if res.Related == nil {
		res.Related = []string{}
	}
	return res
}

// adminInterpretations: new answers of the last 30 days, most used first.
func (s *Server) adminInterpretations(r *http.Request) ([]searchInterp, error) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT i.query, i.result, i.times, i.model, i.version,
		       count(DISTINCT e.search_id) FILTER (WHERE e.kind = 'click'),
		       count(DISTINCT e.search_id) FILTER (WHERE e.kind = 'claim')
		FROM search_interpretations i
		LEFT JOIN search_events e ON e.query = i.query AND e.at > now() - interval '30 days'
		WHERE i.status = 'new' AND i.last_at > now() - interval '30 days'
		GROUP BY i.query ORDER BY i.times DESC, i.last_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (searchInterp, error) {
		var x searchInterp
		var raw []byte
		if err := r.Scan(&x.Query, &raw, &x.Times, &x.Model, &x.Version, &x.Clicked, &x.Claimed); err != nil {
			return x, err
		}
		x.Result = consoleInterpretation(raw)
		return x, nil
	})
	if out == nil {
		out = []searchInterp{}
	}
	return out, err
}

// POST /v1/admin/search/brands, PATCH /v1/admin/search/brands/{id}
func (s *Server) adminSaveBrand(w http.ResponseWriter, r *http.Request) {
	var in searchBrand
	if !readJSON(w, r, &in) {
		return
	}
	name := search.Normalize(in.Name)
	aliases, msg := cleanWords(in.Aliases, 20)
	sells, msg2 := cleanWords(in.Sells, 10)
	switch {
	case msg != "":
	case msg2 != "":
		msg = msg2
	case name == "" || utf8.RuneCountInString(name) > 60:
		msg = "ต้องมีชื่อแบรนด์ ยาวไม่เกิน 60 ตัวอักษร"
	case len(aliases) == 0 && len(sells) == 0:
		msg = "ต้องมีชื่อเรียกอื่น หรือสิ่งที่แบรนด์ขาย อย่างน้อย 1 คำ"
	}
	if _, ok := search.Categories[in.Category]; !ok && in.Category != "" {
		msg = "หมวดไม่ถูกต้อง"
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	aliases = without(aliases, name)
	if aliases == nil {
		aliases = []string{}
	}
	if sells == nil {
		sells = []string{}
	}
	ctx := r.Context()
	var b searchBrand
	var err error
	if id := r.PathValue("id"); id != "" {
		err = s.DB.QueryRow(ctx, `
			UPDATE search_brands SET name = $2, aliases = $3, sells = $4, category = $5, updated_at = now()
			WHERE id = $1 RETURNING id::text, name, aliases, sells, category`,
			id, name, aliases, sells, in.Category).Scan(&b.ID, &b.Name, &b.Aliases, &b.Sells, &b.Category)
	} else {
		err = s.DB.QueryRow(ctx, `
			INSERT INTO search_brands (name, aliases, sells, category) VALUES ($1, $2, $3, $4)
			RETURNING id::text, name, aliases, sells, category`,
			name, aliases, sells, in.Category).Scan(&b.ID, &b.Name, &b.Aliases, &b.Sells, &b.Category)
	}
	switch {
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีแบรนด์ชื่อนี้แล้ว")
		return
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแบรนด์นี้")
		return
	case err != nil:
		s.internal(w, "save brand", err)
		return
	}
	s.search.forget()
	s.auditAs(r, "search_brand_save", b.ID, map[string]any{"name": b.Name, "aliases": b.Aliases, "sells": b.Sells})
	writeJSON(w, http.StatusOK, b)
}

// DELETE /v1/admin/search/brands/{id}
func (s *Server) adminDeleteBrand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM search_brands WHERE id = $1`, id)
	if isInvalidInput(err) || (err == nil && tag.RowsAffected() == 0) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแบรนด์นี้")
		return
	}
	if err != nil {
		s.internal(w, "delete brand", err)
		return
	}
	s.search.forget()
	s.auditAs(r, "search_brand_delete", id, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PATCH /v1/admin/search/interpretations {query, status} — the admin used
// an answer (promoted: now a word group or brand) or set it aside.
func (s *Server) adminMarkInterpretation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Query  string `json:"query"`
		Status string `json:"status"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Status != "promoted" && in.Status != "dismissed" {
		writeErr(w, http.StatusBadRequest, "bad_request", "status ต้องเป็น promoted หรือ dismissed")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE search_interpretations SET status = $2 WHERE query = $1`,
		strings.TrimSpace(in.Query), in.Status)
	if err != nil {
		s.internal(w, "mark interpretation", err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคำค้นนี้")
		return
	}
	s.auditAs(r, "search_interpretation_"+in.Status, "", map[string]any{"query": in.Query})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func without(list []string, w string) []string {
	var out []string
	for _, x := range list {
		if x != w {
			out = append(out, x)
		}
	}
	return out
}
