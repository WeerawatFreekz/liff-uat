package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTranslations(t *testing.T) {
	tr := translations{"en": {Title: "Coffee"}, "zh": {Title: "咖啡", ImageURL: "zh.png"}}
	c := homeCard{Title: "กาแฟ", ImageURL: "th.png", ShopName: "ร้าน", i18n: tr, shopI18n: translations{"en": {Title: "Shop"}}}
	for lang, want := range map[string][3]string{
		"":   {"กาแฟ", "th.png", "ร้าน"},
		"en": {"Coffee", "th.png", "Shop"},
		"zh": {"咖啡", "zh.png", "ร้าน"}, // not translated: Thai
	} {
		if got := c.in(lang); [3]string{got.Title, got.ImageURL, got.ShopName} != want {
			t.Errorf("%q: %+v", lang, got)
		}
	}
	if c.Title != "กาแฟ" {
		t.Error("the shared card was changed")
	}

	// The shelf of the cached feed is shared between requests too.
	sh := homeShelf{Title: "แคมเปญ", i18n: translations{"en": {Title: "Campaigns"}}, Series: []homeSeries{{Name: "ก", Title: "ก", i18n: translations{"en": {Title: "A"}}}}}
	if en := sh.in("en"); en.Title != "Campaigns" || en.Series[0].Title != "A" || en.Series[0].Name != "ก" || sh.Series[0].Title != "ก" {
		t.Errorf("shelf: %+v, shared: %+v", en, sh)
	}

	r := httptest.NewRequest("GET", "/", nil)
	for in, want := range map[string]string{"": "", "th": "", "en": "en", "zh": "zh", "fr": ""} {
		r.Header.Set("X-Lang", in)
		if got := langOf(r); got != want {
			t.Errorf("X-Lang %q: %q", in, got)
		}
	}
}

func TestCleanI18n(t *testing.T) {
	s := &Server{}
	in := translations{"en": {Title: " Coffee "}, "zh": {Title: "  "}}
	if msg := s.cleanI18n(in, 10, 0); msg != "" || len(in) != 1 || in["en"].Title != "Coffee" {
		t.Errorf("%q %+v", msg, in)
	}
	for what, bad := range map[string]translations{
		"language":    {"fr": {Title: "Café"}},
		"title":       {"en": {Title: strings.Repeat("x", 11)}},
		"description": {"en": {Description: "x"}},
		"picture":     {"en": {ImageURL: "http://x/y.png"}},
	} {
		if s.cleanI18n(bad, 10, 0) == "" {
			t.Errorf("%s: accepted", what)
		}
	}
	if v, _ := translations(nil).Value(); v != nil {
		t.Error("nothing given must leave the column as it is")
	}
}
