package search

import (
	"testing"
	"time"
)

func TestCorrectTypos(t *testing.T) {
	now := time.Now()
	mk := func(id, title, shop string, tags ...string) *Doc {
		return &Doc{ID: id, Title: title, Shop: shop, Tags: tags, OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)}
	}
	s := NewSnapshot([]*Doc{
		mk("coffee", "อเมริกาโน่เย็น ซื้อ 1 แถม 1", "Brew Lab"),
		mk("massage", "นวดคอ บ่า ไหล่ 30 นาที", "มือทอง"),
		mk("gym", "ทดลองเข้าฟิตเนสฟรี 7 วัน", "Iron Gym"),
		mk("kata", "บุฟเฟ่ต์หมูกระทะ มา 4 จ่าย 3", "ลุงอ้วน"),
		mk("cake", "เค้กช็อกโกแลต ลด 20%", "Sweet Moment"),
		mk("shabu", "ชาบูน้ำดำ ลด 100", "บ้านหม้อ"),
		{ID: "dog", Title: "อาบน้ำตัดขน ลด 30%", Shop: "Happy Paws", Description: "ดูแลน้องหมาอย่างอ่อนโยน", // "หมา" is a real word here
			OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)},
		mk("iron", "Iron Gym ทดลองฟรี", "Iron Gym"),
		mk("kids", "บัตรเข้าเล่น เด็กเข้าฟรี", "Fun Park"), // "เดท" must not become "เด็" of "เด็ก"
		mk("hot", "กาแฟร้อนหอมกรุ่น", "Warm"),              // holds "ร้อน": "ไอรอน" must not become a piece of it
		{ID: "shirt", Title: "เสื้อยืด", Shop: "Street", Description: "สีสันสดใส", // holds "นสด" by chance
			OpensAt: now.Add(-time.Hour), ClosesAt: now.Add(time.Hour)},
	}, [][]string{{"กาแฟ", "coffee", "อเมริกาโน่"}, {"นวด", "สปา", "massage"}, {"ฟิตเนส", "ยิม", "gym"}}, nil)

	for typed, want := range map[string]string{
		"กาปฟ":     "กาแฟ",     // แ -> ป, the key next to it
		"หาปฟ":     "กาแฟ",     // two keys off
		"ชาบุ":     "ชาบู",     // the vowel stays with its letter
		"นสด":      "นวด",      // ว -> ส
		"ฟิตเนด":   "ฟิตเนส",   // ส -> ด
		"หมูกระทพ": "หมูกระทะ", // part of a title
	} {
		got, ok := s.Correct(typed)
		if !ok || got != want {
			t.Errorf("Correct(%q) = %q, %v; want %q", typed, got, ok, want)
		}
	}
	for _, fine := range []string{"กาแฟ", "นวด", "หมูกระทะ", "coffee", "o;f", "รถยนต์", "ประกันรถยนต์", "อยากผ่อนคลายหลังเลิกงาน", "หมา", "ไอรอน", "เดท"} {
		if got, ok := s.Correct(fine); ok {
			t.Errorf("Correct(%q) changed it to %q", fine, got)
		}
	}
	if got, _ := s.Correct("เค้ด"); got != "เค้ก" {
		t.Errorf("Correct(เค้ด) = %q", got)
	}
}
