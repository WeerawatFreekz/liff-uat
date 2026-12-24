package httpapi

// What a shop shows on its page (shoppage.go), whether it is found in SLUXPOP,
// and the links and QR signs that lead to it. The shop sets its page itself;
// codes are made, closed and made anew by SLUXPOP (docs/shop-links-rules.md).

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
)

const (
	maxAbout     = 300 // letters of a shop's introduction, in Thai
	maxAboutI18n = 600 // English needs about twice as many
	maxLinkNote  = 60
	maxShopLinks = 60 // open extra ones of a shop
	linkCodeLen  = 8
)

type shopLink struct {
	Code     string `json:"code"`
	Channel  string `json:"channel"`  // rich_menu | facebook | sign | other
	BranchID string `json:"branchId"` // a sign's; "" = the shop
	Note     string `json:"note"`     // "" = one of those every shop has
	URL      string `json:"url"`
	Opens    int    `json:"opens"`  // last 30 days
	Claims   int    `json:"claims"` // last 30 days
}

type shopPageSettings struct {
	Name     string       `json:"name"`
	LogoURL  string       `json:"logoUrl"`
	CoverURL string       `json:"coverUrl"`
	PhotoURL string       `json:"photoUrl"` // the shopfront, shown while there is no cover
	About    string       `json:"about"`
	I18n     translations `json:"i18n"` // the introduction in other languages, as description
	LineOA   string       `json:"lineOa"`
	Private  bool         `json:"private"`
	LinkName string       `json:"linkName"` // "" = none
	NameURL  string       `json:"nameUrl"`
	Branches []branchRef  `json:"branches"`
	Links    []shopLink   `json:"links"`
}

// linkURL: where a code leads. Rich menus and signs open the app in LINE;
// other places may be read on a computer, so they open the web app.
func (s *Server) linkURL(channel, code string) string {
	if s.LiffID != "" && (channel == "rich_menu" || channel == "sign") {
		return "https://miniapp.line.me/" + s.LiffID + "/q/" + code
	}
	return s.WebURL + "/q/" + code
}

// newShopLink makes a code nobody has had.
func newShopLink(ctx context.Context, tx pgx.Tx, ws, channel, branch, note, by string) (string, error) {
	for range 5 {
		code := randomCode(linkCodeLen)
		tag, err := tx.Exec(ctx, `INSERT INTO shop_links (code, workspace_id, channel, branch_id, for_branch, note, created_by)
			VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $4 <> '', $5, $6) ON CONFLICT (code) DO NOTHING`, code, ws, channel, branch, note, by)
		if err != nil || tag.RowsAffected() == 1 {
			return code, err
		}
	}
	return "", errors.New("no free link code")
}

// ensureLinks gives the shop the links every shop has: rich menu, Facebook,
// and a sign for each branch (or one for the shop).
func ensureLinks(ctx context.Context, tx pgx.Tx, ws string, branches []branchRef, have []shopLink) (made bool, err error) {
	type slot struct{ channel, branch string }
	want := []slot{{"rich_menu", ""}, {"facebook", ""}}
	for _, b := range branches {
		want = append(want, slot{"sign", b.ID})
	}
	if len(branches) == 0 {
		want = append(want, slot{"sign", ""})
	}
	for _, w := range want {
		if slices.ContainsFunc(have, func(l shopLink) bool { return l.Note == "" && l.Channel == w.channel && l.BranchID == w.branch }) {
			continue
		}
		if _, err := newShopLink(ctx, tx, ws, w.channel, w.branch, "", ""); err != nil {
			return made, err
		}
		made = true
	}
	return made, nil
}

func (s *Server) openLinks(ctx context.Context, tx pgx.Tx, ws string) ([]shopLink, error) {
	rows, err := tx.Query(ctx, `
		SELECT l.code, l.channel, COALESCE(l.branch_id::text, ''), l.note, COALESCE(sum(d.opens), 0)::int, COALESCE(sum(d.claims), 0)::int
		FROM shop_links l LEFT JOIN branches b ON b.id = l.branch_id
		LEFT JOIN shop_link_days d ON d.code = l.code AND d.day > (now() AT TIME ZONE 'Asia/Bangkok')::date - 30
		WHERE l.workspace_id = $1 AND l.closed_at IS NULL AND (l.branch_id IS NOT NULL OR NOT l.for_branch)
		GROUP BY l.code, b.name ORDER BY l.note <> '', array_position(ARRAY['rich_menu', 'facebook', 'sign'], l.channel), b.name, l.created_at, l.code`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (shopLink, error) {
		var l shopLink
		err := r.Scan(&l.Code, &l.Channel, &l.BranchID, &l.Note, &l.Opens, &l.Claims)
		l.URL = s.linkURL(l.Channel, l.Code)
		return l, err
	})
}

// loadShopSettings reads the page of the back office; links that are missing
// are made on the way.
func (s *Server) loadShopSettings(ctx context.Context, ws string) (shopPageSettings, error) {
	p := shopPageSettings{}
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Locked, so two people opening the page at once do not make two of each.
		if err := tx.QueryRow(ctx, `SELECT name, logo_url, cover_url, photo_url, about, i18n, line_oa, private,
			COALESCE((SELECT l.name FROM link_names l WHERE l.workspace_id = w.id AND l.current), '')
			FROM workspaces w WHERE id = $1 FOR UPDATE`, ws).
			Scan(&p.Name, &p.LogoURL, &p.CoverURL, &p.PhotoURL, &p.About, &p.I18n, &p.LineOA, &p.Private, &p.LinkName); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id::text, name FROM branches WHERE workspace_id = $1 ORDER BY name`, ws)
		if err != nil {
			return err
		}
		if p.Branches, err = pgx.CollectRows(rows, pgx.RowToStructByPos[branchRef]); err != nil {
			return err
		}
		if p.Links, err = s.openLinks(ctx, tx, ws); err != nil {
			return err
		}
		made, err := ensureLinks(ctx, tx, ws, p.Branches, p.Links)
		if err != nil || !made {
			return err
		}
		p.Links, err = s.openLinks(ctx, tx, ws)
		return err
	})
	for lang, w := range p.I18n { // the name in other languages has its own form
		p.I18n[lang] = words{Description: w.Description}
	}
	if p.LinkName != "" {
		p.NameURL = s.WebURL + "/s/" + p.LinkName
	}
	return p, err
}

type shopPageInput struct {
	LogoURL  string       `json:"logoUrl"`
	CoverURL string       `json:"coverUrl"`
	About    string       `json:"about"`
	I18n     translations `json:"i18n"`
	LineOA   string       `json:"lineOa"`
}

// clean tidies the page and says what is wrong, in Thai, or "".
func (in *shopPageInput) clean(s *Server) string {
	in.About, in.LogoURL, in.CoverURL = strings.TrimSpace(in.About), strings.TrimSpace(in.LogoURL), strings.TrimSpace(in.CoverURL)
	in.LineOA = strings.ToLower(strings.TrimSpace(in.LineOA))
	if in.LineOA != "" && !strings.HasPrefix(in.LineOA, "@") {
		in.LineOA = "@" + in.LineOA
	}
	for lang, w := range in.I18n {
		in.I18n[lang] = words{Description: w.Description}
	}
	switch {
	case utf8.RuneCountInString(in.About) > maxAbout:
		return "คำแนะนำร้านยาวได้ไม่เกิน 300 ตัวอักษร"
	case in.LineOA != "" && !lineOARe.MatchString(in.LineOA):
		return "LINE OA ต้องเป็น ID เช่น @padaeng"
	case !s.validImageURL(in.LogoURL) || !s.validImageURL(in.CoverURL):
		return s.imageURLMessage()
	}
	return s.cleanI18n(in.I18n, 0, maxAboutI18n)
}

func (s *Server) saveShopPage(ctx context.Context, ws string, in shopPageInput) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT i18n FROM workspaces WHERE id = $1 FOR UPDATE`, ws).Scan(&raw); err != nil {
			return err
		}
		tr := translations{}
		if err := json.Unmarshal(raw, &tr); err != nil {
			return err
		}
		for lang := range languages {
			w := tr[lang]
			w.Description = in.I18n[lang].Description
			if tr[lang] = w; w == (words{}) {
				delete(tr, lang)
			}
		}
		_, err := tx.Exec(ctx, `UPDATE workspaces SET logo_url = $2, cover_url = $3, about = $4, line_oa = $5, i18n = $6::jsonb WHERE id = $1`,
			ws, in.LogoURL, in.CoverURL, in.About, in.LineOA, tr)
		return err
	})
	if err == nil {
		s.pages.forget()
		s.home.forget()
	}
	return err
}

// setShopPrivate reports whether it changed.
func (s *Server) setShopPrivate(ctx context.Context, ws string, private bool) (bool, error) {
	var was bool
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT private FROM workspaces WHERE id = $1 FOR UPDATE`, ws).Scan(&was); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE workspaces SET private = $2 WHERE id = $1`, ws, private)
		return err
	})
	if err == nil {
		s.pages.forget()
		s.home.forget()
		s.search.forget()
	}
	return was != private, err
}

func (s *Server) shopFound(w http.ResponseWriter, what string, err error) bool {
	msg, bad := asBadInput(err)
	switch {
	case err == nil:
		return true
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านหรือลิงก์นี้")
	default:
		s.internal(w, what, err)
	}
	return false
}

// readShopPage reads and checks the page's form.
func (s *Server) readShopPage(w http.ResponseWriter, r *http.Request) (in shopPageInput, ok bool) {
	if !readJSON(w, r, &in) {
		return in, false
	}
	if msg := in.clean(s); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return in, false
	}
	return in, true
}

type visibility struct {
	Private bool `json:"private"`
}

// ---------------------------------------------------------------------------
// the shop's back office

// GET /v1/vendor/shops/{ws}/page
func (s *Server) vendorShopPage(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	p, err := s.loadShopSettings(r.Context(), m.Workspace)
	if !s.shopFound(w, "vendor shop page", err) {
		return
	}
	// The signs of branches they do not work at stay with those who do.
	p.Branches = slices.DeleteFunc(p.Branches, func(b branchRef) bool { return !m.sees(b.ID) })
	p.Links = slices.DeleteFunc(p.Links, func(l shopLink) bool { return l.BranchID != "" && !m.sees(l.BranchID) })
	writeJSON(w, http.StatusOK, p)
}

// PUT /v1/vendor/shops/{ws}/page {logoUrl, coverUrl, about, i18n, lineOa}
func (s *Server) vendorSaveShopPage(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	in, ok := s.readShopPage(w, r)
	if !ok || !s.shopFound(w, "save shop page", s.saveShopPage(r.Context(), m.Workspace, in)) {
		return
	}
	s.shopLog(r, m, "shop.page_save", "shop", m.Workspace, activity.OK, "", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PUT /v1/vendor/shops/{ws}/visibility {private}
func (s *Server) vendorSetVisibility(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	var in visibility
	if !readJSON(w, r, &in) {
		return
	}
	changed, err := s.setShopPrivate(r.Context(), m.Workspace, in.Private)
	if !s.shopFound(w, "shop visibility", err) {
		return
	}
	if changed {
		s.shopLog(r, m, "shop.visibility", "shop", m.Workspace, activity.OK, "", map[string]any{"private": in.Private})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /v1/vendor/shops/{ws}/images {"data": "<base64 of the picture>"} — its logo or cover.
func (s *Server) vendorPicture(w http.ResponseWriter, r *http.Request) {
	s.takePicture(w, r, "rl:shoppage:"+memberFrom(r).Workspace)
}

// The logo as a data: address, for the QR sign: a browser does not let a page
// save a drawing with a picture of another domain in it. "" = none.
func (s *Server) writeLogo(w http.ResponseWriter, r *http.Request, ws string) {
	var u string
	if err := s.DB.QueryRow(r.Context(), `SELECT logo_url FROM workspaces WHERE id = $1`, ws).Scan(&u); !s.shopFound(w, "shop logo", err) {
		return
	}
	data := ""
	if s.Images != nil && s.Images.Owns(u) {
		if b, err := s.Images.Get(r.Context(), u); err != nil {
			s.Log.Warn("shop logo", "err", err) // the sign shows a letter instead
		} else {
			data = "data:" + http.DetectContentType(b) + ";base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"data": data})
}

// GET /v1/vendor/shops/{ws}/logo
func (s *Server) vendorLogo(w http.ResponseWriter, r *http.Request) {
	s.writeLogo(w, r, memberFrom(r).Workspace)
}

// GET /v1/admin/workspaces/{ws}/logo
func (s *Server) adminLogo(w http.ResponseWriter, r *http.Request) {
	s.writeLogo(w, r, r.PathValue("ws"))
}

// ---------------------------------------------------------------------------
// Admin

// GET /v1/admin/workspaces/{ws}/page
func (s *Server) adminShopPage(w http.ResponseWriter, r *http.Request) {
	p, err := s.loadShopSettings(r.Context(), r.PathValue("ws"))
	if s.shopFound(w, "admin shop page", err) {
		writeJSON(w, http.StatusOK, p)
	}
}

// PUT /v1/admin/workspaces/{ws}/page {logoUrl, coverUrl, about, i18n, lineOa}
func (s *Server) adminSaveShopPage(w http.ResponseWriter, r *http.Request) {
	ws := r.PathValue("ws")
	in, ok := s.readShopPage(w, r)
	if !ok || !s.shopFound(w, "save shop page", s.saveShopPage(r.Context(), ws, in)) {
		return
	}
	s.auditAs(r, "shop_page_save", ws, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PUT /v1/admin/workspaces/{ws}/visibility {private}
func (s *Server) adminSetVisibility(w http.ResponseWriter, r *http.Request) {
	ws := r.PathValue("ws")
	var in visibility
	if !readJSON(w, r, &in) {
		return
	}
	changed, err := s.setShopPrivate(r.Context(), ws, in.Private)
	if !s.shopFound(w, "shop visibility", err) {
		return
	}
	if changed {
		s.auditAs(r, "shop_visibility", ws, map[string]any{"private": in.Private})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /v1/admin/workspaces/{ws}/links {channel, branchId, note} — one more
// link, for a channel or a sign of its own: "TikTok", "โต๊ะ 5".
func (s *Server) adminAddShopLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Channel  string `json:"channel"`
		BranchID string `json:"branchId"`
		Note     string `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Note = oneLine(in.Note)
	msg := ""
	switch {
	case !slices.Contains([]string{"rich_menu", "facebook", "sign", "other"}, in.Channel):
		msg = "กรุณาเลือกช่องทาง"
	case in.Note == "" || utf8.RuneCountInString(in.Note) > maxLinkNote:
		msg = "กรุณาใส่ชื่อเรียกลิงก์ ไม่เกิน 60 ตัวอักษร"
	case in.Channel != "sign" && in.BranchID != "":
		msg = "เลือกสาขาได้เฉพาะป้าย QR"
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx, ws := r.Context(), r.PathValue("ws")
	var code string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var n int
		var there bool
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM shop_links WHERE workspace_id = w.id AND closed_at IS NULL AND note <> ''),
			$2 = '' OR EXISTS (SELECT 1 FROM branches WHERE workspace_id = w.id AND id::text = $2) FROM workspaces w WHERE id = $1 FOR UPDATE`,
			ws, in.BranchID).Scan(&n, &there); err != nil {
			return err
		}
		if !there {
			return badInput{"มีสาขาที่ไม่ใช่ของร้านนี้"}
		}
		if n >= maxShopLinks {
			return badInput{"ร้านนี้มีลิงก์เพิ่มครบ 60 ลิงก์แล้ว ปิดลิงก์ที่ไม่ใช้ก่อน"}
		}
		var err error
		code, err = newShopLink(ctx, tx, ws, in.Channel, in.BranchID, in.Note, actorOf(r))
		return err
	})
	if !s.shopFound(w, "add shop link", err) {
		return
	}
	s.auditAs(r, "shop_link_add", ws, map[string]any{"code": code, "channel": in.Channel, "branch": in.BranchID, "note": in.Note})
	writeJSON(w, http.StatusCreated, map[string]string{"code": code})
}

// POST /v1/admin/workspaces/{ws}/links/{code}/close {renew} — the link stops
// working for good. renew: a new code takes its place, as for a sign that was
// lost or covered with another. One every shop has is always renewed.
func (s *Server) adminCloseShopLink(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Renew bool `json:"renew"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, ws, code := r.Context(), r.PathValue("ws"), r.PathValue("code")
	var next string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var channel, branch, note string
		if err := tx.QueryRow(ctx, `UPDATE shop_links SET closed_at = now(), closed_by = $3
			WHERE code = $2 AND workspace_id = $1 AND closed_at IS NULL RETURNING channel, COALESCE(branch_id::text, ''), note`,
			ws, code, actorOf(r)).Scan(&channel, &branch, &note); err != nil {
			return err
		}
		if !in.Renew && note != "" {
			return nil
		}
		var err error
		next, err = newShopLink(ctx, tx, ws, channel, branch, note, actorOf(r))
		return err
	})
	if !s.shopFound(w, "close shop link", err) {
		return
	}
	s.auditAs(r, "shop_link_close", ws, map[string]any{"code": code, "newCode": next})
	writeJSON(w, http.StatusOK, map[string]string{"code": next})
}

// ---------------------------------------------------------------------------
// counts of each link (shop_link_days), added up in memory like appStats

type linkKey struct{ day, code, coupon string } // coupon "" = the link was opened

func (a *appStats) link(code, coupon string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.links == nil {
		a.links = map[linkKey]int{}
	}
	a.links[linkKey{time.Now().In(thaiTime).Format("2006-01-02"), code, coupon}]++
}

func (a *appStats) takeLinks() map[linkKey]int {
	a.mu.Lock()
	defer a.mu.Unlock()
	m := a.links
	a.links = nil
	return m
}

// countLinkClaim: a coupon was claimed by someone who came by a link
// (?link=<code>). Counted once per person and coupon.
func (s *Server) countLinkClaim(r *http.Request, coupon, user string) {
	code := r.URL.Query().Get("link")
	if !shopCodeRe.MatchString(code) {
		return
	}
	if ok, err := s.Redis.SetNX(r.Context(), "slc:"+coupon+":"+user, "1", 24*time.Hour).Result(); err == nil && ok {
		s.stats.link(code, coupon)
	}
}

func (s *Server) flushLinks(ctx context.Context) {
	m := s.stats.takeLinks()
	if len(m) == 0 {
		return
	}
	var days, codes, coupons []string
	var ns []int32
	for k, n := range m {
		days, codes, coupons, ns = append(days, k.day), append(codes, k.code), append(coupons, k.coupon), append(ns, int32(n)) //nolint:gosec // a few seconds of opens
	}
	// A code that does not exist, or a coupon of another shop, counts for nothing.
	if _, err := s.DB.Exec(ctx, `
		INSERT INTO shop_link_days (day, code, opens, claims)
		SELECT x.day, x.code, COALESCE(sum(x.n) FILTER (WHERE x.coupon = ''), 0), COALESCE(sum(x.n) FILTER (WHERE x.coupon <> ''), 0)
		FROM unnest($1::date[], $2::text[], $3::text[], $4::int[]) AS x(day, code, coupon, n)
		JOIN shop_links l ON l.code = x.code
		WHERE x.coupon = '' OR EXISTS (SELECT 1 FROM campaigns c WHERE c.id::text = x.coupon AND c.workspace_id = l.workspace_id)
		GROUP BY x.day, x.code ORDER BY x.code, x.day
		ON CONFLICT (code, day) DO UPDATE SET opens = shop_link_days.opens + EXCLUDED.opens, claims = shop_link_days.claims + EXCLUDED.claims`,
		days, codes, coupons, ns); err != nil {
		s.Log.Warn("link stats", "err", err) // lost: only counts
	}
}
