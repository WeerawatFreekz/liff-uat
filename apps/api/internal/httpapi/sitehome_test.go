package httpapi

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
)

func TestBuildSiteHome(t *testing.T) {
	cards := []homeCard{
		{ID: "a1", shopID: "A", Title: "a1", Phase: "open", Remaining: 5, series: "pair", Claimed: true},
		{ID: "a2", shopID: "A", Title: "a2", Phase: "open", Remaining: 5},
		{ID: "b1", shopID: "B", Title: "b1", Phase: "open", Remaining: 9, ByBranch: true},
		{ID: "c1", shopID: "C", Title: "c1", Phase: "upcoming", Remaining: 5, series: "later"},
	}
	f := &homeFeed{cards: map[string]homeCard{}, series: map[string][]homeCard{"pair": {cards[0]}, "later": {cards[3]}}}
	for _, c := range cards {
		f.cards[c.ID] = c
		f.cands = append(f.cands, recs.Candidate{ID: c.ID})
	}
	boosted := []string{"c1", "b1", "gone"}
	got := buildSiteHome(f, boosted, []homeCard{cards[1], cards[0], cards[2]})

	// Not open yet: not on the page, not even when pinned. One per shop.
	if want := []string{"b1", "a2"}; !reflect.DeepEqual(got.Best, want) {
		t.Errorf("best = %v, want %v", got.Best, want)
	}
	if len(got.Coupons) != 3 {
		t.Errorf("coupons = %d, want the 3 open ones", len(got.Coupons))
	}
	if len(got.Series) != 1 || got.Series[0].Name != "pair" || got.Series[0].Coupons != 1 {
		t.Errorf("series = %+v, want pair only", got.Series)
	}
	if len(boosted) != 3 || boosted[2] != "gone" {
		t.Errorf("boosted was changed: %v", boosted)
	}
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), "claimed") || strings.Contains(string(b), "shopID") {
		t.Errorf("more than the public fields: %s", b)
	}
	if got.Coupons[2].Remaining != nil || *got.Coupons[0].Remaining != 5 {
		t.Error("remaining: only for coupons with one total")
	}

	// Nothing open: lists, not null.
	b, _ = json.Marshal(buildSiteHome(&homeFeed{}, nil, nil))
	if string(b) != `{"coupons":[],"best":[],"series":[]}` {
		t.Errorf("empty = %s", b)
	}
}
