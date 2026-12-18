package httpapi

// Link names: what may stand at the end of a link (/s/padaeng). One list for
// all of them (link_names), so a shop, an area and a mall never share one.
// Rules: docs/shop-links-rules.md. The links themselves come later; a name is
// booked when a shop is approved.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	minShopLink = 4
	maxLink     = 30
	// A shop may change its name once in this time.
	linkChangeEvery = 365 * 24 * time.Hour
)

var (
	linkRe      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	badLinkChar = regexp.MustCompile(`[^a-z0-9-]`)
	notLinkChar = regexp.MustCompile(`[^a-z0-9]+`)
)

// linkProblem: why name cannot be a link name at all; "" = it can.
func linkProblem(name string, min int) string {
	switch {
	case badLinkChar.MatchString(name):
		return "ใช้ได้เฉพาะ a–z ตัวเลข และขีดกลาง"
	case len(name) < min:
		return fmt.Sprintf("ต้องยาวอย่างน้อย %d ตัว", min)
	case len(name) > maxLink:
		return fmt.Sprintf("ยาวได้ไม่เกิน %d ตัว", maxLink)
	case !linkRe.MatchString(name):
		return "ขีดกลางต้องอยู่ระหว่างตัวอักษร"
	}
	return ""
}

// linkSlug makes a link name of an English name: "The Mall Bangkapi" -> the-mall-bangkapi.
func linkSlug(s string) string {
	s = strings.NewReplacer("'", "", "’", "", "é", "e").Replace(strings.ToLower(s))
	s = strings.Trim(notLinkChar.ReplaceAllString(s, "-"), "-")
	if len(s) > maxLink {
		s = strings.Trim(s[:maxLink], "-")
	}
	return s
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type linkCheck struct {
	State   string   `json:"state"` // free | bad | special | brand | taken
	Message string   `json:"message"`
	Warn    []string `json:"warn,omitempty"` // for the approver: malls' and brands' names inside it
}

// likeLink: names that stand out inside another: as whole words between
// hyphens, or anywhere when long enough not to be there by chance.
const likeLink = `(('-' || $1 || '-') LIKE ('%-' || name || '-%')
	OR length(replace(name, '-', '')) >= 6 AND replace($1, '-', '') LIKE ('%' || replace(name, '-', '') || '%'))`

// checkLink: whether a shop may have name. ws: the shop asking ("" = a new
// one); its own names, also earlier ones, are free to it.
func checkLink(ctx context.Context, db querier, name, ws string) (linkCheck, error) {
	if msg := linkProblem(name, minShopLink); msg != "" {
		return linkCheck{State: "bad", Message: msg}, nil
	}
	rows, err := db.Query(ctx, `
		SELECT name, kind, COALESCE(workspace_id::text, ''), replace(name, '-', '') = replace($1, '-', '') AS same
		FROM link_names
		WHERE name = $1 OR kind <> 'shop' AND (replace(name, '-', '') = replace($1, '-', '') OR `+likeLink+`)
		ORDER BY same DESC, name`, name)
	if err != nil {
		return linkCheck{}, err
	}
	type hit struct {
		Name, Kind, Shop string
		Same             bool
	}
	hits, err := pgx.CollectRows(rows, pgx.RowToStructByPos[hit])
	if err != nil {
		return linkCheck{}, err
	}
	out := linkCheck{State: "free", Message: "ว่างอยู่ ใช้ได้"}
	for _, h := range hits {
		switch {
		case h.Kind == "shop" && h.Shop == ws:
			return out, nil
		case h.Kind == "shop":
			return linkCheck{State: "taken", Message: "มีร้านใช้ชื่อนี้แล้ว"}, nil
		case h.Kind == "rude" && (h.Same || strings.Contains("-"+name+"-", "-"+h.Name+"-")):
			return linkCheck{State: "special", Message: "ใช้ชื่อนี้ไม่ได้ กรุณาเลือกชื่ออื่น"}, nil
		case h.Same && h.Kind == "brand":
			return linkCheck{State: "brand", Message: "ชื่อนี้เป็นชื่อแบรนด์ ถ้าเป็นเจ้าของแบรนด์ กรุณาติดต่อเรา"}, nil
		case h.Same:
			return linkCheck{State: "special", Message: "ชื่อนี้เป็นชื่อพิเศษของย่าน ห้าง หรือระบบ"}, nil
		case h.Kind == "brand" || h.Kind == "place":
			out.Warn = append(out.Warn, h.Name)
		}
	}
	return out, nil
}

// linkFor: a free link name for a new shop, made of its name; "" = the approver
// thinks of one, as for a name in Thai.
func linkFor(ctx context.Context, db querier, shop string) (string, error) {
	name := linkSlug(shop)
	if !strings.ContainsFunc(name, unicode.IsLetter) {
		return "", nil
	}
	for i := 1; i <= 9; i++ {
		try := name
		if i > 1 {
			try = fmt.Sprintf("%s-%d", name, i)
		}
		c, err := checkLink(ctx, db, try, "")
		if err != nil {
			return "", err
		}
		if c.State == "free" && c.Warn == nil {
			return try, nil
		}
		if c.State != "taken" {
			break // a brand's, a mall's or a reserved one: not to be given by itself
		}
	}
	return "", nil
}

// setShopLink books name for the shop. Its name until now stays the shop's
// own, as an earlier one. grantBrand: the admin saw proof that the brand is
// theirs. yearly: changing is allowed once a year.
func setShopLink(ctx context.Context, tx pgx.Tx, ws, name, by string, grantBrand, yearly bool) error {
	c, err := checkLink(ctx, tx, name, ws)
	if err != nil {
		return err
	}
	if c.State != "free" && !(c.State == "brand" && grantBrand) {
		return badInput{"ชื่อลิงก์: " + c.Message}
	}
	var now string
	var since time.Time
	err = tx.QueryRow(ctx, `SELECT name, created_at FROM link_names WHERE workspace_id = $1 AND current`, ws).Scan(&now, &since)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if now == name {
		return nil
	}
	if now != "" && yearly {
		// The first name is not a change: what counts is the last time one replaced another.
		var earlier bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM link_names WHERE workspace_id = $1 AND NOT current)`, ws).Scan(&earlier); err != nil {
			return err
		}
		if next := since.Add(linkChangeEvery); earlier && time.Now().Before(next) {
			return badInput{"เปลี่ยนชื่อลิงก์ได้ปีละ 1 ครั้ง เปลี่ยนได้อีกครั้ง " + next.In(ict).Format("02/01/2006")}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE link_names SET current = false WHERE workspace_id = $1 AND current`, ws); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO link_names (name, kind, workspace_id, added_by) VALUES ($1, 'shop', $2, $3)
		ON CONFLICT (name) DO UPDATE SET kind = 'shop', workspace_id = EXCLUDED.workspace_id, current = true,
			added_by = EXCLUDED.added_by, created_at = now()
		WHERE link_names.workspace_id = EXCLUDED.workspace_id OR (link_names.kind = 'brand' AND $4)`, name, ws, by, grantBrand)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return badInput{"ชื่อลิงก์: มีร้านใช้ชื่อนี้แล้ว"}
	}
	return nil
}

// keepLink reserves name for an area or a place (kind: "area" or "place").
// The name it had stays reserved, without an owner.
func keepLink(ctx context.Context, tx pgx.Tx, kind, id, name, note, by string) error {
	if msg := linkProblem(name, 2); msg != "" {
		return badInput{"ชื่อลิงก์: " + msg}
	}
	col := map[string]string{"area": "area_id", "place": "place_id"}[kind]
	if _, err := tx.Exec(ctx, `UPDATE link_names SET `+col+` = NULL WHERE `+col+` = $1 AND name <> $2`, id, name); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO link_names (name, kind, `+col+`, note, added_by) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (name) DO UPDATE SET kind = EXCLUDED.kind, `+col+` = EXCLUDED.`+col+`, note = EXCLUDED.note
		WHERE link_names.kind IN ('area', 'place', 'brand')
		  AND (link_names.area_id IS NULL AND link_names.place_id IS NULL OR link_names.`+col+` = EXCLUDED.`+col+`)`,
		name, kind, id, note, by)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return badInput{"ชื่อลิงก์นี้มีร้านหรือสถานที่อื่นใช้อยู่ กรุณาใช้ชื่ออื่น"}
	}
	return nil
}

func actorOf(r *http.Request) string {
	if a := adminFrom(r); !a.ViaToken {
		return a.Email
	}
	return "token"
}

// ---------------------------------------------------------------------------
// the console

type linkNameRow struct {
	Name    string    `json:"name"`
	Kind    string    `json:"kind"`    // shop | area | place | brand | system | rude
	Current bool      `json:"current"` // false: a shop's earlier name
	Note    string    `json:"note"`
	Owner   string    `json:"owner"`  // the shop, area or place; "" = only reserved
	ShopID  string    `json:"shopId"` // "" = not a shop's
	AddedBy string    `json:"addedBy"`
	At      time.Time `json:"at"`
}

// GET /v1/admin/link-names — every link name there is.
func (s *Server) adminLinkNames(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT l.name, l.kind, l.current, l.note, COALESCE(w.name, a.name, p.name, ''), COALESCE(l.workspace_id::text, ''), l.added_by, l.created_at
		FROM link_names l LEFT JOIN workspaces w ON w.id = l.workspace_id
		LEFT JOIN areas a ON a.id = l.area_id LEFT JOIN places p ON p.id = l.place_id
		ORDER BY l.name`)
	var out []linkNameRow
	if err == nil {
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[linkNameRow])
	}
	if err != nil {
		s.internal(w, "link names", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /v1/admin/link-names {name, kind, note} — reserve a special name.
func (s *Server) adminAddLinkName(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		Kind string `json:"kind"` // area | place | brand | system | rude
		Note string `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name, in.Note = strings.ToLower(strings.TrimSpace(in.Name)), strings.Join(strings.Fields(in.Note), " ")
	msg := linkProblem(in.Name, 2)
	switch {
	case msg != "":
	case in.Kind != "area" && in.Kind != "place" && in.Kind != "brand" && in.Kind != "system" && in.Kind != "rude":
		msg = "กรุณาเลือกชนิดของชื่อ"
	case utf8.RuneCountInString(in.Note) > 100:
		msg = "หมายเหตุยาวได้ไม่เกิน 100 ตัวอักษร"
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	out := linkNameRow{Name: in.Name, Kind: in.Kind, Current: true, Note: in.Note, AddedBy: actorOf(r)}
	err := s.DB.QueryRow(r.Context(), `INSERT INTO link_names (name, kind, note, added_by) VALUES ($1, $2, $3, $4) RETURNING created_at`,
		in.Name, in.Kind, in.Note, out.AddedBy).Scan(&out.At)
	switch {
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีชื่อนี้ในรายการแล้ว")
	case err != nil:
		s.internal(w, "add link name", err)
	default:
		s.auditAs(r, "link_name_add", in.Name, map[string]any{"kind": in.Kind, "note": in.Note})
		writeJSON(w, http.StatusCreated, out)
	}
}

// DELETE /v1/admin/link-names/{name} — let a special name go. Not a shop's,
// and not that of an area or place that is there.
func (s *Server) adminDeleteLinkName(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var kind string
	err := s.DB.QueryRow(r.Context(), `DELETE FROM link_names WHERE name = $1 AND kind <> 'shop' AND area_id IS NULL AND place_id IS NULL
		RETURNING kind`, name).Scan(&kind)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeErr(w, http.StatusConflict, "in_use", "ปลดชื่อนี้ไม่ได้ เพราะเป็นชื่อของร้าน ย่าน หรือสถานที่ที่มีอยู่")
	case err != nil:
		s.internal(w, "delete link name", err)
	default:
		s.auditAs(r, "link_name_delete", name, map[string]any{"kind": kind})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// GET /v1/admin/link-names/check?name=&shop= — may a shop have this name.
func (s *Server) adminCheckLinkName(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := checkLink(r.Context(), s.DB, strings.ToLower(strings.TrimSpace(q.Get("name"))), q.Get("shop"))
	if err != nil {
		s.internal(w, "check link name", err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// PUT /v1/admin/workspaces/{ws}/link-name {name, brandProven} — name a shop's
// link, or change it (once a year). The earlier name stays the shop's.
func (s *Server) adminSetShopLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		BrandProven bool   `json:"brandProven"` // the admin saw proof that the brand is theirs
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.ToLower(strings.TrimSpace(in.Name))
	ctx, ws := r.Context(), r.PathValue("ws")
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM workspaces WHERE id = $1 FOR UPDATE`, ws).Scan(&id); err != nil {
			return err
		}
		return setShopLink(ctx, tx, ws, in.Name, actorOf(r), in.BrandProven, true)
	})
	msg, bad := asBadInput(err)
	switch {
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านนี้")
	case err != nil:
		s.internal(w, "shop link name", err)
	default:
		s.auditAs(r, "shop_link_name", ws, map[string]any{"name": in.Name, "brandProven": in.BrandProven})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// ---------------------------------------------------------------------------
// areas

type areaRow struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Province string `json:"province"`
	LinkName string `json:"linkName"`
	Places   int    `json:"places"`
	District string `json:"district"` // "" = one from before districts
}

const areasSQL = `SELECT a.id::text, a.name, a.province, COALESCE(l.name, ''), (SELECT count(*)::int FROM places p WHERE p.area_id = a.id), a.district
	FROM areas a LEFT JOIN link_names l ON l.area_id = a.id ORDER BY a.province, a.name`

func loadAreas(ctx context.Context, db querier) ([]areaRow, error) {
	rows, err := db.Query(ctx, areasSQL)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[areaRow])
}

// GET /v1/admin/areas
func (s *Server) adminAreas(w http.ResponseWriter, r *http.Request) {
	out, err := loadAreas(r.Context(), s.DB)
	if err != nil {
		s.internal(w, "areas", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /v1/admin/areas, PATCH /v1/admin/areas/{id} {name, province, linkName}
func (s *Server) adminSaveArea(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Province string `json:"province"`
		LinkName string `json:"linkName"`
		District string `json:"district"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	a := areaRow{ID: r.PathValue("id"), Name: strings.Join(strings.Fields(in.Name), " "), Province: in.Province, District: in.District,
		LinkName: strings.ToLower(strings.TrimSpace(in.LinkName))}
	if n := utf8.RuneCountInString(a.Name); n == 0 || n > maxPlaceName {
		writeErr(w, http.StatusBadRequest, "bad_request", "ชื่อจุดต้องยาว 1–80 ตัวอักษร")
		return
	}
	if !isProvince(a.Province) {
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาเลือกจังหวัด")
		return
	}
	if districtOf(a.Province, a.District) == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาเลือกเขตหรืออำเภอ")
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		if a.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO areas (name, province, district) VALUES ($1, $2, $3) RETURNING id::text`, a.Name, a.Province, a.District).Scan(&a.ID)
		} else {
			err = tx.QueryRow(ctx, `UPDATE areas SET name = $2, province = $3, district = $4 WHERE id = $1 RETURNING (SELECT count(*)::int FROM places WHERE area_id = $1)`,
				a.ID, a.Name, a.Province, a.District).Scan(&a.Places)
		}
		if err != nil {
			return err
		}
		return keepLink(ctx, tx, "area", a.ID, a.LinkName, a.Name, actorOf(r))
	})
	msg, bad := asBadInput(err)
	switch {
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีจุดชื่อนี้ในจังหวัดนี้แล้ว")
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบจุดนี้")
	case err != nil:
		s.internal(w, "save area", err)
	default:
		s.auditAs(r, "area_save", a.ID, map[string]any{"name": a.Name, "linkName": a.LinkName})
		writeJSON(w, http.StatusOK, a)
	}
}

// DELETE /v1/admin/areas/{id} — only one with no places. Its link name stays reserved.
func (s *Server) adminDeleteArea(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, err := s.DB.Exec(r.Context(), `DELETE FROM areas WHERE id = $1`, id)
	switch {
	case pgCode(err) == "23503":
		writeErr(w, http.StatusConflict, "in_use", "ยังมีร้านหรือสถานที่ใช้จุดนี้ ย้ายออกก่อน")
	case err != nil && !isInvalidInput(err):
		s.internal(w, "delete area", err)
	default:
		s.auditAs(r, "area_delete", id, nil)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
