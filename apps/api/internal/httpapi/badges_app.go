package httpapi

// Badges as customers see them: on coupon cards, a coupon's page and a shop's.
// Counted at most every badgeTTL and never while somebody waits: until the
// first count is done, and when one fails, the app shows what there is.

import (
	"context"
	"slices"
	"sync"
	"time"
)

const badgeTTL = 5 * time.Minute

// badgeTag is one badge, in the order of the list: the first goes where there
// is room for one. The words are the app's (apps/liff/src/badges.js).
type badgeTag struct {
	Kind  string   `json:"kind"`
	N     int      `json:"n,omitempty"`     // people: 100, 500, 1000 ... 10000; love: per cent that came back
	Names []string `json:"names,omitempty"` // top: the category's key; area: the areas
	Month string   `json:"month,omitempty"` // top, area: 2026-11
}

type badgeSet struct {
	shops map[string][]badgeTag
	hot   map[string]bool // by coupon
}

// shop: all badges of a shop, for its own page.
func (b *badgeSet) shop(id string) []badgeTag {
	if b == nil {
		return nil
	}
	return b.shops[id]
}

// coupon: the shop's badges as they stand on one coupon. "hot" is the
// coupon's, not the shop's.
func (b *badgeSet) coupon(shop, id string) []badgeTag {
	if b == nil || len(b.shops[shop]) == 0 {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(b.shops[shop]), func(t badgeTag) bool { return t.Kind == badgeHot && !b.hot[id] })
}

// slim: for a card, which says no more than the kind and the number of people.
func slim(tags []badgeTag) []badgeTag {
	out := make([]badgeTag, len(tags))
	for i, t := range tags {
		if out[i].Kind = t.Kind; t.Kind == badgePeople {
			out[i].N = t.N
		}
	}
	return out
}

type badgeCache struct {
	mu   sync.Mutex
	set  *badgeSet
	at   time.Time
	busy bool
}

// badges: as last counted; an old count is made again behind the request.
func (s *Server) badges() *badgeSet {
	c := &s.badgesNow
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.busy && time.Since(c.at) >= badgeTTL {
		c.busy = true
		go s.countBadges()
	}
	return c.set
}

func (s *Server) countBadges() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	set, err := loadBadgeSet(ctx, s.DB, time.Now())
	c := &s.badgesNow
	c.mu.Lock()
	defer c.mu.Unlock()
	c.busy, c.at = false, time.Now() // after a failure too: not again at once
	if err != nil {
		s.Log.Warn("badges", "err", err)
		return
	}
	c.set = set
}

// loadBadgeSet: real shops, and the sample shops among themselves.
func loadBadgeSet(ctx context.Context, db querier, now time.Time) (*badgeSet, error) {
	set := &badgeSet{shops: map[string][]badgeTag{}, hot: map[string]bool{}}
	for _, sample := range []bool{false, true} {
		v, err := loadBadges(ctx, db, now, sample)
		if err != nil {
			return nil, err
		}
		for _, sh := range v.Shops {
			if len(sh.tags) == 0 {
				continue
			}
			for i := range sh.tags {
				if len(sh.tags[i].Names) > 0 {
					sh.tags[i].Month = v.Month
				}
			}
			set.shops[sh.ID] = sh.tags
		}
		for id := range v.hot {
			set.hot[id] = true
		}
	}
	return set, nil
}
