package httpapi

import (
	"slices"
	"strings"
	"testing"
)

func TestProvinces(t *testing.T) {
	n := 0
	for _, r := range regions {
		n += len(r.Provinces)
	}
	if n != 77 || len(provinceOrder) != 77 {
		t.Errorf("%d provinces, %d different; Thailand has 77", n, len(provinceOrder))
	}
	got, ok := cleanProvinces([]string{"ภูเก็ต", "กรุงเทพมหานคร", "ภูเก็ต"})
	if !ok || !slices.Equal(got, []string{"กรุงเทพมหานคร", "ภูเก็ต"}) {
		t.Errorf("cleanProvinces: %v %v", got, ok)
	}
	if got, ok := cleanProvinces(nil); !ok || got == nil || len(got) != 0 {
		t.Errorf("none must be an empty list, not NULL: %v %v", got, ok)
	}
	if _, ok := cleanProvinces([]string{"โตเกียว"}); ok {
		t.Error("took an unknown province")
	}
	if s, ok := cleanSeries("  ปีใหม่   2570 "); !ok || s != "ปีใหม่ 2570" {
		t.Errorf("cleanSeries: %q %v", s, ok)
	}
	if _, ok := cleanSeries(strings.Repeat("ก", maxSeries+1)); ok {
		t.Error("took a series name that is too long")
	}
}

// Every demo shop has one sample promotion, with provinces that exist.
func TestDemoLabels(t *testing.T) {
	known := map[string]bool{}
	for _, s := range demoShops {
		known[s.slug] = true
	}
	d, err := loadShowcase()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range d.Shops {
		known[s.Slug] = true
	}
	seen := map[string]bool{}
	for _, l := range demoLabels {
		if s, ok := cleanSeries(l.series); !ok || s != l.series || s == "" {
			t.Errorf("series %q", l.series)
		}
		for shop, p := range l.shops {
			slug := demoSlugPrefix + shop
			if !known[slug] || seen[slug] {
				t.Errorf("%s: no such shop, or twice", slug)
			}
			seen[slug] = true
			if _, ok := cleanProvinces(p); !ok {
				t.Errorf("%s: provinces %v", slug, p)
			}
		}
	}
	for slug := range known {
		if !seen[slug] {
			t.Errorf("%s has no sample promotion", slug)
		}
	}
}
