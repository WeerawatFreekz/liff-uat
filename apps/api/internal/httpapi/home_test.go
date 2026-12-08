package httpapi

import (
	"reflect"
	"testing"
	"time"
)

func TestHomeRefValid(t *testing.T) {
	id := "0b6f3c2e-4a1d-4c8e-9f00-123456789abc"
	cases := []struct {
		ref  homeRef
		want bool
	}{
		{homeRef{"banner", id}, true},
		{homeRef{"shelf", id}, true},
		{homeRef{"campaign", id}, false},
		{homeRef{"banner", "not-a-uuid"}, false},
		{homeRef{"banner", "0B6F3C2E-4A1D-4C8E-9F00-123456789ABC"}, false}, // Postgres prints lower case
		{homeRef{"banner", id + "x"}, false},
	}
	for _, c := range cases {
		if got := c.ref.valid(); got != c.want {
			t.Errorf("%+v.valid() = %v, want %v", c.ref, got, c.want)
		}
	}
}

func TestHomeItemCheck(t *testing.T) {
	str := func(s string) *string { return &s }
	now := time.Now()
	later := now.Add(time.Hour)
	cases := []struct {
		name   string
		in     homeItemInput
		create bool
		bad    bool
	}{
		{"create needs a title", homeItemInput{}, true, true},
		{"blank title", homeItemInput{Title: str("   ")}, false, true},
		{"update without title is fine", homeItemInput{}, false, false},
		{"long title", homeItemInput{Title: str(string(make([]rune, 121)))}, true, true},
		{"ends before starts", homeItemInput{Title: str("x"), StartsAt: &later, EndsAt: &now}, true, true},
		{"ok", homeItemInput{Title: str(" x "), StartsAt: &now, EndsAt: &later}, true, false},
	}
	for _, c := range cases {
		in := c.in
		if msg := in.check(c.create); (msg != "") != c.bad {
			t.Errorf("%s: check() = %q", c.name, msg)
		}
	}
	in := homeItemInput{Title: str("  trimmed  ")}
	in.check(true)
	if *in.Title != "trimmed" {
		t.Errorf("title not trimmed: %q", *in.Title)
	}
}

func TestBannerTarget(t *testing.T) {
	str := func(s string) *string { return &s }
	id := "0b6f3c2e-4a1d-4c8e-9f00-123456789abc"
	cases := []struct {
		name string
		in   bannerTarget
		want string // "" = refused
	}{
		{"old admin page, coupon", bannerTarget{CampaignID: &id}, "coupon"},
		{"old admin page, picture only", bannerTarget{CampaignID: str("")}, "none"},
		{"coupon", bannerTarget{Target: str("coupon"), CampaignID: &id}, "coupon"},
		{"coupon not chosen", bannerTarget{Target: str("coupon"), CampaignID: str("")}, ""},
		{"several", bannerTarget{Target: str("coupons"), CampaignIDs: []string{id}}, "coupons"},
		{"several, none chosen", bannerTarget{Target: str("coupons")}, ""},
		{"several, bad id", bannerTarget{Target: str("coupons"), CampaignIDs: []string{"x"}}, ""},
		{"campaign", bannerTarget{Target: str("series"), Series: " ปีใหม่  2570 "}, "series"},
		{"campaign not chosen", bannerTarget{Target: str("series"), Series: " "}, ""},
		{"a link", bannerTarget{Target: str("https://example.com")}, ""},
	}
	for _, c := range cases {
		msg := c.in.check()
		if (msg == "") != (c.want != "") || (msg == "" && *c.in.Target != c.want) {
			t.Errorf("%s: %q, target %q", c.name, msg, *c.in.Target)
		}
	}
	// What the target does not use is dropped.
	in := bannerTarget{Target: str("series"), Series: " ปีใหม่  2570 ", CampaignID: &id, CampaignIDs: []string{id}}
	if in.check(); in.Series != "ปีใหม่ 2570" || in.CampaignID != nil || in.CampaignIDs != nil {
		t.Errorf("left behind: %+v", in)
	}
	var unchanged bannerTarget
	if msg := unchanged.check(); msg != "" || unchanged.Target != nil {
		t.Errorf("an update without a target changed it: %q", msg)
	}
}

func TestSeriesCards(t *testing.T) {
	same := func(a, b homeSeries) bool { return reflect.DeepEqual(a, b) }
	f := &homeFeed{
		series: map[string][]homeCard{
			"a": {{ID: "1"}, {ID: "2", ImageURL: "coupon.png"}},
			"b": {{ID: "3"}, {ID: "4"}, {ID: "5"}},
			"c": {{ID: "6"}},
		},
		seriesInfo: map[string]seriesInfo{"b": {image: "own.png"}},
	}
	all := f.seriesCards(nil, 2)
	if len(all) != 2 || !same(all[0], homeSeries{Name: "b", Title: "b", ImageURL: "own.png", Coupons: 3}) || !same(all[1], homeSeries{Name: "a", Title: "a", ImageURL: "coupon.png", Coupons: 2}) {
		t.Errorf("all: %+v", all)
	}
	picked := f.seriesCards([]string{"c", "gone", "a"}, 12)
	if len(picked) != 2 || picked[0].Name != "c" || picked[1].Name != "a" {
		t.Errorf("picked: %+v", picked)
	}

	// "Near me" comes first among all, where it is put among picked ones, and
	// not at all while it is off (above).
	f.Near = &nearInfo{Name: "ใกล้ฉัน", coupons: 4}
	f.places = []nearPlace{{cards: []homeCard{{ImageURL: "near.png"}}}}
	near := homeSeries{Name: "ใกล้ฉัน", Title: "ใกล้ฉัน", ImageURL: "near.png", Coupons: 4, Near: true}
	if all := f.seriesCards(nil, 2); len(all) != 2 || !same(all[0], near) || all[1].Name != "b" {
		t.Errorf("all with near: %+v", all)
	}
	if picked := f.seriesCards([]string{"c", nearKey}, 12); len(picked) != 2 || !same(picked[1], near) {
		t.Errorf("picked with near: %+v", picked)
	}
	if _, ok := cleanSeries(nearKey); ok {
		t.Error("a campaign may not be called " + nearKey)
	}
}
