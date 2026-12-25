package httpapi

// The approval desk: shops that asked to join (shopjoin.go).
//
// A shop on the street gets a place of its own (kind "store") with its own
// pin, so "near me" finds it like any other place; without a pin it opens all
// the same, and "near me" lists it among the other places. A shop in a mall or a
// market uses that place's pin and says which floor.

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
)

const storeRadius = 200 // metres: a shop on its own

// adminApplication: with what only the console sees.
type adminApplication struct {
	shopApplication
	CustomerID string     `json:"customerId"`
	Phone      string     `json:"phone"`  // masked; the whole number: GET /v1/admin/customers/{id}/phone
	ShopID     string     `json:"shopId"` // once approved
	ReviewedBy string     `json:"reviewedBy"`
	ReviewedAt *time.Time `json:"reviewedAt"`
}

const applicationSQL = `SELECT a.id::text, a.shop_name, a.link_name, a.category, a.in_place, COALESCE(a.place_id::text, ''), a.place_other, a.floor,
	COALESCE(a.area_id::text, ''), a.area_other, a.province, a.lat, a.lng, a.photo_url, a.hours, a.line_oa, a.contact_name_enc,
	a.status, a.rev, a.note, a.submitted_at, COALESCE(p.name, ''), COALESCE(ar.name, ''),
	a.user_id::text, COALESCE(a.workspace_id::text, ''), a.reviewed_by, a.reviewed_at, u.phone_enc,
	a.district, a.tambon, a.stations, a.near_place, a.cover_url
	FROM shop_applications a JOIN users u ON u.id = a.user_id
	LEFT JOIN places p ON p.id = a.place_id LEFT JOIN areas ar ON ar.id = COALESCE(a.area_id, p.area_id) `

func (s *Server) loadApplications(ctx context.Context, db querier, where string, args ...any) ([]adminApplication, error) {
	rows, err := db.Query(ctx, applicationSQL+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminApplication, error) {
		var a adminApplication
		var name, tel []byte
		err := r.Scan(&a.ID, &a.ShopName, &a.LinkName, &a.Category, &a.InPlace, &a.PlaceID, &a.PlaceOther, &a.Floor,
			&a.AreaID, &a.AreaOther, &a.Province, &a.Lat, &a.Lng, &a.PhotoURL, &a.Hours, &a.LineOA, &name,
			&a.Status, &a.Rev, &a.Note, &a.SubmittedAt, &a.PlaceName, &a.AreaName,
			&a.CustomerID, &a.ShopID, &a.ReviewedBy, &a.ReviewedAt, &tel,
			&a.District, &a.Tambon, &a.Stations, &a.NearPlace, &a.CoverURL)
		a.Where = a.whereabouts().label()
		if a.InPlace {
			a.Where = or(a.PlaceName, a.PlaceOther)
		}
		a.ContactName = s.decrypt(name)
		if e164 := s.decrypt(tel); e164 != "" {
			a.Phone = phone.Mask(e164)
		}
		return a, err
	})
}

// whereabouts of a shop on the street, as it says itself.
func (a *shopApplication) whereabouts() whereabouts {
	w := whereabouts{Province: a.Province, District: a.District, Tambon: a.Tambon, Stations: a.Stations, Spot: or(a.AreaName, a.AreaOther)}
	if a.NearPlace {
		w.Near, w.Spot = a.PlaceName, "" // the area is the mall's, not the shop's
	}
	return w
}

// GET /v1/admin/shops/applications — those waiting first (the oldest on top), then the latest others.
func (s *Server) adminApplications(w http.ResponseWriter, r *http.Request) {
	list, err := s.loadApplications(r.Context(), s.DB,
		`ORDER BY a.status = 'pending' DESC, CASE WHEN a.status = 'pending' THEN a.submitted_at END, a.submitted_at DESC LIMIT 200`)
	if err != nil {
		s.internal(w, "applications", err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// GET /v1/admin/shops/applications/waiting — how many wait, for the menu.
func (s *Server) adminApplicationsWaiting(w http.ResponseWriter, r *http.Request) {
	var shops, site int // the full form, and the website's
	if err := s.DB.QueryRow(r.Context(), `SELECT (SELECT count(*)::int FROM shop_applications WHERE status = 'pending'),
		(SELECT count(*)::int FROM site_applications WHERE status = 'new')`).Scan(&shops, &site); err != nil {
		s.internal(w, "applications waiting", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"waiting": shops + site, "shops": shops, "site": site})
}

// similarShop: one the approver should look at before saying yes.
type similarShop struct {
	Name   string `json:"name"`
	Place  string `json:"place"`
	Metres *int   `json:"metres"` // from the new shop's pin; null = not known
}

type applicationChecks struct {
	LinkName   string        `json:"linkName"`   // one to give it, from its name; "" = none to be made
	OwnerShops int           `json:"ownerShops"` // shops this phone number has already
	Similar    []similarShop `json:"similar"`
	Stations   []stationNear `json:"stations"` // within 1 km of the pin, and those it named
	Trial      trialGrant    `json:"trial"`    // what it gets for free once approved
	Site       *fromSite     `json:"site"`     // the website's form it began with; null = from before there were invitations
}

type fromSite struct {
	Ref       string `json:"ref"`
	SamePhone *bool  `json:"samePhone"` // the number typed there is the one verified here; null = number removed
}

// similarSQL: shops with a like name, and shops on their own within 100 m of the pin.
const similarSQL = `
	SELECT name, place, metres FROM (
		SELECT w.name, COALESCE(p.name, '') AS place, p.kind,
		       lower(w.name) = lower($1::text)
		         OR length($1::text) >= 4 AND position(lower($1::text) IN lower(w.name)) > 0
		         OR length(w.name) >= 4 AND position(lower(w.name) IN lower($1::text)) > 0 AS alike,
		       (6371000 * 2 * asin(least(1, sqrt(sin(radians(p.lat - $2::float8) / 2) ^ 2
		         + cos(radians($2::float8)) * cos(radians(p.lat)) * sin(radians(p.lng - $3::float8) / 2) ^ 2))))::int AS metres
		FROM workspaces w LEFT JOIN branches b ON b.workspace_id = w.id LEFT JOIN places p ON p.id = b.place_id
		WHERE w.id::text <> $4) x
	WHERE alike OR (kind = 'store' AND metres <= 100) ORDER BY metres NULLS LAST, name LIMIT 5`

// GET /v1/admin/shops/applications/{id}/checks?lat=&lng= — what to look at
// before approving. With a position: as if the shop were there.
func (s *Server) adminApplicationChecks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.loadApplications(ctx, s.DB, `WHERE a.id = $1`, r.PathValue("id"))
	if isInvalidInput(err) || err == nil && len(list) == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคำขอนี้")
		return
	}
	var out applicationChecks
	if q := r.URL.Query(); err == nil && q.Has("lat") {
		lat, e1 := strconv.ParseFloat(q.Get("lat"), 64)
		lng, e2 := strconv.ParseFloat(q.Get("lng"), 64)
		if e1 != nil || e2 != nil || !inThailand(lat, lng) {
			writeErr(w, http.StatusBadRequest, "bad_request", pinAbroad)
			return
		}
		list[0].pinAt(lat, lng)
	}
	if err == nil {
		err = s.checkApplication(ctx, list[0], &out)
	}
	if err != nil {
		s.internal(w, "application checks", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) checkApplication(ctx context.Context, a adminApplication, out *applicationChecks) (err error) {
	out.Stations = []stationNear{}
	if out.Trial, err = trialOf(ctx, s.DB, a.ID); err != nil {
		return err
	}
	if a.Lat != nil {
		out.Stations = stationsNear(*a.Lat, *a.Lng, nearStation)
		for _, id := range a.Stations {
			if st := stationByID(id); st != nil && !slices.ContainsFunc(out.Stations, func(n stationNear) bool { return n.ID == id }) {
				out.Stations = append(out.Stations, stationNear{id, st.Title, st.District, st.Province, metresBetween(*a.Lat, *a.Lng, st.Lat, st.Lng)})
			}
		}
	}
	if out.LinkName, err = linkFor(ctx, s.DB, a.ShopName); err != nil {
		return err
	}
	if err = s.DB.QueryRow(ctx, `SELECT count(*)::int FROM memberships WHERE user_id = $1 AND role = 'shop_owner' AND workspace_id::text <> $2`,
		a.CustomerID, a.ShopID).Scan(&out.OwnerShops); err != nil {
		return err
	}
	var site fromSite
	err = s.DB.QueryRow(ctx, `SELECT sa.ref, sa.phone_hash = u.phone_hash FROM site_applications sa LEFT JOIN users u ON u.id = $2
		WHERE sa.shop_application_id = $1`, a.ID, a.CustomerID).Scan(&site.Ref, &site.SamePhone)
	if err == nil {
		out.Site = &site
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	rows, err := s.DB.Query(ctx, similarSQL, a.ShopName, a.Lat, a.Lng, a.ShopID)
	if err != nil {
		return err
	}
	out.Similar, err = pgx.CollectRows(rows, pgx.RowToStructByPos[similarShop])
	return err
}

// POST /v1/admin/shops/applications/{id}/reply {rev, status, note} — ask for
// changes ("changes") or turn it down ("rejected"). The shop reads the note.
func (s *Server) adminReplyApplication(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rev    int    `json:"rev"`
		Status string `json:"status"` // changes | rejected
		Note   string `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Status != "changes" && in.Status != "rejected" {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	if n := utf8.RuneCountInString(in.Note); n == 0 || n > 300 {
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาบอกร้านว่าเพราะอะไร ไม่เกิน 300 ตัวอักษร")
		return
	}
	id := r.PathValue("id")
	tag, err := s.DB.Exec(r.Context(), `UPDATE shop_applications SET status = $3, note = $4, reviewed_by = $5, reviewed_at = now()
		WHERE id = $1 AND rev = $2 AND status = 'pending'`, id, in.Rev, in.Status, in.Note, actorOf(r))
	switch {
	case isInvalidInput(err) || err == nil && tag.RowsAffected() == 0:
		writeErr(w, http.StatusConflict, "changed", "คำขอนี้เปลี่ยนไปแล้ว กรุณาโหลดใหม่")
	case err != nil:
		s.internal(w, "reply application", err)
	default:
		s.auditAs(r, "shop_application_"+in.Status, id, map[string]any{"note": in.Note})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

var errChanged = errors.New("application changed")

type approval struct {
	Rev     int    `json:"rev"`
	PlaceID string `json:"placeId"` // the mall or market it is in; "" = on the street
	// Where a shop on the street is. Its sub-district and stations are kept
	// as the shop gave them while the district is the same.
	Province string `json:"province"`
	District string `json:"district"`
	AreaID   string `json:"areaId"` // a road or a spot people know; "" = none
	// The pin, when the shop gave none or a wrong one; null = the shop's, if any.
	Lat         *float64 `json:"lat"`
	Lng         *float64 `json:"lng"`
	BranchName  string   `json:"branchName"` // customers read "สาขา" before it; "" = the place's, or where it is
	LinkName    string   `json:"linkName"`   // "" = none yet
	BrandProven bool     `json:"brandProven"`
}

// POST /v1/admin/shops/applications/{id}/approve — open the shop.
func (s *Server) adminApproveApplication(w http.ResponseWriter, r *http.Request) {
	var in approval
	if !readJSON(w, r, &in) {
		return
	}
	in.LinkName, in.BranchName = strings.ToLower(strings.TrimSpace(in.LinkName)), oneLine(in.BranchName)
	if in.PlaceID == "" && districtOf(in.Province, in.District) == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาเลือกจังหวัด และเขตหรืออำเภอ")
		return
	}
	if in.AreaID != "" && !uuidRe.MatchString(in.AreaID) || in.PlaceID != "" && !uuidRe.MatchString(in.PlaceID) || utf8.RuneCountInString(in.BranchName) > maxPlaceName {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	if (in.Lat == nil) != (in.Lng == nil) || in.Lat != nil && !inThailand(*in.Lat, *in.Lng) {
		writeErr(w, http.StatusBadRequest, "bad_request", pinAbroad)
		return
	}
	ctx, id := r.Context(), r.PathValue("id")
	var shop string
	var trial trialGrant
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) (err error) {
		if trial, err = trialOf(ctx, tx, id); errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
			return errChanged
		} else if err != nil {
			return err
		}
		shop, err = s.openShop(ctx, tx, id, in, trial, actorOf(r))
		return err
	})
	msg, bad := asBadInput(err)
	switch {
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case errors.Is(err, errChanged):
		writeErr(w, http.StatusConflict, "changed", "คำขอนี้เปลี่ยนไปแล้ว กรุณาโหลดใหม่")
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีร้านหรือสถานที่ชื่อนี้เพิ่งถูกสร้าง ลองอีกครั้ง")
	case err != nil:
		s.internal(w, "approve application", err)
	default:
		s.auditAs(r, "shop_application_approved", id, map[string]any{"shop": shop, "linkName": in.LinkName, "brandProven": in.BrandProven, "pinned": in.PlaceID == "" && in.Lat != nil,
			"trialDays": trial.Days, "trialCap": trial.Cap})
		writeJSON(w, http.StatusOK, map[string]string{"shopId": shop})
	}
}

// openShop makes the shop, its first branch, its owner and its link name: all or nothing.
func (s *Server) openShop(ctx context.Context, tx pgx.Tx, id string, in approval, trial trialGrant, by string) (shop string, err error) {
	var got string
	err = tx.QueryRow(ctx, `SELECT id::text FROM shop_applications WHERE id = $1 AND rev = $2 AND status = 'pending' FOR UPDATE`, id, in.Rev).Scan(&got)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		return "", errChanged
	}
	if err != nil {
		return "", err
	}
	list, err := s.loadApplications(ctx, tx, `WHERE a.id = $1`, id)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "", errChanged
	}
	a := list[0]
	place, branch := in.PlaceID, in.BranchName
	if place != "" {
		var name string
		err = tx.QueryRow(ctx, `SELECT name FROM places WHERE id = $1 AND kind IN ('mall', 'market')`, place).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", badInput{"ไม่พบห้างหรือตลาดนี้ กรุณาเลือกใหม่"}
		}
		branch = or(branch, name)
	} else {
		if in.Lat != nil {
			a.pinAt(*in.Lat, *in.Lng)
			if _, err = tx.Exec(ctx, `UPDATE shop_applications SET lat = $2, lng = $3, stations = $4 WHERE id = $1`, id, a.Lat, a.Lng, a.Stations); err != nil {
				return "", err
			}
		}
		var at whereabouts
		if at, err = approvedWhere(ctx, tx, &a, in); err != nil {
			return "", err
		}
		place, err = newStorePlace(ctx, tx, a, at, in.AreaID)
		if branch == "" {
			branch = string([]rune(at.label())[:min(maxPlaceName, utf8.RuneCountInString(at.label()))])
		}
	}
	if err != nil {
		return "", err
	}

	// Its code in the console is its link name, when no shop has that code.
	err = tx.QueryRow(ctx, `
		INSERT INTO workspaces (slug, name, category, hours, line_oa, logo_url, cover_url, claim_cap, trial_started_at, trial_ends_at)
		SELECT CASE WHEN $1::text = '' OR EXISTS (SELECT 1 FROM workspaces WHERE slug = $1) THEN $2 ELSE $1 END, $3, $4, $5, $6, $7, $8, $9, now(), $10 RETURNING id::text`,
		in.LinkName, "shop-"+strings.ToLower(randomCode(8)), a.ShopName, a.Category, a.Hours, a.LineOA, a.PhotoURL, a.CoverURL, trial.Cap, trialEnd(time.Now(), trial.Days)).Scan(&shop)
	if err != nil {
		return "", err
	}
	// Branches are behind row-level security.
	if _, err = tx.Exec(ctx, `SELECT set_config('app.workspace_id', $1, true)`, shop); err != nil {
		return "", err
	}
	floor := a.Floor
	if in.PlaceID == "" {
		floor = ""
	}
	if _, err = tx.Exec(ctx, `INSERT INTO branches (workspace_id, place_id, name, redeem_code, floor) VALUES ($1, $2, $3, $4, $5)`,
		shop, place, branch, randomCode(6), floor); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO memberships (workspace_id, user_id, role) VALUES ($1, $2, 'shop_owner')`, shop, a.CustomerID); err != nil {
		return "", err
	}
	if in.LinkName != "" {
		if err = setShopLink(ctx, tx, shop, in.LinkName, by, in.BrandProven, false); err != nil {
			return "", err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE shop_applications SET status = 'approved', note = '', workspace_id = $2, link_name = $3, reviewed_by = $4, reviewed_at = now()
		WHERE id = $1`, id, shop, in.LinkName, by)
	return shop, err
}

const pinAbroad = "ตำแหน่งต้องอยู่ในประเทศไทย"

// pinAt puts the shop there; the stations it named that are too far from it go.
func (a *shopApplication) pinAt(lat, lng float64) {
	a.Lat, a.Lng = &lat, &lng
	near := []string{}
	for _, id := range a.Stations {
		if st := stationByID(id); st != nil && metresBetween(lat, lng, st.Lat, st.Lng) <= farthestStation {
			near = append(near, id)
		}
	}
	a.Stations = near
}

// approvedWhere: what the shop said, with what the approver changed.
func approvedWhere(ctx context.Context, tx pgx.Tx, a *adminApplication, in approval) (whereabouts, error) {
	w := a.whereabouts()
	if w.Province != in.Province || w.District != in.District {
		w = whereabouts{Province: in.Province, District: in.District, Near: w.Near}
	}
	w.Spot = "" // only one of ours is kept; what the shop typed is for the approver
	if in.AreaID != "" {
		w.Near = ""
		err := tx.QueryRow(ctx, `SELECT name FROM areas WHERE id = $1 AND province = $2`, in.AreaID, in.Province).Scan(&w.Spot)
		if errors.Is(err, pgx.ErrNoRows) {
			return w, badInput{"จุดที่คนรู้จักไม่ได้อยู่ในจังหวัดนี้ กรุณาเลือกใหม่"}
		}
		return w, err
	}
	return w, nil
}

// newStorePlace: the place of a shop on its own. Places' names are unique, so
// the second "ก๋วยเตี๋ยวเรือ" gets its district behind its name.
func newStorePlace(ctx context.Context, tx pgx.Tx, a adminApplication, at whereabouts, areaID string) (id string, err error) {
	err = tx.QueryRow(ctx, `
		INSERT INTO places (name, province, tags, lat, lng, radius_m, kind, area_id, district)
		SELECT n.name, $3, $8::text[], $4, $5, $6, 'store', NULLIF($7::text, '')::uuid, $2::text
		FROM (SELECT $1::text AS name, 0 AS i UNION ALL SELECT $1::text || ' ' || $2::text, 1
		      UNION ALL SELECT $1::text || ' ' || $2::text || ' ' || g, g FROM generate_series(2, 50) g) n
		WHERE NOT EXISTS (SELECT 1 FROM places p WHERE p.name = n.name) ORDER BY n.i LIMIT 1
		RETURNING id::text`, a.ShopName, at.District, at.Province, a.Lat, a.Lng, storeRadius, areaID, at.tags()).Scan(&id)
	return id, err
}

// randomCode: easy to read out and type, no 0/O or 1/I/L.
func randomCode(n int) string {
	const letters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	for i := range b {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if err != nil {
			panic(err) // the system has no randomness: nothing safe to go on with
		}
		b[i] = letters[k.Int64()]
	}
	return string(b)
}
