package httpapi

// The public website's first page: the coupons anyone can claim now, for
// people who have not signed in. Only what a coupon's own page already shows
// to everyone (GET /v1/campaigns/{id}); nothing about who claimed.
//
// Made from the app's homepage feed and kept as ready-to-send bytes until
// that feed is made again (homeTTL), so a crowd costs neither Postgres nor
// the JSON encoding.

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	siteBest    = 12 // coupons worth a look first; the page shows those it has room for
	siteSeries  = 12
	siteMaxAge  = "public, max-age=30"
	siteBestSQL = `SELECT id::text FROM campaigns WHERE status = 'open' AND boost > 0 AND boost_until > now()
		ORDER BY boost DESC, boost_until LIMIT 50`
)

type siteCoupon struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	ImageURL  string    `json:"imageUrl"`
	ShopName  string    `json:"shopName"`
	Category  string    `json:"category"`
	Series    string    `json:"series,omitempty"`
	Remaining *int      `json:"remaining,omitempty"` // left out when seats are per branch
	ClosesAt  time.Time `json:"closesAt"`
}

type siteCampaign struct {
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl"`
	Coupons  int    `json:"coupons"`
}

type siteHome struct {
	Coupons []siteCoupon   `json:"coupons"` // open with seats left, closing soonest first
	Best    []string       `json:"best"`    // ids: chosen by the team (pinned, recommended), then most popular
	Series  []siteCampaign `json:"series"`
}

type siteHomeCache struct {
	mu   sync.Mutex
	feed *homeFeed // what body was made from
	body []byte
}

// buildSiteHome: boosted = ids the team pinned or recommended, best first;
// popular = open coupons, most popular first.
func buildSiteHome(f *homeFeed, boosted []string, popular []homeCard) siteHome {
	out := siteHome{Coupons: []siteCoupon{}, Best: []string{}, Series: []siteCampaign{}}
	in, perSeries := map[string]homeCard{}, map[string]int{}
	for _, cand := range f.cands {
		c := f.cards[cand.ID]
		if c.Phase != "open" {
			continue
		}
		in[c.ID] = c
		sc := siteCoupon{ID: c.ID, Title: c.Title, ImageURL: c.ImageURL, ShopName: c.ShopName, Category: c.Category, Series: c.series, ClosesAt: c.ClosesAt}
		if !c.ByBranch {
			left := c.Remaining
			sc.Remaining = &left
		}
		if c.series != "" {
			perSeries[c.series]++
		}
		out.Coupons = append(out.Coupons, sc)
	}

	// One coupon per shop, so a shop with many does not fill the first page.
	shops, ids := map[string]bool{}, boosted
	for _, c := range popular {
		ids = append(ids[:len(ids):len(ids)], c.ID)
	}
	for _, id := range ids {
		c, ok := in[id]
		if !ok || shops[c.shopID] || len(out.Best) == siteBest {
			continue
		}
		shops[c.shopID] = true
		out.Best = append(out.Best, id)
	}

	for _, g := range f.seriesCards(nil, listMax) {
		if g.Near || perSeries[g.Name] == 0 || len(out.Series) == siteSeries {
			continue
		}
		out.Series = append(out.Series, siteCampaign{Name: g.Name, ImageURL: g.ImageURL, Coupons: perSeries[g.Name]})
	}
	return out
}

func (s *Server) siteHomeBody(ctx context.Context) ([]byte, error) {
	feed, err := s.loadHomeFeed(ctx)
	if err != nil {
		return nil, err
	}
	s.site.mu.Lock()
	defer s.site.mu.Unlock()
	if s.site.feed == feed {
		return s.site.body, nil
	}
	rows, err := s.DB.Query(ctx, siteBestSQL)
	if err != nil {
		return nil, err
	}
	boosted, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	live := make([]homeCard, 0, len(feed.cands))
	for _, c := range feed.cands {
		live = append(live, feed.cards[c.ID])
	}
	body, err := json.Marshal(buildSiteHome(feed, boosted, popularCards(live, s.trending(ctx, feed.Now), listMax)))
	if err != nil {
		return nil, err
	}
	s.site.feed, s.site.body = feed, body
	return body, nil
}

// GET /v1/site/home — no sign-in.
func (s *Server) siteHome(w http.ResponseWriter, r *http.Request) {
	body, err := s.siteHomeBody(r.Context())
	if err != nil {
		s.internal(w, "site home", err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", siteMaxAge)
	_, _ = w.Write(body)
}
