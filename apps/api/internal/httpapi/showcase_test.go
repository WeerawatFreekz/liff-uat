package httpapi

import (
	"fmt"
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
			if _, err := showcaseFiles.ReadFile("showcase/img/" + c.Key + ".jpg"); err != nil {
				t.Errorf("%s: no picture (run scripts/showcase_images.py)", c.Key)
			}
		}
	}
	for i, b := range d.Banners {
		if !keys[b.Campaign] {
			t.Errorf("banner %q: no campaign %q", b.Title, b.Campaign)
		}
		if _, err := showcaseFiles.ReadFile(fmt.Sprintf("showcase/img/banner-%d.jpg", i+1)); err != nil {
			t.Errorf("banner %d: no picture", i+1)
		}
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
