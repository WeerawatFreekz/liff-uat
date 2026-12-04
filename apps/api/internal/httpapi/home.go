package httpapi

// Homepage feed: banners and shelves of campaigns (migration 0006).
//
// The feed is the same for everyone (no tiers or personalisation yet), so it
// is built once and cached for homeTTL; only "which of these did I already
// claim" is per person.

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
)

const homeTTL = 15 * time.Second

// Thailand has no daylight saving: a fixed zone needs no tzdata in the image.
var thaiTime = time.FixedZone("ICT", 7*3600)

type homeCard struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	ImageURL  string    `json:"imageUrl"`
	ShopName  string    `json:"shopName"`
	Capacity  int       `json:"capacity"`
	Remaining int       `json:"remaining"`
	OpensAt   time.Time `json:"opensAt"`
	ClosesAt  time.Time `json:"closesAt"`
	Phase     string    `json:"phase"` // upcoming | open | full | closed
	Claimed   bool      `json:"claimed"`
}

type homeBanner struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	ImageURL   string  `json:"imageUrl"`
	CampaignID *string `json:"campaignId"` // nil = picture only
}

type homeShelf struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Kind  string     `json:"kind"`
	Items []homeCard `json:"items"`
}

type homeFeed struct {
	Banners []homeBanner `json:"banners"`
	Shelves []homeShelf  `json:"shelves"`
	Now     time.Time    `json:"now"`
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
	{ID: "00000000-0000-0000-0000-000000000001", Title: "เปิดรับอยู่ตอนนี้", Kind: "open_now"},
	{ID: "00000000-0000-0000-0000-000000000002", Title: "เร็วๆ นี้", Kind: "upcoming"},
}

const cardSelect = `
	SELECT c.id::text, c.title, c.image_url, w.name, c.capacity, c.granted_count, c.opens_at, c.closes_at, c.status
	FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id`

// Live campaigns only: published, not closed. Drafts are hidden by RLS too.
const cardLive = ` c.status = 'open' AND c.closes_at > now()`

var shelfQueries = map[string]string{
	"open_now": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.opens_at <= now()
		AND c.granted_count < c.capacity ORDER BY c.closes_at LIMIT $1`,
	"upcoming": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.opens_at > now()
		ORDER BY c.opens_at LIMIT $1`,
	"ending_soon": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home AND c.opens_at <= now()
		AND c.granted_count < c.capacity AND c.closes_at < now() + interval '3 days' ORDER BY c.closes_at LIMIT $1`,
	"newest": cardSelect + ` WHERE` + cardLive + ` AND c.show_on_home ORDER BY c.created_at DESC LIMIT $1`,
	// Picked by the admin: shown even if the campaign is off the automatic shelves.
	"manual": cardSelect + ` JOIN home_shelf_items i ON i.campaign_id = c.id AND i.shelf_id = $2
		WHERE` + cardLive + ` ORDER BY i.sort, c.opens_at LIMIT $1`,
}

func (s *Server) loadHomeFeed(ctx context.Context) (*homeFeed, error) {
	s.home.mu.Lock()
	defer s.home.mu.Unlock()
	if s.home.feed != nil && time.Since(s.home.at) < homeTTL {
		return s.home.feed, nil
	}
	now := time.Now()
	feed := &homeFeed{Banners: []homeBanner{}, Shelves: []homeShelf{}, Now: now}

	rows, err := s.DB.Query(ctx, `
		SELECT b.id::text, b.title, b.image_url, b.campaign_id::text
		FROM home_banners b LEFT JOIN campaigns c ON c.id = b.campaign_id
		WHERE b.active
		  AND (b.starts_at IS NULL OR b.starts_at <= now()) AND (b.ends_at IS NULL OR b.ends_at > now())
		  AND (b.campaign_id IS NULL OR (c.status = 'open' AND c.closes_at > now()))
		ORDER BY b.sort, b.created_at LIMIT 10`)
	if err != nil {
		return nil, err
	}
	if feed.Banners, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (homeBanner, error) {
		var b homeBanner
		return b, r.Scan(&b.ID, &b.Title, &b.ImageURL, &b.CampaignID)
	}); err != nil {
		return nil, err
	}

	type shelfDef struct {
		homeShelf
		max int
	}
	rows, err = s.DB.Query(ctx, `
		SELECT id::text, title, kind, max_items FROM home_shelves
		WHERE active AND (starts_at IS NULL OR starts_at <= now()) AND (ends_at IS NULL OR ends_at > now())
		ORDER BY sort, created_at LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (shelfDef, error) {
		var d shelfDef
		return d, r.Scan(&d.ID, &d.Title, &d.Kind, &d.max)
	})
	if err != nil {
		return nil, err
	}
	if len(defs) == 0 {
		for _, d := range defaultShelves {
			defs = append(defs, shelfDef{homeShelf: d, max: 12})
		}
	}
	for _, d := range defs {
		q, ok := shelfQueries[d.Kind]
		if !ok {
			continue
		}
		args := []any{d.max}
		if d.Kind == "manual" {
			args = append(args, d.ID)
		}
		rows, err := s.DB.Query(ctx, q, args...)
		if err != nil {
			return nil, fmt.Errorf("shelf %s: %w", d.ID, err)
		}
		items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (homeCard, error) {
			var c homeCard
			var granted int
			var status string
			err := r.Scan(&c.ID, &c.Title, &c.ImageURL, &c.ShopName, &c.Capacity, &granted, &c.OpensAt, &c.ClosesAt, &status)
			c.Remaining = max(c.Capacity-granted, 0)
			c.Phase = phaseOf(now, c.OpensAt, c.ClosesAt, status, c.Remaining == 0)
			return c, err
		})
		if err != nil {
			return nil, err
		}
		if len(items) > 0 { // an empty shelf is not shown
			d.Items = items
			feed.Shelves = append(feed.Shelves, d.homeShelf)
		}
	}
	s.home.feed, s.home.at = feed, now
	return feed, nil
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
	out := homeFeed{Banners: shared.Banners, Shelves: make([]homeShelf, len(shared.Shelves)), Now: time.Now()}
	for i, sh := range shared.Shelves {
		sh.Items = append([]homeCard(nil), sh.Items...)
		for j := range sh.Items {
			sh.Items[j].Claimed = claimed[sh.Items[j].ID]
		}
		out.Shelves[i] = sh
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
// Views count each person once a day per item (reach, for the shop's report).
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

	batch := &pgx.Batch{}
	for _, v := range seen {
		batch.Queue(`INSERT INTO home_stats (day, kind, item_id, views) VALUES ($1, $2, $3, 1)
			ON CONFLICT (day, kind, item_id) DO UPDATE SET views = home_stats.views + 1`, day, v.Kind, v.ID)
	}
	if in.Click != nil {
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
