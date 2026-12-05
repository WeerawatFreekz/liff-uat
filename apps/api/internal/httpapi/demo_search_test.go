package httpapi

// The search showcase (docs/search-demo.md), checked on the demo shops with
// the word groups and brands the migrations seed: no database, no language
// model, no embeddings, so only what works without them. Run after any
// change to search, seeds or demo shops.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/search"
)

var (
	sqlArray   = regexp.MustCompile(`ARRAY\[([^\]]*)\]`)
	sqlString  = regexp.MustCompile(`'((?:[^']|'')*)'`)
	seedGroup  = regexp.MustCompile(`^\s*\(ARRAY\[[^\]]*\](?:,\s*'(same|related)')?\),?\s*$`)
	seedBrand  = regexp.MustCompile(`^\s*\('([^']*)',\s*ARRAY\[([^\]]*)\]::text\[\],\s*ARRAY\[([^\]]*)\]::text\[\],\s*'([^']*)'\),?\s*$`)
	insertInto = regexp.MustCompile(`^INSERT INTO (\w+)`)
)

func sqlStrings(list string) []string {
	var out []string
	for _, m := range sqlString.FindAllStringSubmatch(list, -1) {
		out = append(out, strings.ReplaceAll(m[1], "''", "'"))
	}
	return out
}

// seeds reads the word groups and brands the migrations insert. Groups of
// 0011 are left out: 0012 moves them into the brand dictionary.
func seeds(t *testing.T) ([]search.Group, []search.Brand) {
	t.Helper()
	files, err := filepath.Glob("../migrate/migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations: %v", err)
	}
	var groups []search.Group
	var brands []search.Brand
	inGroup := func(w string, related bool) bool {
		for _, g := range groups {
			if g.Related == related && slices.Contains(g.Words, w) {
				return true
			}
		}
		return false
	}
	for _, f := range files {
		if strings.Contains(f, "0011_") {
			continue
		}
		if strings.Contains(f, "0012_") {
			// 0012 first takes buffet out of the food group, as seeded.
			for i, g := range groups {
				if !g.Related && slices.Equal(g.Words, []string{"อาหาร", "ร้านอาหาร", "food", "restaurant", "บุฟเฟ่ต์", "buffet"}) {
					groups[i].Words = []string{"อาหาร", "ร้านอาหาร", "food", "restaurant"}
				}
			}
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		table := ""
		for _, line := range strings.Split(string(b), "\n") {
			if m := insertInto.FindStringSubmatch(line); m != nil {
				table = m[1]
				continue
			}
			if strings.HasPrefix(line, "DELETE") || strings.HasPrefix(line, "UPDATE") || strings.HasPrefix(line, "CREATE") {
				table = ""
			}
			switch {
			case table == "search_synonyms" && seedGroup.MatchString(line):
				m := seedGroup.FindStringSubmatch(line)
				words := sqlStrings(sqlArray.FindStringSubmatch(line)[1])
				related := m[1] == "related"
				if !inGroup(words[0], related) { // as the migrations: only if the first word is new
					groups = append(groups, search.Group{Words: words, Related: related})
				}
			case table == "search_brands" && seedBrand.MatchString(line):
				m := seedBrand.FindStringSubmatch(line)
				brands = append(brands, search.Brand{Name: m[1], Aliases: sqlStrings(m[2]), Sells: sqlStrings(m[3]), Category: m[4]})
			}
		}
	}
	// 0012: two spellings of buffet in the admin's groups.
	for i, g := range groups {
		if slices.Contains(g.Words, "บุฟเฟ่ต์") {
			groups[i].Words = append(g.Words, "บุฟเฟต์")
		}
	}
	for _, a := range demoAliases {
		groups = append(groups, search.Group{Words: a})
	}
	if len(groups) < 15 || len(brands) < 15 {
		t.Fatalf("seeds not read: %d groups, %d brands", len(groups), len(brands))
	}
	return groups, brands
}

func demoSnapshot(t *testing.T) *search.Snapshot {
	groups, brands := seeds(t)
	now := time.Now()
	var docs []*search.Doc
	for _, shop := range demoShops {
		for i, c := range shop.campaigns {
			docs = append(docs, &search.Doc{
				ID: shop.slug + "-" + string(rune('a'+i)), Title: c.title, Description: c.desc, Shop: shop.name,
				ShopID: shop.slug, Category: c.category, Tags: c.tags,
				OpensAt: now.Add(-time.Hour), ClosesAt: now.AddDate(0, 0, 60),
			})
		}
	}
	snap := search.NewSnapshotGroups(docs, append(groups, search.BrandGroups(brands)...), nil)
	snap.SetBrands(brands)
	return snap
}

func shops(hits []search.Hit) []string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Doc.ShopID)
	}
	return out
}

func TestSearchShowcase(t *testing.T) {
	snap := demoSnapshot(t)
	find := func(text string) search.Result {
		q := search.Query{Text: text}
		if f, ok := snap.Correct(text); ok {
			q.Text = f
		}
		return snap.Search(q)
	}
	first := func(text, shop string) search.Result {
		t.Helper()
		r := find(text)
		if len(r.Hits) == 0 || r.Hits[0].Doc.ShopID != shop {
			t.Errorf("%q: want %s first, got %v (related %v)", text, shop, shops(r.Hits), shops(r.Related))
		}
		return r
	}
	only := func(text string, want ...string) {
		t.Helper()
		got := shops(find(text).Hits)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q: want matches %v, got %v", text, want, got)
		}
	}
	has := func(list []string, w string) bool { return slices.Contains(list, w) }

	// Typos, the English keyboard, spellings.
	first("กาปฟ", "demo-brew-lab")
	first("หาปฟ", "demo-brew-lab")
	first("dkca", "demo-brew-lab")
	first("o;f", "demo-baibua-spa")
	first("ชาบุ", "demo-baan-mor")
	first("หมูกะทะ", "demo-moo-kata")
	first("บราวชูก้า", "demo-cha-taiwan")
	first("นวดดดด", "demo-baibua-spa")
	// Correct words stay as they are.
	only("หมา", "demo-happy-paws")
	if r := find("เดท"); len(r.Hits) > 0 && r.Hits[0].Doc.ShopID == "demo-kids-land" {
		t.Errorf("เดท read as เด็ก: %v", shops(r.Hits))
	}

	// Brands: the shop's own names, and brands with no campaign here.
	only("บรูแล็บ", "demo-brew-lab")
	only("ไอรอน", "demo-iron-gym")
	only("b r e w", "demo-brew-lab")
	r := find("สตาบัค")
	if len(r.Hits) != 0 || !has(shops(r.Related), "demo-brew-lab") || !has(r.Missing, "สตาร์บัคส์") {
		t.Errorf("สตาบัค: matches %v related %v missing %v", shops(r.Hits), shops(r.Related), r.Missing)
	}
	if has(shops(r.Related), "demo-baan-mor") {
		t.Errorf("สตาบัค: shabu among related %v", shops(r.Related))
	}
	r = find("ชาตรามือ")
	if len(r.Hits) != 0 || !has(shops(r.Related), "demo-cha-taiwan") {
		t.Errorf("ชาตรามือ: matches %v related %v", shops(r.Hits), shops(r.Related))
	}
	if r = find("kfc"); len(r.Hits)+len(r.Related) != 0 || !has(r.Missing, "เคเอฟซี") {
		t.Errorf("kfc: no fried chicken here, want nothing: %v %v missing %v", shops(r.Hits), shops(r.Related), r.Missing)
	}

	// What people ask for beyond words.
	r = find("กาแฟหรือชานม")
	if !has(shops(r.Hits), "demo-brew-lab") || !has(shops(r.Hits), "demo-cha-taiwan") {
		t.Errorf("กาแฟหรือชานม: %v", shops(r.Hits))
	}
	for _, text := range []string{"ชาบูไม่เอาบุฟเฟ่ต์", "ชาบูไม่เอาบุฟเฟต์"} {
		r = find(text)
		if has(shops(r.Hits), "demo-moo-kata") || has(shops(r.Related), "demo-moo-kata") || !has(shops(r.Hits), "demo-baan-mor") {
			t.Errorf("%q: %v / %v", text, shops(r.Hits), shops(r.Related))
		}
	}
	if r = find("ชาบูไม่เกิน 500"); len(r.Ignored) != 1 || !has(shops(r.Hits), "demo-baan-mor") {
		t.Errorf("ชาบูไม่เกิน 500: ignored %v hits %v", r.Ignored, shops(r.Hits))
	}
	first("1+1", "demo-brew-lab")
	if r = find("บุฟเฟ่ต์ไม่แพง"); !has(r.Soft, "cheap") || !has(shops(r.Hits), "demo-moo-kata") {
		t.Errorf("บุฟเฟ่ต์ไม่แพง: soft %v hits %v", r.Soft, shops(r.Hits))
	}
	r = find("กินอะไรดี")
	if r.Browse != "food" || len(r.Hits) == 0 {
		t.Errorf("กินอะไรดี: browse %q hits %v", r.Browse, shops(r.Hits))
	}
	for _, h := range r.Hits {
		if h.Doc.Category != "food" {
			t.Errorf("กินอะไรดี: %s is not food", h.Doc.ShopID)
		}
	}
	// Part of it: what matches, then the rest apart.
	r = find("อาหารญี่ปุ่น")
	for _, h := range r.Hits {
		if h.Doc.ShopID == "demo-moo-kata" {
			t.Errorf("อาหารญี่ปุ่น: หมูกระทะ among matches")
		}
	}
	// Not here: nothing, not a guess.
	if r = find("ประกันรถยนต์"); len(r.Hits)+len(r.Related) != 0 {
		t.Errorf("ประกันรถยนต์: %v %v", shops(r.Hits), shops(r.Related))
	}
	if r = find("' OR 1=1 --"); len(r.Hits) != 0 {
		t.Errorf("sql text: %v", shops(r.Hits))
	}
}

func TestSearchShowcaseBuffetAndBrands(t *testing.T) {
	snap := demoSnapshot(t)
	r := snap.Search(search.Query{Text: "บุฟเฟ่ต์ไม่แพง"})
	for _, h := range r.Hits {
		if h.Doc.ShopID != "demo-moo-kata" {
			t.Errorf("บุฟเฟ่ต์ไม่แพง: %s is no buffet", h.Doc.ShopID)
		}
	}
	if r := snap.Search(search.Query{Text: "kfc หรือ mc"}); len(r.Hits) != 0 || len(r.Missing) != 2 {
		t.Errorf("kfc หรือ mc: matches %v missing %v", shops(r.Hits), r.Missing)
	}
	// Stores with no campaign and no store of the kind among the demo shops:
	// said so, and nothing else shown.
	for text, brand := range map[string]string{
		"ไทยวัสดุ": "ไทวัสดุ", "ไทวัสดุ": "ไทวัสดุ", "บุญถาวร": "บุญถาวร", "Central": "เซ็นทรัล",
		"homepro": "โฮมโปร", "ikea": "อิเกีย",
	} {
		q := search.Query{Text: text}
		if f, ok := snap.Correct(text); ok {
			q.Text = f
		}
		r := snap.Search(q)
		if len(r.Hits)+len(r.Related) != 0 || !slices.Contains(r.Missing, brand) {
			t.Errorf("%q: matches %v related %v missing %v", text, shops(r.Hits), shops(r.Related), r.Missing)
		}
	}
	if r := snap.Search(search.Query{Text: "ไทวัสดุหรือบุญถาวร"}); len(r.Missing) != 2 {
		t.Errorf("ไทวัสดุหรือบุญถาวร: missing %v", r.Missing)
	}
}
