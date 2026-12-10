package httpapi

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/search"
)

// The showcase holds together: every picture there, every banner and shelf
// pointing at a campaign, values the database takes.
func TestShowcaseData(t *testing.T) {
	d, err := loadShowcase()
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, shop := range d.Shops {
		if len(shop.Slug) <= len(demoSlugPrefix) || shop.Slug[:len(demoSlugPrefix)] != demoSlugPrefix {
			t.Errorf("%s: slug must start with %s (so -remove-demo takes it away)", shop.Slug, demoSlugPrefix)
		}
		for _, c := range shop.Campaigns {
			if keys[c.Key] {
				t.Errorf("%s twice", c.Key)
			}
			keys[c.Key] = true
			if _, ok := search.Categories[c.Category]; !ok {
				t.Errorf("%s: category %q", c.Key, c.Category)
			}
			if c.Mode != "instant" && c.Mode != "queue" {
				t.Errorf("%s: mode %q", c.Key, c.Mode)
			}
			if c.Capacity <= 0 || c.Days <= 0 || c.Opens+c.Days <= 0 || c.Title == "" || c.Desc == "" {
				t.Errorf("%s: %+v", c.Key, c)
			}
			checkShowcasePicture(t, c.Key, c.Key, c.Picture)
		}
	}
	for i, b := range d.Banners {
		if !keys[b.Campaign] {
			t.Errorf("banner %q: no campaign %q", b.Title, b.Campaign)
		}
		checkShowcasePicture(t, b.Title, fmt.Sprintf("banner-%d", i+1), b.Picture)
	}
	kinds := map[string]bool{"manual": true, "open_now": true, "upcoming": true, "ending_soon": true, "newest": true, "popular": true, "for_you": true}
	for _, s := range d.Shelves {
		if !kinds[s.Kind] || (s.Kind == "manual") != (len(s.Items) > 0) {
			t.Errorf("shelf %q: kind %q items %v", s.Title, s.Kind, s.Items)
		}
		for _, k := range s.Items {
			if !keys[k] {
				t.Errorf("shelf %q: no campaign %q", s.Title, k)
			}
		}
	}
}

// Every sample campaign has its cover, those of more.json too.
func TestDemoCovers(t *testing.T) {
	b, err := showcaseFiles.ReadFile("showcase/more.json")
	if err != nil {
		t.Fatal(err)
	}
	var more moreData
	if err := json.Unmarshal(b, &more); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, l := range demoLabels {
		want[l.series] = true
	}
	for name := range more.Series {
		want[name] = true
	}
	for _, c := range demoCovers {
		if !want[c.series] || c.text == "" {
			t.Errorf("cover %q: no such sample campaign, or no text", c.series)
		}
		delete(want, c.series)
		if _, err := showcaseFiles.ReadFile("showcase/campaigns/" + c.picture + ".jpg"); err != nil {
			t.Errorf("%s: %v (run scripts/campaign_covers.py)", c.series, err)
		}
	}
	for name := range want {
		t.Errorf("campaign %q has no cover", name)
	}
	// Each extra coupon: a picture, both languages, and a campaign that exists.
	for _, c := range more.Coupons {
		if _, err := showcaseFiles.ReadFile("showcase/img/" + c.Key + ".jpg"); err != nil {
			t.Errorf("%s: %v (run scripts/showcase_images.py --more)", c.Key, err)
		}
		if c.En.Title == "" || c.Zh.Title == "" || len(c.En.Cond) != len(c.Cond) || len(c.Zh.Cond) != len(c.Cond) {
			t.Errorf("%s: English or Chinese missing", c.Key)
		}
		if !slices.ContainsFunc(demoCovers, func(d struct{ series, picture, text string }) bool { return d.series == c.Series }) {
			t.Errorf("%s: campaign %q is not a sample campaign", c.Key, c.Series)
		}
	}
}

// Ours in img/, or an address on the one host pictures are downloaded from.
func checkShowcasePicture(t *testing.T, what, name, url string) {
	t.Helper()
	if url != "" {
		if !strings.HasPrefix(url, "https://"+showcasePictureHost+"/") {
			t.Errorf("%s: picture %q not on %s", what, url, showcasePictureHost)
		}
		return
	}
	if _, err := showcaseFiles.ReadFile("showcase/img/" + name + ".jpg"); err != nil {
		t.Errorf("%s: no picture %s.jpg (run scripts/showcase_images.py)", what, name)
	}
}
