package httpapi

// Places, the shops' branches at them, and which branches a coupon works at.
//
// A coupon either shares its seats between its branches (any of them takes
// it), or has seats per branch: then the customer chooses the branch when
// claiming and the coupon works only there. Staff type one code; it is the
// branch's, so it also says where the coupon was used.

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

type placeRow struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Province string       `json:"province"`
	Tags     []string     `json:"tags"` // besides the name and the province
	Lat      *float64     `json:"lat"`
	Lng      *float64     `json:"lng"`
	I18n     translations `json:"i18n"`   // its name; in a request: nil = unchanged
	Radius   int          `json:"radius"` // metres around it that count as being there; 0 in a request = not given
	// What it is, the area it is in, and the link name kept for it. In a
	// request "" / null = unchanged, and areaId "" = in no area.
	Kind     string  `json:"kind"` // mall | market | store (one shop on its own) | other
	AreaID   *string `json:"areaId"`
	LinkName string  `json:"linkName"`
	District *string `json:"district"` // in a request: null = unchanged
}

type branchRow struct {
	ID          string       `json:"id"`
	WorkspaceID string       `json:"workspaceId"`
	PlaceID     string       `json:"placeId"`
	Name        string       `json:"name"`
	RedeemCode  string       `json:"redeemCode"`
	I18n        translations `json:"i18n"`
	Taken       int          `json:"taken"` // claimed for this branch (seats per branch only)
	Used        int          `json:"used"`  // used here
}

type tagPeople struct {
	Tag    string `json:"tag"`
	People int    `json:"people"`
	Agreed int    `json:"agreed"` // want offers over LINE
}

// campaignBranch: a branch a coupon works at. Quota nil = shares the seats.
type campaignBranch struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Place   string `json:"place"`
	Quota   *int   `json:"quota"`
	Granted int    `json:"granted"`

	I18n      translations `json:"i18n,omitempty"`
	PlaceI18n translations `json:"placeI18n,omitempty"`
}

// campaignBranchesSQL needs the campaigns table under its own name.
const campaignBranchesSQL = `(SELECT COALESCE(json_agg(json_build_object(
		'id', b.id, 'name', b.name, 'place', p.name, 'quota', cb.quota, 'granted', cb.granted, 'i18n', b.i18n, 'placeI18n', p.i18n) ORDER BY b.name), '[]')
	FROM campaign_branches cb JOIN branches b ON b.id = cb.branch_id JOIN places p ON p.id = b.place_id
	WHERE cb.campaign_id = campaigns.id)`

const (
	maxPlaceName = 80
	maxPlaceTags = 15
)

const insertPlace = `INSERT INTO places (name, province, tags, lat, lng, radius_m, i18n)
	VALUES ($1, $2, $3, $4, $5, COALESCE(NULLIF($6::int, 0), 1000), COALESCE($7::jsonb, '{}')) RETURNING id::text, radius_m, i18n`

func cleanPlace(p *placeRow) string {
	p.Name = strings.Join(strings.Fields(p.Name), " ")
	if n := utf8.RuneCountInString(p.Name); n == 0 || n > maxPlaceName {
		return "ชื่อสถานที่ต้องยาว 1–80 ตัวอักษร"
	}
	if !isProvince(p.Province) {
		return "กรุณาเลือกจังหวัด"
	}
	tags := []string{}
	for _, t := range p.Tags {
		t = strings.Join(strings.Fields(t), " ")
		if t == "" || t == p.Name || t == p.Province || slices.Contains(tags, t) {
			continue
		}
		if utf8.RuneCountInString(t) > 40 {
			return "tag แต่ละคำยาวได้ไม่เกิน 40 ตัวอักษร"
		}
		tags = append(tags, t)
	}
	if len(tags) > maxPlaceTags {
		return "ใส่ tag ได้ไม่เกิน 15 คำ"
	}
	p.Tags = tags
	if (p.Lat == nil) != (p.Lng == nil) || p.Lat != nil && (*p.Lat < -90 || *p.Lat > 90 || *p.Lng < -180 || *p.Lng > 180) {
		return "พิกัดไม่ถูกต้อง"
	}
	if p.Radius != 0 && (p.Radius < 50 || p.Radius > 5000) {
		return "ระยะของสถานที่ต้องอยู่ระหว่าง 50–5,000 เมตร"
	}
	if p.Kind != "" && !placeKinds[p.Kind] {
		return "กรุณาเลือกชนิดของสถานที่"
	}
	if p.AreaID != nil && *p.AreaID != "" && !uuidRe.MatchString(*p.AreaID) {
		return "ไม่พบจุดนี้"
	}
	if p.District != nil && *p.District != "" && districtOf(p.Province, *p.District) == nil {
		return "เขตหรืออำเภอไม่ได้อยู่ในจังหวัดที่เลือก"
	}
	p.LinkName = strings.ToLower(strings.TrimSpace(p.LinkName))
	return ""
}

var placeKinds = map[string]bool{"mall": true, "market": true, "store": true, "other": true}

func pgCode(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

// GET /v1/admin/branches — every place and branch, and what became of their
// coupons. Counts only, no people.
func (s *Server) adminBranches(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var out struct {
		Places   []placeRow  `json:"places"`
		Branches []branchRow `json:"branches"`
		Tags     []tagPeople `json:"tags"`
	}
	rows, err := s.DB.Query(ctx, `SELECT p.id::text, p.name, p.province, p.tags, p.lat, p.lng, p.radius_m, p.i18n,
		p.kind, COALESCE(p.area_id::text, ''), COALESCE(l.name, ''), p.district
		FROM places p LEFT JOIN link_names l ON l.place_id = p.id ORDER BY p.name`)
	if err == nil {
		out.Places, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (placeRow, error) {
			var p placeRow
			err := r.Scan(&p.ID, &p.Name, &p.Province, &p.Tags, &p.Lat, &p.Lng, &p.Radius, &p.I18n, &p.Kind, &p.AreaID, &p.LinkName, &p.District)
			return p, err
		})
	}
	if err == nil {
		rows, err = s.DB.Query(ctx, `
			SELECT b.id::text, b.workspace_id::text, b.place_id::text, b.name, b.redeem_code, b.i18n, COALESCE(n.taken, 0), COALESCE(n.used, 0)
			FROM branches b LEFT JOIN branch_counts() n ON n.branch_id = b.id ORDER BY b.name`)
	}
	if err == nil {
		out.Branches, err = pgx.CollectRows(rows, pgx.RowToStructByPos[branchRow])
	}
	if err == nil {
		rows, err = s.DB.Query(ctx, `SELECT tag, people, agreed FROM tag_people() ORDER BY people DESC, tag`)
	}
	if err == nil {
		out.Tags, err = pgx.CollectRows(rows, pgx.RowToStructByPos[tagPeople])
	}
	if err != nil {
		s.internal(w, "branches", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /v1/admin/places, PATCH /v1/admin/places/{id} — the whole place.
func (s *Server) adminSavePlace(w http.ResponseWriter, r *http.Request) {
	var p placeRow
	if !readJSON(w, r, &p) {
		return
	}
	msg := cleanPlace(&p)
	if msg == "" {
		msg = s.cleanI18n(p.I18n, maxI18nTitle, 0)
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx := r.Context()
	p.ID = r.PathValue("id")
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) (err error) {
		if p.ID == "" {
			err = tx.QueryRow(ctx, insertPlace, p.Name, p.Province, p.Tags, p.Lat, p.Lng, p.Radius, p.I18n).Scan(&p.ID, &p.Radius, &p.I18n)
		} else {
			err = tx.QueryRow(ctx, `UPDATE places SET name = $2, province = $3, tags = $4, lat = $5, lng = $6,
			radius_m = COALESCE(NULLIF($7::int, 0), radius_m), i18n = COALESCE($8::jsonb, i18n) WHERE id = $1 RETURNING id::text, radius_m, i18n`,
				p.ID, p.Name, p.Province, p.Tags, p.Lat, p.Lng, p.Radius, p.I18n).Scan(&p.ID, &p.Radius, &p.I18n)
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE places SET kind = COALESCE(NULLIF($2, ''), kind),
		area_id = CASE WHEN $3::text IS NULL THEN area_id ELSE NULLIF($3::text, '')::uuid END,
		district = COALESCE($4::text, district)
		WHERE id = $1 RETURNING kind, COALESCE(area_id::text, ''), district`, p.ID, p.Kind, p.AreaID, p.District).Scan(&p.Kind, &p.AreaID, &p.District); err != nil {
			return err
		}
		return keepPlaceLink(ctx, tx, &p, actorOf(r))
	})
	if err == nil && r.PathValue("id") != "" {
		err = s.placeMoved(ctx, p.ID)
	}
	msg, bad := asBadInput(err)
	switch {
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case pgCode(err) == "23503":
		writeErr(w, http.StatusBadRequest, "bad_request", "ไม่พบจุดนี้")
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีสถานที่ชื่อนี้แล้ว")
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสถานที่นี้")
	case err != nil:
		s.internal(w, "save place", err)
	default:
		s.home.forget()
		s.auditAs(r, "place_save", p.ID, map[string]any{"name": p.Name})
		writeJSON(w, http.StatusOK, p)
	}
}

// keepPlaceLink: the link name of a mall or market is kept from shops as soon
// as the place is there. Without one given it is made of the English name; if
// that is taken, the place goes without until an admin chooses.
func keepPlaceLink(ctx context.Context, tx pgx.Tx, p *placeRow, by string) error {
	if p.LinkName != "" {
		return keepLink(ctx, tx, "place", p.ID, p.LinkName, p.Name, by)
	}
	err := tx.QueryRow(ctx, `SELECT name FROM link_names WHERE place_id = $1`, p.ID).Scan(&p.LinkName)
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	slug := linkSlug(p.I18n["en"].Title)
	if p.Kind != "mall" && p.Kind != "market" || linkProblem(slug, 2) != "" {
		return nil
	}
	err = keepLink(ctx, tx, "place", p.ID, slug, p.Name, by)
	if _, taken := asBadInput(err); taken {
		return nil
	}
	if err == nil {
		p.LinkName = slug
	}
	return err
}

// placeMoved: coupons at this place follow its province.
func (s *Server) placeMoved(ctx context.Context, place string) error {
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT workspace_id::text FROM branches WHERE place_id = $1`, place)
	if err != nil {
		return err
	}
	shops, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, ws := range shops {
		if err := platform.WithWorkspace(ctx, s.DB, ws, func(tx pgx.Tx) error { return syncProvinces(ctx, tx, ws) }); err != nil {
			return err
		}
	}
	return nil
}

// syncProvinces: a coupon with branches works in the provinces they are in.
func syncProvinces(ctx context.Context, tx pgx.Tx, ws string) error {
	_, err := tx.Exec(ctx, `
		UPDATE campaigns c SET provinces = x.list FROM (
			SELECT cb.campaign_id, array_agg(DISTINCT p.province ORDER BY p.province) AS list
			FROM campaign_branches cb JOIN branches b ON b.id = cb.branch_id JOIN places p ON p.id = b.place_id
			WHERE cb.workspace_id = $1 GROUP BY 1) x
		WHERE c.id = x.campaign_id AND c.workspace_id = $1 AND c.provinces <> x.list`, ws)
	return err
}

// DELETE /v1/admin/places/{id}
func (s *Server) adminDeletePlace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, err := s.DB.Exec(r.Context(), `DELETE FROM places WHERE id = $1`, id)
	switch {
	case pgCode(err) == "23503":
		writeErr(w, http.StatusConflict, "in_use", "ยังมีสาขาอยู่ที่นี่ ย้ายหรือลบสาขาก่อน")
	case err != nil && !isInvalidInput(err):
		s.internal(w, "delete place", err)
	default:
		s.auditAs(r, "place_delete", id, nil)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// POST /v1/admin/workspaces/{ws}/branches, PATCH .../branches/{id}
func (s *Server) adminSaveBranch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PlaceID    string       `json:"placeId"`
		Name       string       `json:"name"`
		RedeemCode string       `json:"redeemCode"`
		I18n       translations `json:"i18n"` // nil = unchanged
	}
	if !readJSON(w, r, &in) {
		return
	}
	b := branchRow{ID: r.PathValue("id"), WorkspaceID: r.PathValue("ws"), PlaceID: in.PlaceID,
		Name: strings.Join(strings.Fields(in.Name), " "), RedeemCode: strings.TrimSpace(in.RedeemCode)}
	if n := utf8.RuneCountInString(b.Name); n == 0 || n > maxPlaceName {
		writeErr(w, http.StatusBadRequest, "bad_request", "ชื่อสาขาต้องยาว 1–80 ตัวอักษร")
		return
	}
	if !validRedeemCode(b.RedeemCode) {
		writeErr(w, http.StatusBadRequest, "bad_request", "รหัสต้องยาว 4–32 ตัว และไม่มีช่องว่าง")
		return
	}
	if msg := s.cleanI18n(in.I18n, maxI18nTitle, 0); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if !uuidRe.MatchString(b.PlaceID) {
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาเลือกสถานที่")
		return
	}
	ctx := r.Context()
	err := platform.WithWorkspace(ctx, s.DB, b.WorkspaceID, func(tx pgx.Tx) error {
		var shopCode string
		if err := tx.QueryRow(ctx, `SELECT redeem_code FROM workspaces WHERE id = $1 FOR UPDATE`, b.WorkspaceID).Scan(&shopCode); err != nil {
			return err
		}
		if shopCode == b.RedeemCode {
			return badInput{"รหัสนี้เป็นรหัสกลางของร้านอยู่แล้ว ใช้รหัสอื่น"}
		}
		if b.ID == "" {
			if err := tx.QueryRow(ctx, `INSERT INTO branches (workspace_id, place_id, name, redeem_code, i18n)
				VALUES ($1, $2, $3, $4, COALESCE($5::jsonb, '{}')) RETURNING id::text, i18n`,
				b.WorkspaceID, b.PlaceID, b.Name, b.RedeemCode, in.I18n).Scan(&b.ID, &b.I18n); err != nil {
				return err
			}
			return joinCoupons(ctx, tx, b.WorkspaceID, b.ID)
		}
		if err := tx.QueryRow(ctx, `UPDATE branches SET place_id = $3, name = $4, redeem_code = $5, i18n = COALESCE($6::jsonb, i18n)
			WHERE id = $1 AND workspace_id = $2 RETURNING id::text, i18n`,
			b.ID, b.WorkspaceID, b.PlaceID, b.Name, b.RedeemCode, in.I18n).Scan(&b.ID, &b.I18n); err != nil {
			return err
		}
		return syncProvinces(ctx, tx, b.WorkspaceID)
	})
	msg, bad := asBadInput(err)
	switch {
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "ร้านนี้มีสาขาที่ใช้ชื่อหรือรหัสนี้แล้ว แต่ละสาขาต้องใช้รหัสไม่ซ้ำกัน")
	case pgCode(err) == "23503":
		writeErr(w, http.StatusBadRequest, "bad_request", "ไม่พบสถานที่นี้")
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านหรือสาขานี้")
	case err != nil:
		s.internal(w, "save branch", err)
	default:
		s.auditAs(r, "branch_save", b.ID, map[string]any{"name": b.Name}) // the code stays out of the log
		writeJSON(w, http.StatusOK, b)
	}
}

// DELETE /v1/admin/workspaces/{ws}/branches/{id} — only one no coupon has used.
func (s *Server) adminDeleteBranch(w http.ResponseWriter, r *http.Request) {
	ctx, ws, id := r.Context(), r.PathValue("ws"), r.PathValue("id")
	err := platform.WithWorkspace(ctx, s.DB, ws, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM branches WHERE id = $1 AND workspace_id = $2`, id, ws)
		return err
	})
	switch {
	case pgCode(err) == "23503":
		writeErr(w, http.StatusConflict, "in_use", "มีคูปองที่ใช้สาขานี้ จึงลบไม่ได้")
	case err != nil && !isInvalidInput(err):
		s.internal(w, "delete branch", err)
	default:
		s.auditAs(r, "branch_delete", id, nil)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

var shopSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,40}$`)

// POST /v1/admin/workspaces {slug, name} — a new shop before its first coupon,
// so that coupon can be made with the shop's branches.
func (s *Server) adminCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if !shopSlugRe.MatchString(in.Slug) {
		writeErr(w, http.StatusBadRequest, "bad_request", "รหัสร้านใช้ a-z, 0-9 และ - (2–41 ตัว)")
		return
	}
	if in.Name == "" {
		in.Name = in.Slug
	}
	var id string
	err := s.DB.QueryRow(r.Context(), `INSERT INTO workspaces (slug, name) VALUES ($1, $2) RETURNING id::text`, in.Slug, in.Name).Scan(&id)
	switch {
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีร้านที่ใช้รหัสนี้แล้ว เลือกจากรายชื่อร้าน หรือใช้รหัสอื่น")
	case err != nil:
		s.internal(w, "create workspace", err)
	default:
		s.auditAs(r, "workspace_create", id, map[string]any{"slug": in.Slug})
		writeJSON(w, http.StatusCreated, adminWorkspace{ID: id, Slug: in.Slug, Name: in.Name, I18n: translations{}})
	}
}

// ---------------------------------------------------------------------------
// a coupon's branches

type branchChoice struct {
	ID    string `json:"id"`
	Quota *int   `json:"quota"` // seats of the branch; null for all = they share the coupon's
}

// branchSeats: seats added up; perBranch = the branches have their own.
func branchSeats(list []branchChoice) (total int, perBranch bool, msg string) {
	seen := map[string]bool{}
	for _, b := range list {
		if !uuidRe.MatchString(b.ID) || seen[b.ID] {
			return 0, false, "สาขาไม่ถูกต้อง"
		}
		seen[b.ID] = true
		if (b.Quota != nil) != (list[0].Quota != nil) {
			return 0, false, "ใส่จำนวนสิทธิ์ให้ครบทุกสาขา หรือไม่ใส่เลย"
		}
		if b.Quota != nil {
			if *b.Quota <= 0 || *b.Quota > 1_000_000 {
				return 0, false, "จำนวนสิทธิ์ของแต่ละสาขาต้องมากกว่า 0"
			}
			total, perBranch = total+*b.Quota, true
		}
	}
	return total, perBranch, ""
}

// setBranches replaces a coupon's branches. The caller has checked that
// nobody has claimed, if seats are or become per branch.
func setBranches(ctx context.Context, tx pgx.Tx, ws, campaign string, list []branchChoice, perBranch bool) error {
	if _, err := tx.Exec(ctx, `DELETE FROM campaign_branches WHERE campaign_id = $1`, campaign); err != nil {
		return err
	}
	for _, b := range list {
		tag, err := tx.Exec(ctx, `INSERT INTO campaign_branches (campaign_id, branch_id, workspace_id, quota)
			SELECT $1::uuid, id, workspace_id, $4::int FROM branches WHERE id = $2 AND workspace_id = $3`, campaign, b.ID, ws, b.Quota)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return badInput{"ไม่พบสาขานี้ในร้าน"}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE campaigns SET branch_quota = $2 WHERE id = $1`, campaign, perBranch); err != nil {
		return err
	}
	return syncProvinces(ctx, tx, ws)
}

// checkSeats: with seats per branch, they add up to the coupon's.
func checkSeats(ctx context.Context, tx pgx.Tx, campaign string) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT NOT branch_quota OR capacity =
		(SELECT sum(quota) FROM campaign_branches WHERE campaign_id = campaigns.id) FROM campaigns WHERE id = $1`, campaign).Scan(&ok)
	if err == nil && !ok {
		return badInput{"จำนวนสิทธิ์ของทุกสาขารวมกันต้องเท่ากับจำนวนสิทธิ์ (หรือจำนวนรหัสที่นำเข้า) ของคูปอง"}
	}
	return err
}

// ---------------------------------------------------------------------------
// using a coupon

type codeBranch struct {
	id, name, code string
	usable         bool // the coupon works here
}

// whereUsed: what the code typed by staff means for a coupon. branch "" = the
// shop's own code, for a coupon that is not tied to branches.
func whereUsed(code, shopCode string, branches []codeBranch) (branch, problem, msg string) {
	var hit *codeBranch
	var usable []string
	for i, b := range branches {
		if b.code == code {
			hit = &branches[i]
		}
		if b.usable {
			usable = append(usable, b.name)
		}
	}
	isShop := shopCode != "" && code == shopCode
	switch {
	case hit != nil && (hit.usable || len(usable) == 0):
		return hit.id, "", ""
	case hit != nil:
		return "", "wrong_branch", "คูปองนี้ใช้ที่สาขา" + strings.Join(usable, ", ")
	case isShop && len(usable) == 0:
		return "", "", ""
	case isShop:
		return "", "wrong_branch", "กรุณาใช้รหัสของสาขา" + strings.Join(usable, ", ")
	case shopCode == "" && len(branches) == 0:
		// The shop set no confirm code: the coupon is used on a tap.
		return "", "", ""
	}
	return "", "wrong_code", "รหัสไม่ถูกต้อง"
}
