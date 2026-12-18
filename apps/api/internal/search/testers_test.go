package search

import (
	"slices"
	"testing"
	"time"
)

// What testers typed on UAT that found the wrong thing (2026-12-10).
func TestTesterWords(t *testing.T) {
	now := time.Now()
	mk := func(id, title, shop, desc, places string, tags ...string) *Doc {
		return &Doc{ID: id, Title: title, Shop: shop, Description: desc, Places: places, Tags: tags, Capacity: 10, Remaining: 10,
			OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)}
	}
	s := NewSnapshotGroups([]*Doc{
		mk("kfc", "ชุดไก่ทอด 6 ชิ้น", "เคเอฟซี (KFC)", "", "สยามพารากอน Siam Paragon"),
		mk("sf", "ป๊อปคอร์นคอมโบ ลด 30%", "เอสเอฟ ซีเนม่า (SF Cinema)", "", ""),
		mk("sixt", "เช่ารถทั่วไทยและทั่วโลก", "SIXT", "", ""),
		mk("major", "ตั๋วหนัง 2D ราคาพิเศษ", "Major Cineplex", "", ""),
		mk("kofuku", "ข้าวหน้าหมูย่าง", "KOFUKU", "grilled pork with steamed egg", ""),
		mk("spa", "นวดคอ บ่า ไหล่ ฟรี", "มือทอง", "นวดด้วยครีมสมุนไพร", ""),
		mk("homepro", "ลด 500 บาท เครื่องใช้ไฟฟ้า", "HomePro", "แอร์ ตู้เย็น ทีวี", "ไอคอนสยาม ICONSIAM"),
		mk("cafe", "แคร์ทุกแก้ว ลด 15 บาท", "Cafe", "", ""),
		mk("chef", "เชฟส์เทเบิล 5 คอร์ส", "Fine", "", "", "ดินเนอร์"),
		mk("bogo", "ซื้อ 1 แถม 1 ทุกวันพุธ", "Coffee", "", ""),
	}, []Group{
		{Words: []string{"ชา", "ชานม", "tea", "bubble tea"}},
		{Words: []string{"หนัง", "โรงหนัง", "movie", "cinema"}},
		{Words: []string{"1 แถม 1", "ซื้อ 1 แถม 1", "bogo"}},
	}, nil)
	hits := func(text string) []string {
		var out []string
		for _, h := range s.Search(Query{Text: text}).Hits {
			out = append(out, h.Doc.ID)
		}
		slices.Sort(out)
		return out
	}
	for text, want := range map[string][]string{
		"เคเอฟซี":    {"kfc"},            // not "เอสเอฟ ซีเนม่า": KFC has the word as typed
		"ชาไทย":      nil,                // not "ทั่วไทย"
		"โรงหนัง":    {"major", "sf"},    // a word of its own, not "หนัง" and "โรง"
		"bubble tea": nil,                // "tea" is not in "steamed"
		"แอร์":       {"homepro"},        // not "แคร์": in a description as typed
		"พารากอน":    {"kfc"},            // a place where it can be used
		"สยาม":       {"homepro", "kfc"}, // both places
		"iconsiam":   {"homepro"},        // a place's English name
		"bogo":       {"bogo"},           // a word, not "ินเน" (Thai keyboard) in "ดินเนอร์"
	} {
		if got := hits(text); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
	// Shops on the street: stations, districts and sub-districts (2026-12-18).
	s = NewSnapshotGroups([]*Doc{
		mk("ari", "ลาเต้ 1 แถม 1", "Ari Cafe", "", "Ari Cafe เขตพญาไท BTS อารีย์"),
		mk("lat", "ชาบูบุฟเฟต์", "Shabu", "", "Shabu เขตจตุจักร MRT ลาดพร้าว"),
		mk("kan", "ข้าวมันไก่", "Kai", "", "Kai ท่ามะกา ท่าเรือ"),
		mk("iqiyi", "รหัส VIP ดูซีรีย์", "iQIYI", "", ""),
		mk("thai", "ชาไทย ลด 10 บาท", "Cha", "", ""),
	}, []Group{{Words: []string{"กาแฟ", "ลาเต้", "coffee"}}, {Words: []string{"ชา", "ชาไทย", "tea"}}}, nil)
	for text, want := range map[string][]string{
		"อารีย์":          {"ari"},
		"bts อารีย์":      {"ari"},
		"สถานีอารีย์":     {"ari"},
		"เขตพญาไท":        {"ari"},
		"พญาไท":           {"ari"},
		"กาแฟ อารีย์":     {"ari"},
		"ลาดพร้าว":        {"lat"},
		"ท่ามะกา":         {"kan"},
		"อำเภอท่ามะกา":    {"kan"},
		"ตำบลท่าเรือ":     {"kan"},
		"bts สถานีอารีย์": {"ari"},
		"ท่าเรือ":         {"kan"},
		"ชาไทย":           {"thai"}, // not "พญาไท"
	} {
		if got := hits(text); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
		if fix, ok := s.Correct(text); ok {
			t.Errorf("%q corrected to %q", text, fix)
		}
	}
	// A place name is a real word: not corrected into another one.
	if fix, ok := s.Correct("สยาม"); ok {
		t.Errorf("สยาม corrected to %q", fix)
	}
}
