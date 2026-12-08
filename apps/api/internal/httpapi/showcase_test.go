package httpapi

import (
	"fmt"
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

// Every sample campaign has its cover.
func TestDemoCovers(t *testing.T) {
	if len(demoCovers) != len(demoLabels) {
		t.Errorf("%d covers for %d campaigns", len(demoCovers), len(demoLabels))
	}
	for i, c := range demoCovers {
		if c.series != demoLabels[i].series || c.text == "" {
			t.Errorf("cover %d: %q for %q", i, c.series, demoLabels[i].series)
		}
		if _, err := showcaseFiles.ReadFile("showcase/campaigns/" + c.picture + ".jpg"); err != nil {
			t.Errorf("%s: %v (run scripts/campaign_covers.py)", c.series, err)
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
