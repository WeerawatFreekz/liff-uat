package httpapi

// App opens and coupon pages opened, per hour, for the executive dashboard
// (app_stats, migration 0015). Counts only: nothing here knows who.
//
// A big drop means thousands of page views on one campaign in seconds, all
// for the same row. They are added up in memory and written every
// statsFlush, so the row is updated once per API instance instead of once
// per view. A crash loses at most that long.

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"time"
)

const (
	statsFlush = 2 * time.Second
	noCampaign = "00000000-0000-0000-0000-000000000000"
)

type statKey struct {
	hour                   int64 // unix time of the hour; Thai hours start on UTC hours
	kind, campaign, source string
}

type appStats struct {
	mu    sync.Mutex
	m     map[statKey]int
	links map[linkKey]int // shoplinks.go
}

func (a *appStats) add(k statKey, n int) {
	a.mu.Lock()
	if a.m == nil {
		a.m = map[statKey]int{}
	}
	a.m[k] += n
	a.mu.Unlock()
}

func (a *appStats) take() map[statKey]int {
	a.mu.Lock()
	defer a.mu.Unlock()
	m := a.m
	a.m = nil
	return m
}

func (s *Server) count(kind, campaign, source string) {
	s.stats.add(statKey{time.Now().Truncate(time.Hour).Unix(), kind, campaign, source}, 1)
}

// claimSource: where the person opened the campaign from (?from=), as the
// LIFF app says. Anything else is "not known".
func claimSource(r *http.Request) string {
	switch from := r.URL.Query().Get("from"); from {
	case "banner", "shelf", "search", "link", "near", "shop":
		return from
	}
	return ""
}

// RunStats writes the counts until ctx ends. FlushStats writes the rest.
func (s *Server) RunStats(ctx context.Context) {
	t := time.NewTicker(statsFlush)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.FlushStats()
		}
	}
}

func (s *Server) FlushStats() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.flushLinks(ctx)
	m := s.stats.take()
	if len(m) == 0 {
		return
	}
	keys := make([]statKey, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Always the same order, so two API instances never wait on each other.
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.hour != b.hour {
			return a.hour < b.hour
		}
		return a.kind+a.campaign+a.source < b.kind+b.campaign+b.source
	})
	var hours []time.Time
	var kinds, campaigns, sources []string
	var ns []int32
	for _, k := range keys {
		hours = append(hours, time.Unix(k.hour, 0))
		kinds, campaigns, sources = append(kinds, k.kind), append(campaigns, k.campaign), append(sources, k.source)
		ns = append(ns, int32(m[k])) //nolint:gosec // a few seconds of page views
	}
	if _, err := s.DB.Exec(ctx, `
		INSERT INTO app_stats (hour, kind, campaign_id, source, n)
		SELECT * FROM unnest($1::timestamptz[], $2::text[], $3::uuid[], $4::text[], $5::int[])
		ON CONFLICT (hour, kind, campaign_id, source) DO UPDATE SET n = app_stats.n + EXCLUDED.n`,
		hours, kinds, campaigns, sources, ns); err != nil {
		s.Log.Warn("app stats", "err", err)
		for k, n := range m { // try again with the next flush
			s.stats.add(k, n)
		}
	}
}

// POST /v1/app/open — the LIFF app was opened. Once a minute per person at
// most, so a page that reloads itself does not look like a crowd.
func (s *Server) appOpen(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	if ok, err := s.Redis.SetNX(r.Context(), "ao:"+sess.UserID, "1", time.Minute).Result(); err == nil && ok {
		s.count("open", noCampaign, "")
	}
	// Whether the menu has "near me": the app may start on a coupon, without
	// reading the Homepage.
	feed, err := s.loadHomeFeed(r.Context())
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "near": err == nil && feed.Near != nil})
}
