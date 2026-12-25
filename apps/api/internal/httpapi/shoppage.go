package httpapi

// A shop's own page: its picture, words, branches and coupons. People reach it
// by the shop's links and QR codes (shoplinks.go), or from inside the app.
// A private shop is found nowhere else: cardLive (home.go) leaves it out of
// every list. Rules: docs/shop-links-rules.md.

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	shopPageTTL = 5 * time.Second // a sign at an event sends its crowd to one page
	shopPageMax = 1000            // pages kept
	othersMax   = 4               // other shops shown on a shop's page
)

type shopFace struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	LogoURL  string     `json:"logoUrl"`
	CoverURL string     `json:"coverUrl"`         // else its shopfront
	Badges   []badgeTag `json:"badges,omitempty"` // on its page: with the reasons; in a list: kinds only
	i18n     translations
}

type shopBranch struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Place    string   `json:"place"`
	Province string   `json:"province"`
	Lat      *float64 `json:"lat"` // null: nobody has said where
	Lng      *float64 `json:"lng"`
	Paused   bool     `json:"paused"`
	Hours    string   `json:"hours"` // its own, or the shop's; "" = not said
	i18n     translations
	placeTr  translations
}

type pageCoupon struct {
	homeCard
	// Where it can be used; empty = the shop has no branches.
	Branches []string `json:"branches"`
	// Seats left at each branch, for a coupon with seats per branch.
	Seats map[string]int `json:"seats,omitempty"`
}

type shopPage struct {
	shopFace
	Category string       `json:"category"`
	About    string       `json:"about"`
	LineOA   string       `json:"lineOa"`
	Private  bool         `json:"private"`
	Branches []shopBranch `json:"branches"`
	Coupons  []pageCoupon `json:"coupons"`
}

func (p shopPage) in(lang string, claimed map[string]bool) shopPage {
	p.Name, p.About = p.i18n.title(lang, p.Name), p.i18n.description(lang, p.About)
	branches := make([]shopBranch, len(p.Branches))
	for i, b := range p.Branches {
		b.Name, b.Place = b.i18n.title(lang, b.Name), b.placeTr.title(lang, b.Place)
		branches[i] = b
	}
	coupons := make([]pageCoupon, len(p.Coupons))
	for i, c := range p.Coupons {
		c.homeCard = c.homeCard.in(lang)
		c.Claimed = claimed[c.ID]
		coupons[i] = c
	}
	p.Branches, p.Coupons = branches, coupons
	return p
}

type shopPages struct {
	mu     sync.Mutex
	m      map[string]shopPageAt
	flight flight
}

type shopPageAt struct {
	page shopPage
	err  error
	at   time.Time
}

func (c *shopPages) forget() {
	c.mu.Lock()
	c.m = nil
	c.mu.Unlock()
}

// shopPageOf reads a shop's page, at most once every shopPageTTL.
func (s *Server) shopPageOf(id string) (shopPage, error) {
	s.pages.mu.Lock()
	e, ok := s.pages.m[id]
	s.pages.mu.Unlock()
	if !ok || time.Since(e.at) > shopPageTTL {
		e, _ = s.pages.flight.do(id, func() any {
			// Not the visitor's context: others may be waiting for the same page.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			p, err := s.loadShopPage(ctx, id)
			e := shopPageAt{p, err, time.Now()}
			if err == nil || errors.Is(err, pgx.ErrNoRows) {
				s.pages.mu.Lock()
				defer s.pages.mu.Unlock()
				if s.pages.m == nil || len(s.pages.m) >= shopPageMax {
					s.pages.m = map[string]shopPageAt{}
				}
				s.pages.m[id] = e
			}
			return e
		}).(shopPageAt)
		if e.at.IsZero() {
			return shopPage{}, errors.New("shop page could not be read")
		}
	}
	return e.page, e.err
}

func (s *Server) loadShopPage(ctx context.Context, id string) (shopPage, error) {
	now := time.Now()
	p := shopPage{Branches: []shopBranch{}, Coupons: []pageCoupon{}}
	var full bool
	err := s.DB.QueryRow(ctx, `SELECT w.id::text, w.name, w.logo_url, COALESCE(NULLIF(w.cover_url, ''), w.photo_url), w.i18n,
		w.category, w.about, w.line_oa, w.private, `+shopFullSQL+` FROM workspaces w WHERE w.id = $1`, id).
		Scan(&p.ID, &p.Name, &p.LogoURL, &p.CoverURL, &p.i18n, &p.Category, &p.About, &p.LineOA, &p.Private, &full)
	if err != nil {
		return p, err
	}
	rows, err := s.DB.Query(ctx, `
		SELECT b.id::text, b.name, p.name, p.province, p.lat, p.lng, b.paused_at IS NOT NULL, COALESCE(NULLIF(b.hours, ''), w.hours), b.i18n, p.i18n
		FROM branches b JOIN places p ON p.id = b.place_id JOIN workspaces w ON w.id = b.workspace_id WHERE b.workspace_id = $1 ORDER BY b.name`, id)
	if err != nil {
		return p, err
	}
	if p.Branches, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (shopBranch, error) {
		var b shopBranch
		return b, r.Scan(&b.ID, &b.Name, &b.Place, &b.Province, &b.Lat, &b.Lng, &b.Paused, &b.Hours, &b.i18n, &b.placeTr)
	}); err != nil {
		return p, err
	}
	// Coupons taken off the lists of the app are left out here too; the full
	// ones stay, last.
	badges := s.badges()
	p.Badges = badges.shop(id)
	rows, err = s.DB.Query(ctx, cardSelect+` WHERE c.workspace_id = $1 AND c.status = 'open' AND c.closes_at > now() AND c.show_on_home
		ORDER BY c.granted_count >= c.capacity, c.opens_at > now(),`+boostDesc+`, c.closes_at LIMIT 200`, id)
	if err != nil {
		return p, err
	}
	cards, err := pgx.CollectRows(rows, scanCard(now, badges))
	if err != nil {
		return p, err
	}
	at := map[string]int{}
	for i, c := range cards {
		if full { // the shop takes no new claims now
			c.Phase, c.Remaining = "full", 0
		}
		at[c.ID] = i
		p.Coupons = append(p.Coupons, pageCoupon{homeCard: c, Branches: []string{}})
	}
	rows, err = s.DB.Query(ctx, `
		SELECT c.id::text, b.id::text, cb.quota, COALESCE(cb.granted, 0)
		FROM campaigns c JOIN branches b ON b.workspace_id = c.workspace_id JOIN places p ON p.id = b.place_id
		LEFT JOIN campaign_branches cb ON cb.campaign_id = c.id AND cb.branch_id = b.id
		WHERE c.workspace_id = $1 AND c.status = 'open' AND c.closes_at > now() AND `+nearBranch+` ORDER BY b.name`, id)
	if err != nil {
		return p, err
	}
	var coupon, branch string
	var quota *int
	var granted int
	_, err = pgx.ForEachRow(rows, []any{&coupon, &branch, &quota, &granted}, func() error {
		i, ok := at[coupon]
		if !ok {
			return nil
		}
		c := &p.Coupons[i]
		c.Branches = append(c.Branches, branch)
		if quota != nil {
			if c.Seats == nil {
				c.Seats = map[string]int{}
			}
			c.Seats[branch] = max(*quota-granted, 0)
			if full {
				c.Seats[branch] = 0
			}
		}
		return nil
	})
	return p, err
}

// otherShops: one coupon each of other shops, never of the kinds this one
// sells, those people like most first.
func (f *homeFeed) otherShops(p shopPage, claimed map[string]bool) []homeCard {
	kinds := map[string]bool{p.Category: p.Category != ""}
	for _, c := range p.Coupons {
		kinds[c.Category] = true
	}
	cands := slices.Clone(f.cands)
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].Pop > cands[j].Pop })
	seen, out := map[string]bool{p.ID: true}, []homeCard{}
	for _, k := range cands {
		c := f.cards[k.ID]
		if seen[c.shopID] || kinds[c.Category] || c.Phase != "open" || claimed[c.ID] {
			continue
		}
		seen[c.shopID] = true
		if out = append(out, c); len(out) == othersMax {
			break
		}
	}
	return out
}

// homeShops: the shops with something to claim, newest coupon first.
func (s *Server) homeShops(ctx context.Context) ([]shopFace, error) {
	badges := s.badges()
	rows, err := s.DB.Query(ctx, `
		SELECT w.id::text, w.name, w.logo_url, COALESCE(NULLIF(w.cover_url, ''), w.photo_url), w.i18n
		FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id
		WHERE`+cardLive+` AND c.show_on_home AND c.granted_count < c.capacity
		GROUP BY w.id ORDER BY max(c.created_at) DESC, w.name LIMIT $1`, listMax)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (shopFace, error) {
		var f shopFace
		err := r.Scan(&f.ID, &f.Name, &f.LogoURL, &f.CoverURL, &f.i18n)
		f.Badges = slim(badges.shop(f.ID))
		return f, err
	})
}

func shopsIn(list []shopFace, lang string) []shopFace {
	out := make([]shopFace, len(list))
	for i, f := range list {
		f.Name = f.i18n.title(lang, f.Name)
		out[i] = f
	}
	return out
}

var (
	shopCodeRe  = regexp.MustCompile(`^[A-Z0-9]{6,12}$`)
	errLinkShut = errors.New("this link was closed")
)

// shopEntry: the way someone came to a shop's page.
type shopEntry struct {
	shop, branch, channel, code string
	branchGone                  bool // the sign's branch is no longer there
}

// findShop: ?q=<code of a link or sign>, ?s=<link name>, ?c=<one of its
// coupons>, or ?id=<shop>, which does not open a private one.
func (s *Server) findShop(ctx context.Context, get func(string) string) (shopEntry, error) {
	var e shopEntry
	if code := strings.ToUpper(get("q")); code != "" {
		if !shopCodeRe.MatchString(code) {
			return e, pgx.ErrNoRows
		}
		var shut, sign bool
		err := s.DB.QueryRow(ctx, `SELECT workspace_id::text, COALESCE(branch_id::text, ''), channel, closed_at IS NOT NULL, for_branch
			FROM shop_links WHERE code = $1`, code).Scan(&e.shop, &e.branch, &e.channel, &shut, &sign)
		if err == nil && shut {
			err = errLinkShut
		}
		e.code, e.branchGone = code, sign && e.branch == ""
		return e, err
	}
	if name := strings.ToLower(get("s")); name != "" {
		if linkProblem(name, 2) != "" {
			return e, pgx.ErrNoRows
		}
		return e, s.DB.QueryRow(ctx, `SELECT workspace_id::text FROM link_names WHERE name = $1 AND kind = 'shop'`, name).Scan(&e.shop)
	}
	if id := get("c"); couponIDRe.MatchString(id) {
		return e, s.DB.QueryRow(ctx, `SELECT workspace_id::text FROM campaigns WHERE id = $1`, id).Scan(&e.shop)
	}
	if id := get("id"); couponIDRe.MatchString(id) {
		return e, s.DB.QueryRow(ctx, `SELECT id::text FROM workspaces WHERE id = $1 AND NOT private`, id).Scan(&e.shop)
	}
	return e, pgx.ErrNoRows
}

// GET /v1/shop-page (findShop) — a shop's page. Signed in or not: a sign is
// scanned by people who have never been here. open=1: they just came by the
// link, so it is counted.
func (s *Server) customerShopPage(w http.ResponseWriter, r *http.Request) {
	ctx, q := r.Context(), r.URL.Query()
	e, err := s.findShop(ctx, q.Get)
	var p shopPage
	if err == nil {
		p, err = s.shopPageOf(e.shop)
	}
	switch {
	case errors.Is(err, errLinkShut):
		writeErr(w, http.StatusGone, "link_closed", "ลิงก์หรือ QR นี้เลิกใช้แล้ว ขอลิงก์ใหม่จากร้าน")
		return
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านนี้ หรือร้านเลิกร่วมกับเราแล้ว")
		return
	case err != nil:
		s.internal(w, "shop page", err)
		return
	}
	who, claimed := clientIP(r), map[string]bool{}
	if sess, ok := sessionFrom(r); ok {
		who = sess.UserID
		if claimed, err = s.userClaims(ctx, sess.UserID); err != nil {
			s.internal(w, "shop page claims", err)
			return
		}
	}
	if e.code != "" && q.Get("open") == "1" {
		// Once a minute per person, so a page that reloads does not look like a crowd.
		if ok, err := s.Redis.SetNX(ctx, "slo:"+e.code+":"+who, "1", time.Minute).Result(); err == nil && ok {
			s.stats.link(e.code, "")
		}
	}
	lang := langOf(r)
	out := struct {
		Shop shopPage `json:"shop"`
		// The branch of the sign that was scanned; "" = to be chosen.
		Branch string `json:"branch"`
		// That branch is closed for now, or gone.
		BranchClosed bool       `json:"branchClosed"`
		Channel      string     `json:"channel"` // of the link: rich_menu | facebook | sign | other; "" = none
		Others       []homeCard `json:"others"`  // coupons of other shops; none for a private shop
		Now          time.Time  `json:"now"`
	}{Shop: p.in(lang, claimed), Branch: e.branch, BranchClosed: e.branchGone, Channel: e.channel, Others: []homeCard{}, Now: time.Now()}
	if e.branch != "" {
		i := slices.IndexFunc(p.Branches, func(b shopBranch) bool { return b.ID == e.branch })
		if i < 0 || p.Branches[i].Paused {
			out.Branch, out.BranchClosed = "", true
		}
	}
	if !p.Private {
		feed, err := s.loadHomeFeed(ctx)
		if err != nil {
			s.Log.WarnContext(ctx, "other shops", "err", err) // the shop's page still works
		} else {
			out.Others = forPerson(feed.otherShops(p, claimed), claimed, lang)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// shopHead: seoHeadHTML for a shop's link (/q/<code>, /s/<name>). Whatever
// goes wrong, the app's own head is still right.
func (s *Server) shopHead(ctx context.Context, v *seoView, get func(string) string) {
	page := "/q/" + strings.ToUpper(get("q"))
	if get("q") == "" {
		if page = "/s/" + strings.ToLower(get("s")); get("s") == "" {
			return
		}
	}
	e, err := s.findShop(ctx, func(k string) string {
		if k == "q" || k == "s" {
			return get(k)
		}
		return ""
	})
	var p shopPage
	if err == nil {
		p, err = s.shopPageOf(e.shop)
	}
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, errLinkShut) {
			s.Log.Warn("seo head of a shop", "err", err)
		}
		return
	}
	v.asShop(p, page)
}

func (v *seoView) asShop(p shopPage, page string) {
	v.Page = page
	v.Indexed = false // search results hold the app, not links and signs
	v.Title = "คูปองของ " + p.Name
	v.Description = or(p.About, "ดูและรับคูปองของร้านได้เลย คูปองให้บริการโดย SLUXPOP")
	if p.CoverURL != "" {
		v.ImageURL = p.CoverURL
	}
}
