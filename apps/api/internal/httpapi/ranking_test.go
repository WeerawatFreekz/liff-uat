package httpapi

import (
	"math"
	"testing"
	"time"
)

func TestTrendScore(t *testing.T) {
	day := func(m map[string]float64) []map[string]float64 { return []map[string]float64{m} }
	// A coupon used at the shop beats one that many only looked at.
	got := trendScore(day(map[string]float64{"looked": 6, "used": 1}), day(map[string]float64{"used": 1}), day(map[string]float64{"used": 1}))
	if got["used"] != 1+3+5 || got["looked"] != 6 {
		t.Fatalf("today: %v", got)
	}
	// Older days weigh less; past 7 days nothing counts.
	old := make([]map[string]float64, 9)
	for d := range old {
		old[d] = map[string]float64{"x": 1}
	}
	want := 0.0
	for _, w := range trendDays {
		want += w
	}
	if g := trendScore(old, nil, nil)["x"]; math.Abs(g-want) > 1e-9 {
		t.Errorf("7 days: got %v want %v", g, want)
	}
}

func TestBoostOf(t *testing.T) {
	soon, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	if boostOf(2, &soon, "a") == nil || boostOf(2, &past, "a") != nil || boostOf(0, &soon, "") != nil || boostOf(1, nil, "") != nil {
		t.Error("a level counts only while it lasts")
	}
}

func TestHotFirst(t *testing.T) {
	cards := []homeCard{
		{ID: "ending", Phase: "open"}, {ID: "chain", Phase: "open"}, {ID: "soon", Phase: "upcoming"},
		{ID: "few", Phase: "open"}, {ID: "hit", Phase: "open"},
	}
	uses := map[string]placeUses{"hit": {45, 30}, "few": {9, 8}, "soon": {99, 99}}
	got := hotFirst(cards, uses, map[string]float64{"chain": 500, "hit": 1})
	for i, id := range []string{"hit", "few", "chain", "ending", "soon"} {
		if got[i].ID != id {
			t.Fatalf("place %d: %s, want %s", i, got[i].ID, id)
		}
	}
	if got[0].UsedHere != 45 || got[1].UsedHere != 0 {
		t.Errorf("uses shown: %d, %d", got[0].UsedHere, got[1].UsedHere)
	}
	if cards[0].ID != "ending" || cards[4].UsedHere != 0 {
		t.Error("the cards of the feed were changed")
	}
}
