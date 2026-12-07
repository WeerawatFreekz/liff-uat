package httpapi

import (
	"slices"
	"testing"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/search"
)

func TestMissedWords(t *testing.T) {
	coupons := []*shopCoupon{
		{ID: "shabu", Searchable: true, Tags: []string{"หม้อไฟ"}},
		{ID: "grill", Searchable: true},
		{ID: "ended", Tags: []string{"ซูชิ"}},
	}
	words := []searchedWord{
		{word: "ชาบู", searches: 9, places: map[string]place{"shabu": {Pos: 2}}},
		{word: "หม้อไฟ", searches: 8},
		{word: "นวด", searches: 7, zero: 1},
		{word: "บุฟเฟ่ต์", searches: 6, zero: 6, places: map[string]place{"shabu": {Pos: 3, Related: true}, "grill": {Pos: 1, Related: true}}},
		{word: "เนื้อ", searches: 5, near: map[string]bool{"grill": true}},
		{word: "ซูชิ", searches: 4},
		{word: "อยากกินอะไรอร่อยแถวสยามกับเพื่อนหลายคน", searches: 3},
	}
	for i := range words {
		words[i].means = words[i].word
	}
	words = append(words, searchedWord{word: "นสด", means: "นวด", searches: 2}, searchedWord{word: "ชาบุ", means: "ชาบู", searches: 2})
	got := missedWords(coupons, words)
	want := []missedWord{{"บุฟเฟ่ต์", 6, true, "grill"}, {"เนื้อ", 5, false, "grill"}, {"นวด", 9, false, ""}, {"ซูชิ", 4, false, ""}}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %v, want %v", i, got[i], want[i])
		}
	}
	if got := missedWords(coupons[2:], words); len(got) != 0 {
		t.Errorf("no coupon in the search: got %v", got)
	}
}

func TestRunSearchWithTag(t *testing.T) {
	none := func(string, bool) *search.Interpretation { return nil }
	noVec := func(string) []float32 { return nil }
	snap := search.NewSnapshot([]*search.Doc{{ID: "a", Title: "ชาบูพรีเมียม"}, {ID: "b", Title: "ตัดผมชาย"}}, nil, nil)
	q := search.Query{Text: "บุฟเฟ่ต์เนื้อ"}
	res, _, _ := runSearch(snap, q, none, noVec)
	if p := places(res)["a"]; p.Pos != 0 {
		t.Fatalf("before: %v", p)
	}
	res, _, _ = runSearch(snap.WithTags("a", []string{"บุฟเฟ่ต์เนื้อ"}), q, none, noVec)
	if p := places(res)["a"]; p != (place{Pos: 1}) {
		t.Fatalf("with the word: %v", p)
	}
	res, _, _ = runSearch(snap, q, none, noVec)
	if len(res.Hits) != 0 || len(snap.Doc("a").Tags) != 0 {
		t.Fatal("trying a word changed the shared snapshot")
	}
}

func TestWantedCoupons(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, thaiTime)
	old := now.AddDate(0, 0, -20)
	var got []string
	for _, w := range wantedCoupons([]searchedWord{
		{word: "ชาบู", means: "ชาบู", searches: 50, last: now, found: true},
		{word: "ตัดแว่น", means: "ตัดแว่น", searches: 4, zero: 4, last: old},
		{word: "ตักแว่น", means: "ตัดแว่น", searches: 3, zero: 3, last: now},
		{word: "ปวดหลัง", means: "ปวดหลัง", searches: 9, last: old}, // found by meaning, since forgotten
		{word: "เลิกขายแล้ว", means: "เลิกขายแล้ว", searches: 6, last: now},
		{word: "กาแฟแบรนด์ดัง", means: "กาแฟแบรนด์ดัง", searches: 5, last: now, found: true, brands: []string{"แบรนด์ดัง"}},
		{word: "50%", means: "50%", searches: 8, zero: 8, last: now},
	}, now) {
		got = append(got, w.Word)
		if w.Word == "ตัดแว่น" && (w.Searches != 7 || w.Last != "2026-12-07") {
			t.Errorf("typo not merged: %+v", w)
		}
	}
	if want := []string{"ตัดแว่น", "เลิกขายแล้ว", "กาแฟแบรนด์ดัง"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
