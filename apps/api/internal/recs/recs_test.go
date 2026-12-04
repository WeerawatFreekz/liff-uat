package recs

import (
	"slices"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestRank(t *testing.T) {
	cands := []Candidate{
		{ID: "coffee2", Category: "drink", ShopID: "s2"},
		{ID: "cake", Category: "dessert", ShopID: "s3", Pop: 100},
		{ID: "tea", Category: "drink", ShopID: "s4"},
		{ID: "spa", Category: "beauty", ShopID: "s5", Pop: 50},
		{ID: "coffee1", Category: "drink", ShopID: "s1"}, // opened already, not claimed
		{ID: "won", Category: "drink", ShopID: "s1"},
		{ID: "shop1-other", Category: "", ShopID: "s1"},
	}
	recent := []string{"coffee1", "closed-old"} // closed-old is no longer a candidate
	co := [][]redis.Z{
		{{Member: "cake", Score: 10}, {Member: "coffee2", Score: 5}}, // opened together with coffee1
		{},
	}
	got := rank(recent, co, cands, map[string]bool{"won": true}, 10)

	if slices.Contains(got, "won") {
		t.Errorf("claimed campaign recommended: %v", got)
	}
	if slices.Contains(got, "spa") {
		t.Errorf("popularity alone should not recommend: %v", got)
	}
	if got[0] != "cake" {
		t.Errorf("most opened-together first, got %v", got)
	}
	// coffee2: related + same category, ahead of tea (category only)
	if slices.Index(got, "coffee2") > slices.Index(got, "tea") {
		t.Errorf("coffee2 should rank above tea: %v", got)
	}
	if !slices.Contains(got, "shop1-other") {
		t.Errorf("same shop should count: %v", got)
	}
	if slices.Contains(got, "coffee1") {
		t.Errorf("already opened should be left out: %v", got)
	}
	if got := rank(recent, co, cands, nil, 2); len(got) != 2 {
		t.Errorf("limit not applied: %v", got)
	}
	if got := rank(nil, nil, cands, nil, 10); len(got) != 0 {
		t.Errorf("no history should give nothing: %v", got)
	}
}

func TestPairs(t *testing.T) {
	got := Pairs(func(yield func(string, []string)) {
		yield("a", []string{"a", "b", "c"}) // list already has the new view first
		yield("a", []string{"a", "b"})      // someone else, same pair again
	})
	want := map[[2]string]int{
		{"a", "b"}: 2, {"b", "a"}: 2,
		{"a", "c"}: 1, {"c", "a"}: 1,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%v = %d, want %d", k, got[k], v)
		}
	}
}
