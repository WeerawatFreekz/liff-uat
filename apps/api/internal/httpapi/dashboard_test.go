package httpapi

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestCouponNeeds(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, thaiTime)
	week := now.AddDate(0, 0, 7)
	old := now.AddDate(0, 0, -5)
	for name, c := range map[string]struct {
		in   dashCoupon
		want string
	}{
		"runs out in 1.5 hours":          {dashCoupon{Left: 90, Hour: 60, Capacity: 600, ClosesAt: week, opensAt: old, AllUsed: 300}, "ending"},
		"closes before it runs out":      {dashCoupon{Left: 90, Hour: 60, Capacity: 600, ClosesAt: now.Add(time.Hour), opensAt: old, AllUsed: 300}, "ok"},
		"nobody took one this hour":      {dashCoupon{Left: 1, Capacity: 2, ClosesAt: week, opensAt: old}, "ok"},
		"none left":                      {dashCoupon{Capacity: 100, Hour: 5, ClosesAt: week, opensAt: old}, "full"},
		"looked at, not taken":           {dashCoupon{Left: 500, Capacity: 510, Views: 100, Claims: 9, ClosesAt: week, opensAt: old}, "few_claims"},
		"too few views to say":           {dashCoupon{Left: 500, Capacity: 500, Views: 49, ClosesAt: week, opensAt: old}, "ok"},
		"taken, not used":                {dashCoupon{Left: 400, Capacity: 500, AllUsed: 24, ClosesAt: week, opensAt: old}, "few_used"},
		"a quarter used is fine":         {dashCoupon{Left: 400, Capacity: 500, AllUsed: 25, ClosesAt: week, opensAt: old}, "ok"},
		"taken yesterday, time to visit": {dashCoupon{Left: 400, Capacity: 500, ClosesAt: week, opensAt: now.Add(-24 * time.Hour)}, "ok"},
	} {
		if got := couponNeeds(c.in, now); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

func TestThaiDay(t *testing.T) {
	// 18:30 UTC is already the next day in Thailand.
	got := thaiDay(time.Date(2026, 12, 6, 18, 30, 0, 0, time.UTC))
	if want := time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClaimSource(t *testing.T) {
	for in, want := range map[string]string{"banner": "banner", "link": "link", "near": "near", "": "", "x'; --": ""} {
		r := httptest.NewRequest("GET", "/", nil)
		q := r.URL.Query()
		q.Set("from", in)
		r.URL.RawQuery = q.Encode()
		if got := claimSource(r); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
}

func TestAppStatsAddsUp(t *testing.T) {
	var a appStats
	k := statKey{0, "view", "c", "banner"}
	a.add(k, 1)
	a.add(k, 2)
	if m := a.take(); m[k] != 3 {
		t.Fatalf("got %v", m)
	}
	if m := a.take(); len(m) != 0 {
		t.Fatalf("taken twice: %v", m)
	}
}

func TestCompareFrom(t *testing.T) {
	past := time.Date(2026, 11, 30, 0, 0, 0, 0, thaiTime)
	for name, c := range map[string]struct {
		first time.Time
		want  string
	}{
		"counted long before":        {past.AddDate(0, -1, 0), ""},
		"from the start of that day": {past, ""},
		"began that afternoon":       {past.Add(14 * time.Hour), "2026-12-08"},
		"began at a midnight":        {past.AddDate(0, 0, 2), "2026-12-09"},
		"began today":                {past.AddDate(0, 0, 7).Add(9 * time.Hour), "2026-12-15"},
	} {
		if got := compareFrom(c.first.UTC(), past); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
