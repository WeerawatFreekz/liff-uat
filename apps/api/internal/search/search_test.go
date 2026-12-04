package search

import (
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

func TestSearchBasics(t *testing.T) {
	s := snap()
	first(t, s, Query{Text: "นวด"}, "massage")
	first(t, s, Query{Text: "  สตาร์บัคส์ "}, "coffee") // shop name, spaces
	first(t, s, Query{Text: "สตาบัค"}, "coffee")        // typo
	first(t, s, Query{Text: "MASSAGE"}, "massage")      // English synonym, any case
	first(t, s, Query{Text: "กาแฟ"}, "coffee")          // synonym of อเมริกาโน่
	first(t, s, Query{Text: "นวดเท้า"}, "massage")      // a word inside the text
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
	first(t, s, Query{Text: "ของหวานๆ", Vector: Unit([]float32{1, 0})}, "cake")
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
