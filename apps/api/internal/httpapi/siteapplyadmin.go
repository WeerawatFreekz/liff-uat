package httpapi

// The console's side of the website's form (siteapply.go): read, call, and
// say what became of it. Nothing here opens a shop; a shop that passes gets
// a link to the full form (shopinvite.go).

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
)

const siteApplicationsShown = 200

type adminSiteApplication struct {
	ID          string      `json:"id"`
	Ref         string      `json:"ref"`
	Status      string      `json:"status"` // new | talking | approved | rejected
	Rev         int         `json:"rev"`
	Role        string      `json:"role"`
	Kind        string      `json:"kind"`
	Name        string      `json:"name"`
	Category    string      `json:"category"`
	Size        string      `json:"size"`
	Channel     string      `json:"channel"`
	ProfileURL  string      `json:"profileUrl"`
	Province    string      `json:"province"`
	Where       string      `json:"where"`     // station, road and district: what customers would read; "" = in a mall, or not given
	Place       string      `json:"place"`     // "" = not given
	NearPlace   bool        `json:"nearPlace"` // only near that place
	PlaceNew    bool        `json:"placeNew"`  // not in our list
	ContactName string      `json:"contactName"`
	Phone       string      `json:"phone"` // masked; all of it: GET .../{id}/contact
	HasEmail    bool        `json:"hasEmail"`
	HasLine     bool        `json:"hasLine"`
	SamePhone   int         `json:"samePhone"` // other applications with this number
	Src         string      `json:"src"`
	Note        string      `json:"note"` // ours; the applicant never sees it
	ReviewedBy  string      `json:"reviewedBy"`
	ReviewedAt  *time.Time  `json:"reviewedAt"`
	CreatedAt   time.Time   `json:"createdAt"`
	Invite      *siteInvite `json:"invite"` // the latest link sent; null = none yet
}

var siteStatuses = oneOf("new", "talking", "approved", "rejected")

// GET /v1/admin/site-applications?status=&role=&q= — q: part of the name, or the AP- number.
func (s *Server) adminSiteApplications(w http.ResponseWriter, r *http.Request) {
	ctx, q := r.Context(), r.URL.Query()
	status, role, text := q.Get("status"), q.Get("role"), oneLine(q.Get("q"))
	out := struct {
		Counts map[string]int         `json:"counts"` // by status, of every application
		List   []adminSiteApplication `json:"list"`
		More   bool                   `json:"more"` // there are older ones than these
	}{Counts: map[string]int{}}

	rows, err := s.DB.Query(ctx, `SELECT status, count(*)::int FROM site_applications GROUP BY status`)
	if err == nil {
		var st string
		var n int
		_, err = pgx.ForEachRow(rows, []any{&st, &n}, func() error { out.Counts[st] = n; return nil })
	}
	if err == nil {
		// Those still to be dealt with: the longest waiting on top.
		rows, err = s.DB.Query(ctx, `
			SELECT a.id::text, a.ref, a.status, a.rev, a.role, a.kind, a.name, a.category, a.size, a.channel, a.profile_url, a.province,
				COALESCE(p.name, ar.name, a.place_other), a.place_id IS NULL AND a.area_id IS NULL AND a.place_other <> '',
				a.contact_name_enc, a.phone_enc, a.email_enc IS NOT NULL, a.line_id_enc IS NOT NULL,
				(SELECT count(*)::int FROM site_applications o WHERE o.phone_hash = a.phone_hash AND o.id <> a.id),
				a.src, a.note, a.reviewed_by, a.reviewed_at, a.created_at,
				a.invite_expires_at, a.invited_by, a.invite_claimed_at, a.invite_used_at,
				COALESCE((SELECT f.status FROM shop_applications f WHERE f.id = a.shop_application_id), ''),
				a.district, a.tambon, a.station, a.near_place, COALESCE(ar.name, '')
			FROM site_applications a LEFT JOIN places p ON p.id = a.place_id LEFT JOIN areas ar ON ar.id = a.area_id
			WHERE ($1 = '' OR a.status = $1) AND ($2 = '' OR a.role = $2)
				AND ($3 = '' OR position(lower($3) IN lower(a.name)) > 0 OR position(upper($3) IN a.ref) > 0)
			ORDER BY CASE WHEN a.status IN ('new', 'talking') THEN a.created_at END, a.created_at DESC
			LIMIT $4`, status, role, text, siteApplicationsShown+1)
	}
	if err == nil {
		out.List, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (adminSiteApplication, error) {
			var a adminSiteApplication
			var name, tel []byte
			var inv siteInvite
			var station, area string
			at := whereabouts{}
			var expires *time.Time
			err := row.Scan(&a.ID, &a.Ref, &a.Status, &a.Rev, &a.Role, &a.Kind, &a.Name, &a.Category, &a.Size, &a.Channel, &a.ProfileURL, &a.Province,
				&a.Place, &a.PlaceNew, &name, &tel, &a.HasEmail, &a.HasLine, &a.SamePhone, &a.Src, &a.Note, &a.ReviewedBy, &a.ReviewedAt, &a.CreatedAt,
				&expires, &inv.By, &inv.ClaimedAt, &inv.UsedAt, &inv.Shop,
				&at.District, &at.Tambon, &station, &a.NearPlace, &area)
			at.Province, at.Spot = a.Province, area
			if station != "" {
				at.Stations = []string{station}
			}
			if a.NearPlace {
				at.Near = a.Place
			} else if a.PlaceNew {
				at.Spot = a.Place
			}
			if a.Place == "" || area != "" || a.NearPlace || a.PlaceNew {
				a.Where = at.label()
			}
			if expires != nil {
				inv.ExpiresAt = *expires
				a.Invite = &inv
			}
			a.ContactName = s.decrypt(name)
			if e164 := s.decrypt(tel); e164 != "" {
				a.Phone = phone.Mask(e164)
			}
			return a, err
		})
	}
	if err != nil {
		s.internal(w, "site applications", err)
		return
	}
	if len(out.List) > siteApplicationsShown {
		out.List, out.More = out.List[:siteApplicationsShown], true
	}
	writeJSON(w, http.StatusOK, out)
}

type siteApplicationChecks struct {
	SamePhone  []samePhone   `json:"samePhone"`  // other applications with this number, newest first
	OwnerShops int           `json:"ownerShops"` // shops the number's account owns already
	Similar    []similarShop `json:"similar"`    // shops with a like name; only for a shop
}

type samePhone struct {
	Ref    string `json:"ref"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// GET /v1/admin/site-applications/{id}/checks
func (s *Server) adminSiteApplicationChecks(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), r.PathValue("id")
	var role, name string
	var hash []byte
	err := s.DB.QueryRow(ctx, `SELECT role, name, phone_hash FROM site_applications WHERE id = $1`, id).Scan(&role, &name, &hash)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบใบสมัครนี้")
		return
	}
	out := siteApplicationChecks{SamePhone: []samePhone{}, Similar: []similarShop{}}
	if err == nil {
		err = s.checkSiteApplication(ctx, id, role, name, hash, &out)
	}
	if err != nil {
		s.internal(w, "site application checks", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) checkSiteApplication(ctx context.Context, id, role, name string, hash []byte, out *siteApplicationChecks) error {
	rows, err := s.DB.Query(ctx, `SELECT ref, name, status FROM site_applications WHERE phone_hash = $1 AND id <> $2 ORDER BY created_at DESC LIMIT 5`, hash, id)
	if err != nil {
		return err
	}
	if out.SamePhone, err = pgx.CollectRows(rows, pgx.RowToStructByPos[samePhone]); err != nil {
		return err
	}
	if err = s.DB.QueryRow(ctx, `SELECT count(*)::int FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE u.phone_hash = $1 AND m.role = 'shop_owner'`, hash).Scan(&out.OwnerShops); err != nil || role != "shop" {
		return err
	}
	rows, err = s.DB.Query(ctx, similarSQL, name, nil, nil, "")
	if err != nil {
		return err
	}
	out.Similar, err = pgx.CollectRows(rows, pgx.RowToStructByPos[similarShop])
	return err
}

// GET /v1/admin/site-applications/{id}/contact — how to reach them; each look is logged.
func (s *Server) adminSiteApplicationContact(w http.ResponseWriter, r *http.Request) {
	var ref string
	var tel, mail, line []byte
	err := s.DB.QueryRow(r.Context(), `SELECT ref, phone_enc, email_enc, line_id_enc FROM site_applications WHERE id = $1`, r.PathValue("id")).
		Scan(&ref, &tel, &mail, &line)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบใบสมัครนี้")
		return
	}
	if err != nil {
		s.internal(w, "site application contact", err)
		return
	}
	s.auditAs(r, "site_application_contact_view", ref, nil)
	num := s.decrypt(tel)
	if num != "" {
		num = "0" + strings.TrimPrefix(num, "+66")
	}
	writeJSON(w, http.StatusOK, map[string]string{"phone": num, "email": s.decrypt(mail), "lineId": s.decrypt(line)})
}

// POST /v1/admin/site-applications/{id} {rev, status, note} — what became of it.
func (s *Server) adminSaveSiteApplication(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rev    int    `json:"rev"` // the one that was read
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	bad := func(msg string) { writeErr(w, http.StatusBadRequest, "bad_request", msg) }
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case !siteStatuses[in.Status]:
		bad("ข้อมูลไม่ถูกต้อง")
		return
	case utf8.RuneCountInString(in.Note) > 1000:
		bad("บันทึกยาวเกินไป ไม่เกิน 1,000 ตัวอักษร")
		return
	case in.Status == "rejected" && in.Note == "":
		bad("กรุณาบันทึกเหตุผลที่ไม่ผ่าน")
		return
	}
	var ref, was string
	err := s.DB.QueryRow(r.Context(), `
		UPDATE site_applications a SET status = $3, note = $4, rev = a.rev + 1, reviewed_by = $5, reviewed_at = now()
		FROM (SELECT id, status FROM site_applications WHERE id = $1 FOR UPDATE) old
		WHERE a.id = old.id AND a.rev = $2 RETURNING a.ref, old.status`, r.PathValue("id"), in.Rev, in.Status, in.Note, actorOf(r)).Scan(&ref, &was)
	switch {
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusConflict, "changed", "มีคนแก้ใบสมัครนี้ไปแล้ว กรุณาโหลดใหม่")
	case err != nil:
		s.internal(w, "save site application", err)
	default:
		// The note may name people: the log says only that it changed.
		s.auditAs(r, "site_application_save", ref, map[string]any{"from": was, "to": in.Status})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
