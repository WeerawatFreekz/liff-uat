package httpapi

import (
	"fmt"
	"testing"
	"time"
)

func TestPeopleStep(t *testing.T) {
	for n, want := range map[int]int{0: 0, 99: 0, 100: 100, 499: 100, 500: 500, 999: 500, 1000: 1000, 1999: 1000, 2000: 2000, 9999: 9000, 10_000: 10_000, 55_000: 10_000} {
		if got := peopleStep(n); got != want {
			t.Errorf("%d people: %d, want %d", n, got, want)
		}
	}
	for step, want := range map[int]string{100: "100+", 1000: "1,000+", 9000: "9,000+", 10_000: "9,999+"} {
		if got := peopleLabel(step); got != want {
			t.Errorf("step %d: %q, want %q", step, got, want)
		}
	}
}

func TestIsHot(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, thaiTime)
	for _, c := range []struct {
		name            string
		days            float64
		lastDay, before int
		want            bool
	}{
		{"three times a usual day", 30, 30, 70, true},
		{"exactly twice", 30, 20, 70, false},
		{"too few", 30, 19, 0, false},
		{"quiet for a week, then 20", 30, 20, 0, true},
		{"just opened: no usual day yet", 2.9, 500, 0, false},
		{"open 3 days: usual = 2 days", 3, 41, 40, true},
		{"open 3 days, not over twice", 3, 40, 40, false},
	} {
		open := now.Add(-time.Duration(c.days * 24 * float64(time.Hour)))
		if got := (badgeCoupon{opens: open, lastDay: c.lastDay, before7: c.before}).isHot(now); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func (s badgeShop) row(kind string) badgeRow {
	for _, b := range s.Badges {
		if b.Kind == kind {
			return b
		}
	}
	return badgeRow{}
}

// tenShops: s0 to s9 in one category and one area, all of them old.
func tenShops(people ...int) ([]badgeShop, []badgeGroup) {
	shops := []badgeShop{}
	cat := badgeGroup{Kind: "category", ID: "food", Name: "หมวดอาหาร", people: map[string]int{}, member: map[string]bool{}}
	area := badgeGroup{Kind: "area", Name: "ย่านอารีย์", people: map[string]int{}, member: map[string]bool{}}
	for i := range 10 {
		id := fmt.Sprintf("s%d", i)
		shops = append(shops, badgeShop{ID: id, Name: id})
		cat.member[id], area.member[id] = true, true
		if i < len(people) {
			cat.people[id], area.people[id] = people[i], people[i]
		}
	}
	return shops, []badgeGroup{cat, area}
}

func TestBadgeRanks(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, thaiTime)

	shops, groups := tenShops(90, 80, 40, 40, 35, 29)
	giveBadges(now, shops, groups, nil)
	for i, want := range []struct{ top, area bool }{{true, true}, {false, true}, {false, true}, {false, true}, {false, false}, {false, false}} {
		if got := shops[i]; got.row(badgeTop).Got != want.top || got.row(badgeArea).Got != want.area {
			t.Errorf("s%d: %+v", i, got.Badges)
		}
	}
	if shops[0].Front != badgeTop || shops[1].Front != badgeArea || shops[4].Front != "" {
		t.Errorf("front: %q %q %q", shops[0].Front, shops[1].Front, shops[4].Front)
	}

	// Fewer than 30 people wins nothing.
	shops, groups = tenShops(29, 5)
	giveBadges(now, shops, groups, nil)
	if shops[0].row(badgeTop).Got || shops[0].row(badgeArea).Got {
		t.Error("29 people were ranked")
	}

	// A sample or Private shop is not in the ranking, nor in the ten.
	for _, out := range []string{"sample", "private"} {
		shops, groups = tenShops(90, 80)
		shops[0].Out, shops[0].Ever = out, 5000
		giveBadges(now, shops, groups, nil)
		if len(shops[0].Badges) != 0 || shops[0].Front != "" || groups[0].Shops != 9 || shops[1].row(badgeTop).Got {
			t.Errorf("%s: %+v, group of %d", out, shops[0].Badges, groups[0].Shops)
		}
	}
	shops, groups = tenShops(90, 80)
	shops = append(shops, badgeShop{ID: "x", Name: "x"})
	groups[0].member["x"] = true
	shops[0].Out = "sample"
	giveBadges(now, shops, groups, nil)
	if !shops[1].row(badgeTop).Got || len(groups[0].Got) != 1 {
		t.Error("without the sample shop the next one is first")
	}
}

func TestBadgeRules(t *testing.T) {
	for n, want := range map[int]string{99: "", 874: "500+", 3260: "3,000+"} {
		l := []badgeShop{{Ever: n}}
		if giveBadges(time.Now(), l, nil, nil); l[0].Used != want {
			t.Errorf("%d people: %q", n, l[0].Used)
		}
	}
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, thaiTime)
	give := func(s badgeShop, cs ...badgeCoupon) badgeShop {
		s.ID = "a"
		l := []badgeShop{s}
		giveBadges(now, l, nil, cs)
		return l[0]
	}
	for _, c := range []struct {
		name string
		shop badgeShop
		kind string
		want bool
	}{
		{"loved", badgeShop{Days90: 50, Back90: 15}, badgeLove, true},
		{"49 people", badgeShop{Days90: 49, Back90: 49}, badgeLove, false},
		{"29.4%", badgeShop{Days90: 51, Back90: 15}, badgeLove, false},
		{"100 people", badgeShop{Ever: 100}, badgePeople, true},
		{"99 people", badgeShop{Ever: 99}, badgePeople, false},
		{"new", badgeShop{created: now.AddDate(0, 0, -29), open: true}, badgeNew, true},
		{"new without a coupon", badgeShop{created: now.AddDate(0, 0, -1)}, badgeNew, false},
		{"30 days", badgeShop{created: now.AddDate(0, 0, -30), open: true}, badgeNew, false},
	} {
		if got := give(c.shop).row(c.kind); got.Got != c.want || got.Note == "" {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	hot := badgeCoupon{shop: "a", title: "ลด 40", opens: now.AddDate(0, 0, -9), lastDay: 30, before7: 7}
	if s := give(badgeShop{Ever: 700, open: true, created: now}, hot); s.Front != badgeHot || !s.row(badgeNew).Got {
		t.Errorf("front %q, %+v", s.Front, s.Badges)
	}
}

// Customers get the badges in order, with "hot" on that coupon only.
func TestBadgeTags(t *testing.T) {
	now := time.Now()
	shops := []badgeShop{{ID: "a", Ever: 640, Days90: 60, Back90: 21, created: now.AddDate(-1, 0, 0)}}
	giveBadges(now, shops, nil, []badgeCoupon{{id: "c1", shop: "a", opens: now.AddDate(0, 0, -9), lastDay: 50}})
	set := &badgeSet{shops: map[string][]badgeTag{"a": shops[0].tags}, hot: map[string]bool{"c1": true}}
	kinds := func(tags []badgeTag) (out string) {
		for _, x := range tags {
			out += fmt.Sprint(x.Kind, x.N, " ")
		}
		return out
	}
	for want, got := range map[string][]badgeTag{
		"hot0 love35 people500 ": set.shop("a"),
		"hot0 love0 people500 ":  slim(set.coupon("a", "c1")),
		"love35 people500 ":      set.coupon("a", "c2"),
	} {
		if kinds(got) != want {
			t.Errorf("%q, want %q", kinds(got), want)
		}
	}
	if len(set.shop("a")) != 3 || (*badgeSet)(nil).coupon("a", "c1") != nil || set.coupon("b", "c1") != nil {
		t.Error("the shop's own list was changed, or a badge from nowhere")
	}
}
