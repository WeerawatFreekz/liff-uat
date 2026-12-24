package httpapi

import (
	"context"
	"sync"
	"time"
)

// campaignRow is the public part of a campaign, as the campaign page needs it.
type campaignRow struct {
	ID, Title, Description, ImageURL string
	Conditions                       string
	Capacity, Granted                int
	OpensAt, ClosesAt                time.Time
	Status                           string
	ClaimMode                        string // queue | instant
	Provinces                        []string
	ByBranch                         bool
	Branches                         []campaignBranch
	I18n                             translations
	ShopName                         string
	ShopI18n                         translations
	ShopFull                         bool // the shop takes no new claims now (trial.go)
	ShopPrivate                      bool // reached by the shop's own links only (shoppage.go)
	UseMinutes                       int
	useTimer
}

// rowCache keeps campaign rows in memory for a short time, so thousands of
// people waiting on one campaign page cost one database query per second per
// API instance instead of one per page view. Concurrent misses for the same
// campaign share a single query.
type rowCache struct {
	mu    sync.Mutex
	items map[string]*cacheEntry
}

type cacheEntry struct {
	row   campaignRow
	err   error
	at    time.Time
	ready chan struct{}
}

const (
	campaignTTL  = time.Second
	cacheMaxKeys = 10000 // bad IDs are cached too; this stops them filling memory
)

func (c *rowCache) get(ctx context.Context, id string, load func(context.Context, string) (campaignRow, error)) (campaignRow, error) {
	c.mu.Lock()
	if c.items == nil || len(c.items) > cacheMaxKeys {
		c.items = map[string]*cacheEntry{}
	}
	e, ok := c.items[id]
	if ok {
		select {
		case <-e.ready:
			if time.Since(e.at) < campaignTTL {
				c.mu.Unlock()
				return e.row, e.err
			}
		default: // someone is loading it right now: wait for that query
			c.mu.Unlock()
			select {
			case <-e.ready:
				return e.row, e.err
			case <-ctx.Done():
				return campaignRow{}, ctx.Err()
			}
		}
	}
	e = &cacheEntry{ready: make(chan struct{})}
	c.items[id] = e
	c.mu.Unlock()

	// Detached from the caller so one cancelled request does not fail the others waiting.
	lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	e.row, e.err = load(lctx, id)
	e.at = time.Now()
	close(e.ready)
	return e.row, e.err
}

func (c *rowCache) forget(id string) {
	c.mu.Lock()
	delete(c.items, id)
	c.mu.Unlock()
}
