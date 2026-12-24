package httpapi

// Homepage feed: banners and shelves of campaigns (migration 0006).
//
// The feed is the same for everyone (no tiers or personalisation yet), so it
// is built once and cached for homeTTL; only "which of these did I already
// claim" is per person.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
)

const homeTTL = 15 * time.Second

// Thailand has no daylight saving: a fixed zone needs no tzdata in the image.
var thaiTime = time.FixedZone("ICT", 7*3600)

type homeCard struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	ImageURL   string     `json:"imageUrl"`
	ShopName   string     `json:"shopName"`
	Capacity   int        `json:"capacity"`
	Remaining  int        `json:"remaining"`
	OpensAt    time.Time  `json:"opensAt"`
	ClosesAt   time.Time  `json:"closesAt"`
	Phase      string     `json:"phase"` // upcoming | open | full | closed
	Claimed    bool       `json:"claimed"`
	UsedHere   int        `json:"usedHere,omitempty"` // behind a place, hot first: people who used it there in 7 days, from hotShown up
	Category   string     `json:"category"`
	ByBranch   bool       `json:"byBranch"`             // seats per branch: the total says nothing to the customer
	BranchID   string     `json:"branchId,omitempty"`   // in a place's list: the branch there, chosen for them
	UseMinutes int        `json:"useMinutes,omitempty"` // to use it after claiming
	Badges     []badgeTag `json:"badges,omitempty"`     // of its shop, the one to show first (badges_app.go)
	shopID     string
	series     string
	i18n       translations
	shopI18n   translations
}

func (c homeCard) in(lang string) homeCard {
	c.Title, c.ImageURL, c.ShopName = c.i18n.title(lang, c.Title), c.i18n.image(lang, c.ImageURL), c.shopI18n.title(lang, c.ShopName)
	return c
}

type homeBanner struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	ImageURL   string  `json:"imageUrl"`
	Target     string  `json:"target"`     // none | coupon | coupons | series
	CampaignID *string `json:"campaignId"` // coupon
	Series     string  `json:"series"`     // series: the campaign's name
	i18n       translations
}

// What customers call a campaign: coupons sharing a name (series).
type homeSeries struct {
	Name     string `json:"name"`  // what its list is asked for by
	Title    string `json:"title"` // what customers read
	ImageURL string `json:"imageUrl"`
	Coupons  int    `json:"coupons"`
	Near     bool   `json:"near,omitempty"` // the "near me" campaign
	i18n     translations
}

type homeCategory struct {
	ID      string `json:"id"`
	Coupons int    `json:"coupons"`
}

type homeShelf struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Kind  string     `json:"kind"`
	Items []homeCard `json:"items"`          // never null
	More  bool       `json:"more,omitempty"` // more behind "ดูทั้งหมด" (homeList ?shelf=)
	// Instead of items, on the shelves that lead to a list of coupons:
	Series     []homeSeries   `json:"series,omitempty"`     // series_cards
	Categories []homeCategory `json:"categories,omitempty"` // category_cards, for apps opened before buttons
	Buttons    []homeButton   `json:"buttons,omitempty"`    // category_cards
	Wallet     []myClaim      `json:"wallet,omitempty"`     // wallet: the person's usable coupons, ending soonest first
	Shops      []shopFace     `json:"shops,omitempty"`      // shops: those with coupons to claim

	max      int          // for_you, wallet: filled per person up to this many
	names    []string     // series_cards, series: which campaigns
	category string       // category
	buttons  []homeButton // category_cards as set in the console; nil = one per category
	i18n     translations
}

type seriesInfo struct {
	image, description string
	i18n               translations
	boost              int // its level now: 2 pinned, 1 recommended
}

type homeFeed struct {
	Banners []homeBanner `json:"banners"`
	Shelves []homeShelf  `json:"shelves"`
	Now     time.Time    `json:"now"`
	Near    *nearInfo    `json:"near"` // null: switched off, or no coupon in any place

	// Open campaigns that can still be claimed, for the "For you" shelf.
	cands []recs.Candidate
	cards map[string]homeCard

	// The lists behind banners and campaign cards (homeList).
	series      map[string][]homeCard
	seriesInfo  map[string]seriesInfo
	seriesNow   map[string]string // earlier name -> name
	bannerItems map[string][]homeCard
	shelfItems  map[string][]homeCard   // shelf id: its coupons, up to listMax
	shelfSeries map[string][]homeSeries // series_cards shelf id: its campaigns, up to listMax
	shelfShops  map[string][]shopFace   // shops shelf id: its shops, up to listMax
	places      []nearPlace
}

type homeCache struct {
	mu   sync.Mutex
	feed *homeFeed
	at   time.Time
}

func (c *homeCache) forget() {
	c.mu.Lock()
	c.feed = nil
	c.mu.Unlock()
}

// Shown before the admin has made any shelf, so the page is never empty.
var defaultShelves = []homeShelf{
	{ID: "00000000-0000-0000-0000-000000000005", Title: "เลือกตามหมวดหมู่", Kind: "category_cards"},
	{ID: "00000000-0000-0000-0000-000000000007", Title: "ร้านใน SLUXPOP", Kind: "shops"},
	{ID: "00000000-0000-0000-0000-000000000006", Title: "แคมเปญ", Kind: "series_cards"},
	{ID: "00000000-0000-0000-0000-000000000003", Title: "ยอดนิยม", Kind: "popular"},
	{ID: "00000000-0000-0000-0000-000000000004", Title: "แนะนำสำหรับคุณ", Kind: "for_you"},
	{ID: "00000000-0000-0000-0000-000000000001", Title: "เปิดรับอยู่ตอนนี้", Kind: "open_now"},
	{ID: "00000000-0000-0000-0000-000000000002", Title: "เร็วๆ นี้", Kind: "upcoming"},
}

const cardSelect = `
	SELECT c.id::text, c.title, c.image_url, w.name, c.capacity, c.granted_count, c.opens_at, c.closes_at, c.status,
	       c.category, c.workspace_id::text, c.branch_quota, c.series, ` + couponI18n + `, w.i18n, COALESCE(c.use_minutes, 0)
	FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id`

// Live campaigns only: published, not closed. Drafts are hidden by RLS too.
// Not those of a shop that takes no new claims now (trial.go), nor of a
// private one, which is reached by its own links only (shoppage.go).
const cardLive = ` c.status = 'open' AND c.closes_at > now()
	AND NOT EXISTS (SELECT 1 FROM workspaces w WHERE w.id = c.workspace_id AND (w.private OR ` + shopFullSQL + `))`

// The coupon's level while it lasts (migration 0028): pinned 2, recommended 1.
// Shelves the system fills put higher levels first and keep their own order
// within a level; those the admin orders (manual, banner) and "Most popular"
// do not use it.
const boostDesc = ` (CASE WHEN c.boost_until > now() THEN c.boost ELSE 0 END) DESC`

var shelfQueries = map[string]string{
	"open_now": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.opens_at <= now()
		AND c.granted_count < c.capacity ORDER BY` + boostDesc + `, c.closes_at LIMIT $1`,
	"upcoming": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.opens_at > now()
		ORDER BY` + boostDesc + `, c.opens_at LIMIT $1`,
	"ending_soon": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.opens_at <= now()
		AND c.granted_count < c.capacity AND c.closes_at < now() + interval '3 days' ORDER BY` + boostDesc + `, c.closes_at LIMIT $1`,
	"newest": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home ORDER BY` + boostDesc + `, c.created_at DESC LIMIT $1`,
	// Picked by the admin: shown even if the campaign is off the automatic shelves.
	"manual": cardSelect + ` JOIN home_shelf_items i ON i.campaign_id = c.id AND i.shelf_id = $2
		WHERE` + cardLive + ` ORDER BY i.sort, c.opens_at LIMIT $1`,
	// Behind a banner with several coupons: picked by the admin, like manual.
	"banner": cardSelect + ` JOIN home_banner_items i ON i.campaign_id = c.id AND i.banner_id = $2
		WHERE` + cardLive + ` ORDER BY i.sort, c.opens_at LIMIT $1`,
	"category": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.granted_count < c.capacity
		AND c.category = $2 ORDER BY c.opens_at > now(),` + boostDesc + `, c.closes_at LIMIT $1`,
	// Every campaign's coupons: those that can be claimed now first, full ones last.
	"all_series": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.series <> ''
		ORDER BY c.granted_count >= c.capacity, c.opens_at > now(),` + boostDesc + `, c.closes_at LIMIT $1`,
	// Of shops with branches, so in places: for "near me".
	"placed": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.granted_count < c.capacity
		AND EXISTS (SELECT 1 FROM branches b WHERE b.workspace_id = c.workspace_id)
		AND NOT EXISTS (SELECT 1 FROM near_hidden n WHERE n.campaign_id = c.id)
		ORDER BY c.opens_at > now(), c.closes_at LIMIT $1`,
	// Candidates for "Most popular" and "For you": open or opening soon, seats left.
	"live": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.granted_count < c.capacity
		ORDER BY c.closes_at LIMIT $1`,
}

func scanCard(now time.Time, badges *badgeSet) func(pgx.CollectableRow) (homeCard, error) {
	return func(r pgx.CollectableRow) (homeCard, error) {
		var c homeCard
		var granted int
		var status string
		err := r.Scan(&c.ID, &c.Title, &c.ImageURL, &c.ShopName, &c.Capacity, &granted, &c.OpensAt, &c.ClosesAt, &status,
			&c.Category, &c.shopID, &c.ByBranch, &c.series, &c.i18n, &c.shopI18n, &c.UseMinutes)
		c.Remaining = max(c.Capacity-granted, 0)
		c.Phase = phaseOf(now, c.OpensAt, c.ClosesAt, status, c.Remaining == 0)
		c.Badges = slim(badges.coupon(c.shopID, c.ID))
		return c, err
	}
}

// popularCards: open campaigns by what people did with them (trending), then
// by seats already taken.
func popularCards(live []homeCard, pop map[string]float64, limit int) []homeCard {
	var out []homeCard
	for _, c := range live {
		if c.Phase == "open" {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if pop[a.ID] != pop[b.ID] {
			return pop[a.ID] > pop[b.ID]
		}
		return a.Capacity-a.Remaining > b.Capacity-b.Remaining
	})
	return out[:min(len(out), limit)]
}

// seriesCards: a card per campaign that has coupons to show. names: these,
// in this order; none = all, "near me" first, then by level (pinned,
// recommended) and within a level the ones with most coupons first.
func (f *homeFeed) seriesCards(names []string, limit int) []homeSeries {
	if len(names) == 0 {
		for name := range f.series {
			names = append(names, name)
		}
		sort.Slice(names, func(i, j int) bool {
			if a, b := f.seriesInfo[names[i]].boost, f.seriesInfo[names[j]].boost; a != b {
				return a > b
			}
			a, b := len(f.series[names[i]]), len(f.series[names[j]])
			return a > b || a == b && names[i] < names[j]
		})
		names = append([]string{nearKey}, names...)
	}
	out := []homeSeries{}
	for _, name := range names {
		if name == nearKey {
			if f.Near != nil && len(out) < limit {
				img := f.Near.ImageURL
				if img == "" {
					img = f.places[0].cards[0].ImageURL
				}
				out = append(out, homeSeries{Name: f.Near.Name, Title: f.Near.Name, ImageURL: img, Coupons: f.Near.coupons, Near: true, i18n: f.Near.i18n})
			}
			continue
		}
		cards := f.series[name]
		if len(cards) == 0 || len(out) == limit {
			continue
		}
		img := f.seriesInfo[name].image
		for i := 0; img == "" && i < len(cards); i++ {
			img = cards[i].ImageURL
		}
		out = append(out, homeSeries{Name: name, Title: name, ImageURL: img, Coupons: len(cards), i18n: f.seriesInfo[name].i18n})
	}
	return out
}

func (s *Server) homeCards(ctx context.Context, now time.Time, query string, args ...any) ([]homeCard, error) {
	rows, err := s.DB.Query(ctx, shelfQueries[query], args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanCard(now, s.badges()))
}

// loadSeries fills the campaigns' coupons, pictures and texts.
func (s *Server) loadSeries(ctx context.Context, f *homeFeed) error {
	all, err := s.homeCards(ctx, f.Now, "all_series", 5000)
	if err != nil {
		return err
	}
	f.series = map[string][]homeCard{}
	for _, c := range all {
		f.series[c.series] = append(f.series[c.series], c)
	}
	rows, err := s.DB.Query(ctx, `SELECT name, image_url, description, i18n, was,
		CASE WHEN boost_until > now() THEN boost ELSE 0 END FROM series_info`)
	if err != nil {
		return err
	}
	f.seriesInfo, f.seriesNow = map[string]seriesInfo{}, map[string]string{}
	var name string
	var was []string
	var image, description string
	var tr []byte
	var boost int
	_, err = pgx.ForEachRow(rows, []any{&name, &image, &description, &tr, &was, &boost}, func() error {
		in := seriesInfo{image: image, description: description, boost: boost}
		if err := json.Unmarshal(tr, &in.i18n); err != nil { // a new map per row
			return err
		}
		f.seriesInfo[name] = in
		for _, old := range was {
			f.seriesNow[old] = name
		}
		return nil
	})
	return err
}

const maxBanners = 10

// loadBanners: a banner that leads to coupons is hidden once none of them is live.
func (s *Server) loadBanners(ctx context.Context, f *homeFeed) error {
	rows, err := s.DB.Query(ctx, `
		SELECT b.id::text, b.title, b.image_url, b.target, b.campaign_id::text, b.series, b.i18n
		FROM home_banners b LEFT JOIN campaigns c ON c.id = b.campaign_id
		WHERE b.active
		  AND (b.starts_at IS NULL OR b.starts_at <= now()) AND (b.ends_at IS NULL OR b.ends_at > now())
		  AND (b.target <> 'coupon' OR (c.status = 'open' AND c.closes_at > now()
		       AND NOT EXISTS (SELECT 1 FROM workspaces w WHERE w.id = c.workspace_id AND w.private)))
		ORDER BY b.sort, b.created_at LIMIT 200`)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (homeBanner, error) {
		var b homeBanner
		return b, r.Scan(&b.ID, &b.Title, &b.ImageURL, &b.Target, &b.CampaignID, &b.Series, &b.i18n)
	})
	if err != nil {
		return err
	}
	f.bannerItems = map[string][]homeCard{}
	for _, b := range all {
		if len(f.Banners) == maxBanners {
			break
		}
		switch b.Target {
		case "series":
			if b.Series == nearKey {
				if f.Near == nil {
					continue
				}
			} else if len(f.series[b.Series]) == 0 {
				continue
			}
		case "coupons":
			items, err := s.homeCards(ctx, f.Now, "banner", 50, b.ID)
			if err != nil {
				return err
			}
			if len(items) == 0 {
				continue
			}
			f.bannerItems[b.ID] = items
		}
		f.Banners = append(f.Banners, b)
	}
	return nil
}

func (s *Server) loadHomeFeed(ctx context.Context) (*homeFeed, error) {
	s.home.mu.Lock()
	defer s.home.mu.Unlock()
	if s.home.feed != nil && time.Since(s.home.at) < homeTTL {
		return s.home.feed, nil
	}
	now := time.Now()
	feed := &homeFeed{Banners: []homeBanner{}, Shelves: []homeShelf{}, Now: now}

	if err := s.loadSeries(ctx, feed); err != nil {
		return nil, fmt.Errorf("campaigns: %w", err)
	}
	if err := s.loadNear(ctx, feed); err != nil {
		return nil, fmt.Errorf("near: %w", err)
	}
	if err := s.loadBanners(ctx, feed); err != nil {
		return nil, fmt.Errorf("banners: %w", err)
	}

	type shelfDef struct {
		homeShelf
		max int
	}
	rows, err := s.DB.Query(ctx, `
		SELECT id::text, title, kind, max_items, series, category, i18n, buttons FROM home_shelves
		WHERE active AND (starts_at IS NULL OR starts_at <= now()) AND (ends_at IS NULL OR ends_at > now())
		ORDER BY sort, created_at LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (shelfDef, error) {
		var d shelfDef
		return d, r.Scan(&d.ID, &d.Title, &d.Kind, &d.max, &d.names, &d.category, &d.i18n, &d.buttons)
	})
	if err != nil {
		return nil, err
	}
	if len(defs) == 0 {
		for _, d := range defaultShelves {
			defs = append(defs, shelfDef{homeShelf: d, max: 12})
		}
	}

	live, err := s.homeCards(ctx, now, "live", 500)
	if err != nil {
		return nil, err
	}
	pop, err := recs.Popularity(ctx, s.Redis, now)
	if err != nil {
		s.Log.Warn("popularity", "err", err) // only "For you" uses it, as a tie-breaker
	}
	trend := s.trending(ctx, now)
	s.rankPlaces(ctx, feed, trend)
	feed.shelfItems, feed.shelfSeries, feed.shelfShops = map[string][]homeCard{}, map[string][]homeSeries{}, map[string][]shopFace{}
	// show: the first items of a shelf, the rest behind "ดูทั้งหมด".
	show := func(d *shelfDef, all []homeCard) {
		all = all[:min(len(all), listMax)]
		feed.shelfItems[d.ID] = all
		d.Items, d.More = all[:min(len(all), d.max)], len(all) > d.max
		feed.Shelves = append(feed.Shelves, d.homeShelf)
	}
	feed.cards = make(map[string]homeCard, len(live))
	for _, c := range live {
		feed.cards[c.ID] = c
		feed.cands = append(feed.cands, recs.Candidate{ID: c.ID, Category: c.Category, ShopID: c.shopID, Pop: pop[c.ID]})
	}

	for _, d := range defs {
		switch d.Kind {
		case "popular":
			if items := popularCards(live, trend, listMax); len(items) > 0 {
				show(&d, items)
			}
			continue
		case "for_you", "wallet": // filled per person in homeFeed
			d.homeShelf.max = d.max
			feed.Shelves = append(feed.Shelves, d.homeShelf)
			continue
		case "series_cards":
			if all := feed.seriesCards(d.names, listMax); len(all) > 0 {
				feed.shelfSeries[d.ID] = all
				d.Series, d.More = all[:min(len(all), d.max)], len(all) > d.max
				feed.Shelves = append(feed.Shelves, d.homeShelf)
			}
			continue
		case "series":
			if len(d.names) == 0 {
				continue
			}
			if items := feed.series[d.names[0]]; len(items) > 0 {
				show(&d, items)
			}
			continue
		case "shops":
			all, err := s.homeShops(ctx)
			if err != nil {
				return nil, fmt.Errorf("shops: %w", err)
			}
			if len(all) > 0 {
				feed.shelfShops[d.ID] = all
				d.Shops, d.More = all[:min(len(all), d.max)], len(all) > d.max
				feed.Shelves = append(feed.Shelves, d.homeShelf)
			}
			continue
		case "category_cards":
			if d.Categories, err = s.liveCategories(ctx); err != nil {
				return nil, fmt.Errorf("categories: %w", err)
			}
			if d.Buttons, err = s.liveButtons(ctx, feed, d.buttons, d.Categories); err != nil {
				return nil, fmt.Errorf("buttons: %w", err)
			}
			if len(d.Buttons) > 0 {
				feed.Shelves = append(feed.Shelves, d.homeShelf)
			}
			continue
		}
		if _, ok := shelfQueries[d.Kind]; !ok {
			continue
		}
		args := []any{max(d.max, listMax)}
		switch d.Kind {
		case "manual":
			args = append(args, d.ID)
		case "category":
			args = append(args, d.category)
		}
		items, err := s.homeCards(ctx, now, d.Kind, args...)
		if err != nil {
			return nil, fmt.Errorf("shelf %s: %w", d.ID, err)
		}
		if len(items) > 0 { // an empty shelf is not shown
			show(&d, items)
		}
	}
	s.home.feed, s.home.at = feed, now
	return feed, nil
}

// liveCategories: the categories that have something to claim, in the order
// of the app's category list. Tapping one opens the search by category, so
// they are counted over the same coupons.
func (s *Server) liveCategories(ctx context.Context) ([]homeCategory, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT c.category, count(*) FROM campaigns c
		WHERE`+cardLive+` AND c.show_on_home AND c.granted_count < c.capacity AND c.category = ANY($1)
		GROUP BY 1 ORDER BY array_position($1, c.category)`, homeCategories)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (homeCategory, error) {
		var c homeCategory
		return c, r.Scan(&c.ID, &c.Coupons)
	})
}

var homeCategories = []string{"food", "drink", "dessert", "beauty", "fashion", "travel", "lifestyle", "other"}

// forPerson copies cards (the cached feed is shared between requests), in the
// person's language, and marks the ones they have.
func forPerson(cards []homeCard, claimed map[string]bool, lang string) []homeCard {
	out := make([]homeCard, len(cards))
	for i, c := range cards {
		out[i] = c.in(lang)
		out[i].Claimed = claimed[c.ID]
	}
	return out
}

// in: the shelf in a language, apart from its items. A copy, like its cards.
func (sh homeShelf) in(lang string) homeShelf {
	sh.Title = sh.i18n.title(lang, sh.Title)
	sh.Buttons = buttonsIn(sh.Buttons, lang)
	if sh.Series != nil {
		list := make([]homeSeries, len(sh.Series))
		for i, g := range sh.Series {
			g.Title, g.ImageURL = g.i18n.title(lang, g.Title), g.i18n.image(lang, g.ImageURL)
			list[i] = g
		}
		sh.Series = list
	}
	if sh.Shops != nil {
		sh.Shops = shopsIn(sh.Shops, lang)
	}
	return sh
}

func bannersIn(list []homeBanner, lang string) []homeBanner {
	out := make([]homeBanner, len(list))
	for i, b := range list {
		b.Title, b.ImageURL = b.i18n.title(lang, b.Title), b.i18n.image(lang, b.ImageURL)
		out[i] = b
	}
	return out
}

// GET /v1/home/list?banner=<id>, ?series=<campaign name> or ?place=<id> — the
// coupons behind a banner or a campaign card, or of a place. Read from the cached feed, so a crowd
// coming from one banner does not reach Postgres.
func (s *Server) homeList(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	feed, err := s.loadHomeFeed(ctx)
	if err != nil {
		s.internal(w, "home list", err)
		return
	}
	out := struct {
		Title       string       `json:"title"`
		Description string       `json:"description"`
		ImageURL    string       `json:"imageUrl"`
		Items       []homeCard   `json:"items"`
		Ranked      bool         `json:"ranked,omitempty"` // "Most popular": numbered
		Series      []homeSeries `json:"series,omitempty"` // a shelf of campaign cards: its campaigns instead of items
		Shops       []shopFace   `json:"shops,omitempty"`  // a shelf of shops: they, instead of items
		Now         time.Time    `json:"now"`
	}{Now: time.Now()}
	lang := langOf(r)
	var items []homeCard
	if id := r.URL.Query().Get("banner"); id != "" {
		items = feed.bannerItems[id]
		for _, b := range bannersIn(feed.Banners, lang) {
			if b.ID == id {
				out.Title, out.ImageURL = b.Title, b.ImageURL
			}
		}
	} else if id := r.URL.Query().Get("shelf"); id != "" {
		for _, sh := range feed.Shelves {
			if sh.ID != id {
				continue
			}
			out.Title, out.Ranked = sh.in(lang).Title, sh.Kind == "popular"
			if sh.Kind == "for_you" {
				claimed, err := s.userClaims(ctx, sess.UserID)
				if err != nil {
					s.internal(w, "home claims", err)
					return
				}
				items = s.forYou(ctx, feed, sess.UserID, claimed, "")
			} else if list := feed.shelfSeries[id]; list != nil {
				out.Series = homeShelf{Series: list}.in(lang).Series
			} else if list := feed.shelfShops[id]; list != nil {
				out.Shops = shopsIn(list, lang)
			} else {
				items = feed.shelfItems[id]
			}
		}
	} else if id := r.URL.Query().Get("place"); id != "" {
		for _, p := range feed.places {
			if p.ID == id {
				out.Title, items = p.i18n.title(lang, p.Name), p.cards
				if r.URL.Query().Get("order") == "hot" {
					items = p.hot
				}
			}
		}
	} else {
		out.Title = r.URL.Query().Get("series")
		if now := feed.seriesNow[out.Title]; now != "" && len(feed.series[out.Title]) == 0 {
			out.Title = now // a link made before the campaign was renamed
		}
		items = feed.series[out.Title]
		in := feed.seriesInfo[out.Title]
		out.Title, out.ImageURL, out.Description = in.i18n.title(lang, out.Title), in.i18n.image(lang, in.image), in.i18n.description(lang, in.description)
	}
	if len(out.Series) > 0 || len(out.Shops) > 0 {
		out.Items = []homeCard{}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if len(items) == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่มีคูปองเปิดอยู่แล้ว")
		return
	}
	claimed, err := s.userClaims(ctx, sess.UserID)
	if err != nil {
		s.internal(w, "home claims", err)
		return
	}
	out.Items = forPerson(items, claimed, lang)
	writeJSON(w, http.StatusOK, out)
}

// GET /v1/home
func (s *Server) homeFeed(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	shared, err := s.loadHomeFeed(ctx)
	if err != nil {
		s.internal(w, "home feed", err)
		return
	}
	claimed, err := s.userClaims(ctx, sess.UserID)
	if err != nil {
		s.internal(w, "home claims", err)
		return
	}
	// Copy the shelves: the cached feed is shared between requests.
	lang := langOf(r)
	out := homeFeed{Near: shared.Near.in(lang), Banners: bannersIn(shared.Banners, lang), Shelves: make([]homeShelf, 0, len(shared.Shelves)), Now: time.Now()}
	for _, sh := range shared.Shelves {
		sh = sh.in(lang)
		if sh.Kind == "for_you" {
			items := s.forYou(ctx, shared, sess.UserID, claimed, lang)
			if len(items) == 0 {
				continue // nothing looked at yet: no shelf
			}
			sh.Items, sh.More = items[:min(len(items), sh.max)], len(items) > sh.max
			out.Shelves = append(out.Shelves, sh)
			continue
		}
		if sh.Kind == "wallet" {
			if len(claimed) == 0 {
				continue // nothing won yet: no shelf
			}
			list, err := s.walletCoupons(ctx, sess.UserID, sh.max+1, lang)
			if err != nil {
				s.Log.Warn("wallet shelf", "err", err) // the rest of the page still works
				continue
			}
			if len(list) == 0 {
				continue
			}
			sh.Wallet, sh.More = list[:min(len(list), sh.max)], len(list) > sh.max
			out.Shelves = append(out.Shelves, sh)
			continue
		}
		sh.Items = forPerson(sh.Items, claimed, lang)
		out.Shelves = append(out.Shelves, sh)
	}
	writeJSON(w, http.StatusOK, out)
}

// userClaims returns the campaigns this person has won. Kept in Redis for
// userClaimsTTL (the worker deletes it when they win), so opening the
// Homepage does not query Postgres each time. Short on purpose: a win that
// lands between our read and our write is missed for at most this long.
const userClaimsTTL = time.Minute

func (s *Server) userClaims(ctx context.Context, userID string) (map[string]bool, error) {
	key := queue.UserClaimsKey(userID)
	ids, err := s.Redis.SMembers(ctx, key).Result()
	if err == nil && len(ids) > 0 {
		claimed := make(map[string]bool, len(ids))
		for _, id := range ids {
			if id != "-" {
				claimed[id] = true
			}
		}
		return claimed, nil
	}
	err = platform.WithUser(ctx, s.DB, userID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT campaign_id::text FROM claims WHERE user_id = $1 AND status = 'granted'`, userID)
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		return nil, err
	}
	claimed := make(map[string]bool, len(ids))
	members := []any{"-"} // a set cannot be empty: "-" marks "won nothing yet"
	for _, id := range ids {
		claimed[id] = true
		members = append(members, id)
	}
	pipe := s.Redis.TxPipeline()
	pipe.Del(ctx, key)
	pipe.SAdd(ctx, key, members...)
	pipe.Expire(ctx, key, userClaimsTTL)
	_, _ = pipe.Exec(ctx) // only a cache
	return claimed, nil
}

type homeRef struct {
	Kind string `json:"kind"` // banner | shelf
	ID   string `json:"id"`
}

func (h homeRef) valid() bool {
	return (h.Kind == "banner" || h.Kind == "shelf") && uuidRe.MatchString(h.ID)
}

// POST /v1/home/events {views: [{kind, id}], click: {kind, id}}
// Views and taps count each person once a day per item (reach, for the shop's
// report), so the share who tapped of those who saw stays a share.
func (s *Server) homeEvents(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		Views []homeRef `json:"views"`
		Click *homeRef  `json:"click"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Views) > 50 || (in.Click != nil && !in.Click.valid()) {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	ctx := r.Context()
	if !s.allow(ctx, "rl:home:"+sess.UserID, 200, 10*time.Minute) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) // drop quietly: only statistics
		return
	}
	day := time.Now().In(thaiTime).Format("2006-01-02")

	var seen []homeRef
	if len(in.Views) > 0 {
		pipe := s.Redis.Pipeline()
		cmds := make([]*redis.BoolCmd, 0, len(in.Views))
		refs := make([]homeRef, 0, len(in.Views))
		for _, v := range in.Views {
			if !v.valid() {
				continue
			}
			key := fmt.Sprintf("hv:%s:%s:%s:%s", day, v.Kind, v.ID, sess.UserID)
			cmds = append(cmds, pipe.SetNX(ctx, key, "1", 26*time.Hour))
			refs = append(refs, v)
		}
		if _, err := pipe.Exec(ctx); err == nil {
			for i, c := range cmds {
				if c.Val() {
					seen = append(seen, refs[i])
				}
			}
		}
	}

	clicked := false
	if in.Click != nil {
		key := fmt.Sprintf("hc:%s:%s:%s:%s", day, in.Click.Kind, in.Click.ID, sess.UserID)
		clicked, _ = s.Redis.SetNX(ctx, key, "1", 26*time.Hour).Result()
	}

	batch := &pgx.Batch{}
	for _, v := range seen {
		batch.Queue(`INSERT INTO home_stats (day, kind, item_id, views) VALUES ($1, $2, $3, 1)
			ON CONFLICT (day, kind, item_id) DO UPDATE SET views = home_stats.views + 1`, day, v.Kind, v.ID)
	}
	if clicked {
		batch.Queue(`INSERT INTO home_stats (day, kind, item_id, clicks) VALUES ($1, $2, $3, 1)
			ON CONFLICT (day, kind, item_id) DO UPDATE SET clicks = home_stats.clicks + 1`, day, in.Click.Kind, in.Click.ID)
	}
	if batch.Len() > 0 {
		if err := s.DB.SendBatch(ctx, batch).Close(); err != nil {
			s.Log.Warn("home stats", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// forYou: the person's "For you" coupons, up to listMax, best first.
func (s *Server) forYou(ctx context.Context, f *homeFeed, userID string, claimed map[string]bool, lang string) []homeCard {
	ids, err := recs.ForYou(ctx, s.Redis, userID, f.cands, claimed, listMax)
	if err != nil {
		s.Log.Warn("for you", "err", err)
	}
	out := make([]homeCard, 0, len(ids))
	for _, id := range ids {
		out = append(out, f.cards[id].in(lang))
	}
	return out
}
