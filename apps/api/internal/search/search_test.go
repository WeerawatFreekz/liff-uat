package search

import (
	"strings"
	"testing"
	"time"
)

func docs() []*Doc {
	future := time.Now().Add(24 * time.Hour)
	mk := func(id, title, shop, cat, desc string, tags ...string) *Doc {
		return &Doc{ID: id, Title: title, Shop: shop, ShopID: "s-" + id, Category: cat, Description: desc, Tags: tags,
			OpensAt: time.Now().Add(-time.Hour), ClosesAt: future, Capacity: 10, Remaining: 5}
	}
	return []*Doc{
		mk("massage", "นวดแผนไทย 60 นาที ลด 50%", "บ้านสบาย", "beauty", "นวดคลายเส้น"),
		mk("coffee", "อเมริกาโน่ ซื้อ 1 แถม 1", "สตาร์บัคส์ สยาม", "drink", "เฉพาะแก้วใหญ่"),
		mk("cake", "เค้กช็อกโกแลต ลด 20%", "After You", "dessert", ""),
		mk("nails", "ทำเล็บเจล ราคาพิเศษ", "Nail Studio", "beauty", "", "เจล"),
	}
}

func snap() *Snapshot {
	return NewSnapshot(append(docs(), &Doc{ID: "shabu", Title: "ชาบูหม้อร้อน ลด 100", Shop: "ชาบูดี", Category: "food",
		OpensAt: time.Now().Add(-time.Hour), ClosesAt: time.Now().Add(time.Hour)}, &Doc{ID: "tea", Title: "ชานมไข่มุก 1 แถม 1",
		Shop: "ร้านชา", Category: "drink", OpensAt: time.Now().Add(-time.Hour), ClosesAt: time.Now().Add(time.Hour)}),
		[][]string{{"นวด", "สปา", "massage", "ผ่อนคลาย"}, {"กาแฟ", "คาเฟ่", "coffee", "อเมริกาโน่"}, {"ชา", "ชานม", "tea"}}, nil)
}

func ids(r Result) []string {
	var out []string
	for _, h := range r.Hits {
		out = append(out, h.Doc.ID)
	}
	return out
}

func first(t *testing.T, s *Snapshot, q Query, want string) Result {
	t.Helper()
	r := s.Search(q)
	if len(r.Hits) == 0 || r.Hits[0].Doc.ID != want {
		t.Errorf("%q: got %v, want %s first", q.Text, ids(r), want)
	}
	return r
}

// related: like first, for the "ใกล้เคียง" list (part of the words, or meaning only).
func related(t *testing.T, s *Snapshot, q Query, want string) Result {
	t.Helper()
	r := s.Search(q)
	if len(r.Related) == 0 || r.Related[0].Doc.ID != want {
		var got []string
		for _, h := range r.Related {
			got = append(got, h.Doc.ID)
		}
		t.Errorf("%q: related %v (matches %v), want %s first", q.Text, got, ids(r), want)
	}
	return r
}

func TestSearchBasics(t *testing.T) {
	s := snap()
	first(t, s, Query{Text: "นวด"}, "massage")
	first(t, s, Query{Text: "  สตาร์บัคส์ "}, "coffee") // shop name, spaces
	first(t, s, Query{Text: "สตาบัค"}, "coffee")        // typo
	first(t, s, Query{Text: "MASSAGE"}, "massage")      // English synonym, any case
	first(t, s, Query{Text: "กาแฟ"}, "coffee")          // synonym of อเมริกาโน่
	related(t, s, Query{Text: "นวดเท้า"}, "massage")    // นวด yes, เท้า no: near, not a match
	first(t, s, Query{Text: "เจล"}, "nails")            // tag
	r := first(t, s, Query{Text: "o;f"}, "massage")     // keyboard left on English
	if r.Keyboard != "นวด" {
		t.Errorf("keyboard: %q", r.Keyboard)
	}
	// No space between a known word and another: "กาแฟ" + "เย็น" must not
	// rank every coffee the same; the rest of the text counts on its own.
	cs := NewSnapshot(append(docs(),
		&Doc{ID: "hot", Title: "กาแฟร้อน ลด 10%", Shop: "ร้านอุ่น", OpensAt: time.Now().Add(-time.Hour), ClosesAt: time.Now().Add(time.Hour)},
		&Doc{ID: "iced", Title: "อเมริกาโน่เย็น 1 แถม 1", Shop: "ร้านเย็นใจ", OpensAt: time.Now().Add(-time.Hour), ClosesAt: time.Now().Add(time.Hour)}),
		[][]string{{"กาแฟ", "coffee", "อเมริกาโน่"}}, nil)
	first(t, cs, Query{Text: "กาแฟเย็นๆ"}, "iced")
	if got := cs.leftovers("กาแฟ"); got != nil {
		t.Errorf("leftovers of the word itself: %v", got)
	}
	if r := s.Search(Query{Text: "รถยนต์"}); len(r.Hits) != 0 {
		t.Errorf("unrelated text found %v", ids(r))
	}
	if r := s.Search(Query{Text: "", Category: "beauty"}); len(r.Hits) != 2 {
		t.Errorf("category filter: %v", ids(r))
	}
}

func TestSearchPersonalAndClicks(t *testing.T) {
	s := NewSnapshot(docs(), nil, map[string]map[string]int{"ลด": {"cake": 20}})
	// "ลด" is in two titles; past clicks put the cake first.
	first(t, s, Query{Text: "ลด"}, "cake")
	// Without clicks, a person who looks at beauty gets the massage first.
	s = NewSnapshot(docs(), nil, nil)
	first(t, s, Query{Text: "ลด", Personal: Personal{Categories: map[string]float64{"beauty": 1}}}, "massage")
	// Already claimed goes down.
	first(t, s, Query{Text: "ลด", Personal: Personal{Categories: map[string]float64{"beauty": 1}, Claimed: map[string]bool{"massage": true}}}, "cake")
}

func TestSearchHintAndMeaning(t *testing.T) {
	s := snap()
	hint := &Interpretation{Keywords: []string{"ผ่อนคลาย"}, Related: []string{"สปา"}, Category: "beauty"}
	first(t, s, Query{Text: "อยากผ่อนคลายหลังเลิกงาน", Hint: hint}, "massage")

	// Meaning only: no letter in common, but the vectors point the same way.
	for _, d := range s.Docs {
		d.Embedding = Unit([]float32{0, 1})
	}
	s.byID["cake"].Embedding = Unit([]float32{1, 0.1})
	related(t, s, Query{Text: "ของหวานๆ", Vector: Unit([]float32{1, 0})}, "cake") // short text, meaning only: related
}

func TestKeyboard(t *testing.T) {
	for in, want := range map[string]string{"o;f": "นวด", "dkca": "กาแฟ", "l;y'": "สวัง"} {
		if got, ok := FromEnglishKeyboard(in); !ok || got != want {
			t.Errorf("%s: %q %v", in, got, ok)
		}
	}
	if r := snap().Search(Query{Text: "coffee"}); r.Keyboard != "" || len(r.Hits) == 0 || r.Hits[0].Doc.ID != "coffee" {
		t.Errorf("an English word found as itself: %q %v", r.Keyboard, ids(r))
	}
	if _, ok := FromEnglishKeyboard("นวด"); ok {
		t.Error("Thai text needs no conversion")
	}
}

func TestParseInterpretation(t *testing.T) {
	got, err := ParseInterpretation("Sure! ```json\n{\"keywords\":[\"นวด\",\" นวด \",42],\"related\":[\"สปา\",\"" +
		"ยาวเกินไปยาวเกินไปยาวเกินไปยาวเกินไปยาวเกินไป\"],\"category\":\"DROP TABLE\",\"phase\":\"open\"}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Keywords) != 1 || got.Keywords[0] != "นวด" || len(got.Related) != 1 || got.Category != "" || got.Phase != "open" {
		t.Fatalf("%+v", got)
	}
	if _, err := ParseInterpretation("no json"); err == nil {
		t.Fatal("accepted a reply without JSON")
	}
}

func TestSearchTiersAndIntent(t *testing.T) {
	now := time.Now()
	mk := func(id, title, shop, desc string, tags ...string) *Doc {
		return &Doc{ID: id, Title: title, Shop: shop, Description: desc, Tags: tags, OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)}
	}
	docs := []*Doc{
		mk("brew", "อเมริกาโน่เย็น 1 แถม 1", "Brew Lab", ""),
		mk("popular", "ลาเต้ร้อน ลด 20%", "Big Cafe", "กาแฟสด"),
		mk("tea", "ชานมไข่มุก ลด 50%", "Tea Time", ""),
		mk("kata", "บุฟเฟ่ต์หมูกระทะ", "ลุงอ้วน", ""),
		mk("shabu", "ชาบูน้ำดำ ลด 100", "บ้านหม้อ", ""),
		mk("shabubuffet", "บุฟเฟ่ต์ชาบู ไม่อั้น", "ชาบูจัง", ""),
		mk("cheap", "ส่วนลด 30% ทั้งร้าน", "Shop", ""),
	}
	s := NewSnapshotGroups(docs, []Group{
		{Words: []string{"กาแฟ", "coffee", "ลาเต้", "อเมริกาโน่"}},
		{Words: []string{"brew lab", "บรูแล็บ"}}, // a brand alias
		{Words: []string{"ปิ้งย่าง", "หมูกระทะ", "ชาบู"}, Related: true},
		{Words: []string{"ราคาถูก", "ถูก", "ส่วนลด"}, Related: true},
		{Words: []string{"บุฟเฟ่ต์", "buffet"}},
	}, nil)

	// The brand searched comes first, however popular another shop is.
	r := first(t, s, Query{Text: "Brew Lab", Personal: Personal{Pop: map[string]float64{"popular": 100}}}, "brew")
	if r.Hits[0].Tier != 3 {
		t.Errorf("brand tier %d", r.Hits[0].Tier)
	}
	first(t, s, Query{Text: "บรูแล็บ"}, "brew") // alias, Thai spelling of the brand
	first(t, s, Query{Text: "บรู"}, "brew")     // part of the alias

	// Related words are "ที่ใกล้เคียง", not matches.
	related(t, s, Query{Text: "ปิ้งย่าง"}, "kata")
	if r := s.Search(Query{Text: "หมูกระทะ"}); len(r.Hits) == 0 || r.Hits[0].Doc.ID != "kata" {
		t.Errorf("หมูกระทะ: %v", ids(r))
	}

	// "or": either one is a full match.
	r = s.Search(Query{Text: "กาแฟหรือชานม"})
	got := map[string]bool{}
	for _, h := range r.Hits {
		got[h.Doc.ID] = true
	}
	if !got["brew"] || !got["tea"] {
		t.Errorf("or: %v", ids(r))
	}

	// "not": left out, and reported.
	r = s.Search(Query{Text: "ชาบูที่ไม่ใช่บุฟเฟ่ต์"})
	for _, h := range append(r.Hits, r.Related...) {
		if h.Doc.ID == "shabubuffet" || h.Doc.ID == "kata" {
			t.Errorf("excluded campaign shown: %s", h.Doc.ID)
		}
	}
	if len(r.Excluded) != 1 || r.Excluded[0] != "บุฟเฟ่ต์" || len(r.Hits) == 0 || r.Hits[0].Doc.ID != "shabu" {
		t.Errorf("not: excluded %v hits %v", r.Excluded, ids(r))
	}

	// A price limit can't be searched yet: taken out and reported.
	r = s.Search(Query{Text: "ชาบูไม่เกิน 500 บาท"})
	if len(r.Ignored) != 1 || len(r.Hits) == 0 || r.Hits[0].Doc.ID != "shabu" && r.Hits[0].Doc.ID != "shabubuffet" {
		t.Errorf("price: ignored %v hits %v", r.Ignored, ids(r))
	}

	// Letters typed many times count once.
	related(t, s, Query{Text: "ถูกกก"}, "cheap") // ถูก ~ ส่วนลด is a related group

	// Signs are not Thai on an English keyboard.
	if r := s.Search(Query{Text: "' OR 1=1 --"}); len(r.Hits) != 0 || r.Keyboard != "" {
		t.Errorf("signs: %v keyboard %q", ids(r), r.Keyboard)
	}
}

func TestParseQuery(t *testing.T) {
	for in, want := range map[string]parsed{
		"กาแฟหรือชา":    {alts: []string{"กาแฟ", "ชา"}},
		"coffee or tea": {alts: []string{"coffee", "tea"}},
		"ชาบูไม่เอาบุฟเฟ่ต์":   {alts: []string{"ชาบู"}, exclude: []string{"บุฟเฟ่ต์"}},
		"สปา ยกเว้น นวด":       {alts: []string{"สปา"}, exclude: []string{"นวด"}},
		"ชาบู ราคาไม่เกิน 500": {alts: []string{"ชาบู"}, ignored: []string{"ราคาไม่เกิน 500"}},
		"ชาบู 399": {alts: []string{"ชาบู 399"}},
		"no sugar": {exclude: []string{"sugar"}},
	} {
		got := parseQuery(Normalize(in))
		if strings.Join(got.alts, "|") != strings.Join(want.alts, "|") ||
			strings.Join(got.exclude, "|") != strings.Join(want.exclude, "|") ||
			strings.Join(got.ignored, "|") != strings.Join(want.ignored, "|") {
			t.Errorf("%q: %+v, want %+v", in, got, want)
		}
	}
}

func TestSqueeze(t *testing.T) {
	for in, want := range map[string]string{"ถูกกก": "ถูก", "นวดดดด": "นวด", "coffee": "coffee", "555": "555", "ฟรีๆๆ": "ฟรีๆๆ", "ค่ะะะ": "ค่ะ"} {
		if got := Normalize(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestInsideSyllable(t *testing.T) {
	for _, c := range []struct {
		s, w string
		want bool
	}{
		{"เหมาะกับคนรักหมา", "หมา", true},
		{"เหมาะกับคนออกกำลังกาย", "หมา", false},
		{"อาบน้ำหมา", "หมา", true},
		{"ไก่ทอด", "ก่", false},
		{"coffee", "fee", true},
	} {
		if got := inside(c.s, c.w); got != c.want {
			t.Errorf("inside(%q, %q) = %v, want %v", c.s, c.w, got, c.want)
		}
	}
}

// A word that only names the category ("ทำเล็บ" is beauty, so is a
// massage) finds the real thing; the rest of the category is related.
func TestCategoryWordIsRelated(t *testing.T) {
	s := NewSnapshot(docs(), nil, nil)
	r := first(t, s, Query{Text: "ทำเล็บ"}, "nails")
	for _, h := range r.Hits {
		if h.Doc.ID == "massage" {
			t.Fatalf("massage among matches for ทำเล็บ: %+v", r.Hits)
		}
	}
}

func TestSpelledAndPlus(t *testing.T) {
	now := time.Now()
	s := NewSnapshot([]*Doc{
		{ID: "brew", Title: "อเมริกาโน่เย็น", Shop: "Brew Lab", OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)},
		{ID: "shirt", Title: "เสื้อยืด ลด 50%", Shop: "Street Wear", OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)},
		{ID: "tea", Title: "ซื้อ 1 แถม 1 ชานม", Shop: "Tea", OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)},
	}, nil, nil)
	if r := first(t, s, Query{Text: "b r e w"}, "brew"); len(r.Hits) != 1 {
		t.Errorf("b r e w: want only Brew Lab, got %d matches", len(r.Hits))
	}
	first(t, s, Query{Text: "1+1"}, "tea")
}

// A brand with no campaign of its own ("สตาบัค") finds other coffee as
// related, through a related word group; never as a match.
func TestBrandWithoutCampaign(t *testing.T) {
	now := time.Now()
	mk := func(id, title, shop string) *Doc {
		return &Doc{ID: id, Title: title, Shop: shop, OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)}
	}
	s := NewSnapshotGroups([]*Doc{
		mk("coffee", "กาแฟฟรี 1 แก้ว", "บ้านกาแฟ"),
		mk("shabu", "ชาบูน้ำดำ ลด 100", "ชาบูดี"),
	}, []Group{
		{Words: []string{"สตาร์บัคส์", "สตาบัค", "starbucks", "กาแฟ", "คาเฟ่"}, Related: true},
	}, nil)
	r := related(t, s, Query{Text: "สตาบัค"}, "coffee")
	if len(r.Hits) != 0 || len(r.Related) != 1 {
		t.Errorf("สตาบัค: matches %v related %d", ids(r), len(r.Related))
	}
	// The model says what an unknown name is: what it finds is related.
	r = s.Search(Query{Text: "แบล็คแคนยอน", Guess: true, Hint: &Interpretation{Keywords: []string{"แบล็คแคนยอน"}, Related: []string{"กาแฟ"}, Category: "drink"}})
	if len(r.Hits) != 0 || len(r.Related) == 0 || r.Related[0].Doc.ID != "coffee" {
		t.Errorf("guess: matches %v related %v", ids(r), r.Related)
	}
}

func TestParseSoftAndBrowse(t *testing.T) {
	if p := parseQuery("บุฟเฟ่ต์ ไม่แพง"); len(p.soft) != 1 || len(p.alts) != 1 || p.alts[0] != "บุฟเฟ่ต์" {
		t.Errorf("soft: %+v", p)
	}
	if p := parseQuery("ถูก"); len(p.soft) != 0 || p.alts[0] != "ถูก" {
		t.Errorf("ถูก alone is searched: %+v", p)
	}
	for text, cat := range map[string]string{"กินอะไรดี": "food", "วันนี้กินไรดี": "food", "หิว": "food", "ดื่มอะไรดี": "drink", "เที่ยวไหนดี": "travel"} {
		if p := parseQuery(text); p.browse != cat {
			t.Errorf("%q: browse %q want %q", text, p.browse, cat)
		}
	}
	if p := parseQuery("กินชาบู"); p.browse != "" {
		t.Errorf("กินชาบู names a thing: %+v", p)
	}
}
