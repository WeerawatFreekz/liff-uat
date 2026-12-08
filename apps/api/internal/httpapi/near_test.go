package httpapi

import "testing"

func TestPlacesOf(t *testing.T) {
	n := func(v int) *int { return &v }
	cards := []homeCard{
		{ID: "split", Capacity: 150, Remaining: 148, ByBranch: true},
		{ID: "shared", Capacity: 80, Remaining: 7},
	}
	a, b, c := nearPlace{ID: "A"}, nearPlace{ID: "B"}, nearPlace{ID: "C"}
	got := placesOf(cards, []placeLink{
		{a, "shared", "a1", nil, 0},
		{a, "split", "a2", n(100), 98},
		{a, "split", "a3", n(100), 90}, // a second branch there, with more left
		{b, "split", "b1", n(50), 50},  // gone here
		{b, "shared", "b2", nil, 0},
		{c, "split", "c1", n(5), 5}, // the only coupon, gone
		{c, "hidden", "c2", nil, 0}, // not among the cards
	})
	if len(got) != 2 || got[0].ID != "A" || got[1].ID != "B" {
		t.Fatalf("places: %+v", got)
	}
	if got[0].Coupons != 2 || got[1].Coupons != 1 {
		t.Fatalf("counts: %+v", got)
	}
	if s := got[0].cards[0]; s.ID != "split" || s.Remaining != 10 || s.Capacity != 100 || s.ByBranch || s.BranchID != "a3" {
		t.Errorf("seats of the branch: %+v", s)
	}
	if s := got[0].cards[1]; s.ID != "shared" || s.Remaining != 7 || s.BranchID != "" {
		t.Errorf("shared seats: %+v", s)
	}
	if cards[0].Remaining != 148 || !cards[0].ByBranch {
		t.Error("the cards of the feed were changed")
	}
}
