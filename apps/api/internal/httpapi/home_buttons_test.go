package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCleanButtons(t *testing.T) {
	s := &Server{}
	if set, _, msg := s.cleanButtons(nil); set || msg != "" {
		t.Fatalf("absent: want unchanged, got set=%v %q", set, msg)
	}
	if set, list, msg := s.cleanButtons(json.RawMessage("null")); !set || list != nil || msg != "" {
		t.Fatalf("null: want back to the default, got set=%v %v %q", set, list, msg)
	}
	good := `[
		{"icon":"food","target":"category","value":"food"},
		{"label":" ปีใหม่ ","icon":"gift","target":"series","value":"ปีใหม่ 2570"},
		{"label":"ใกล้ฉัน","icon":"pin","target":"series","value":"` + nearKey + `"},
		{"label":"ชาบู","icon":"","image":"https://img.example.com/a.png","target":"search","value":"ชาบู"},
		{"label":"ลด 50","icon":"ticket","target":"coupon","value":"0b9f3a6e-1c2d-4e5f-8a9b-0c1d2e3f4a5b","i18n":{"en":{"title":"50 off"}}}
	]`
	set, list, msg := s.cleanButtons(json.RawMessage(good))
	if !set || msg != "" || len(list) != 5 {
		t.Fatalf("good list: set=%v n=%d %q", set, len(list), msg)
	}
	if list[1].Label != "ปีใหม่" {
		t.Errorf("label not trimmed: %q", list[1].Label)
	}
	for _, c := range []struct{ in, want string }{
		{`[]`, "อย่างน้อย 1 ปุ่ม"},
		{`[{"icon":"food","target":"category","value":"nope"}]`, "ปุ่มที่ 1: เลือกหมวดหมู่"},
		{`[{"icon":"gift","target":"series","value":""}]`, "เลือกแคมเปญ"},
		{`[{"label":"x","icon":"gift","target":"coupon","value":"abc"}]`, "เลือกคูปอง"},
		{`[{"label":"x","icon":"gift","target":"search","value":""}]`, "ใส่คำค้นหา"},
		{`[{"label":"x","icon":"gift","target":"url","value":"https://example.com"}]`, "กดแล้วไปที่ไหน"},
		{`[{"icon":"gift","target":"search","value":"ชา"}]`, "ใส่ชื่อปุ่ม"},
		{`[{"label":"` + strings.Repeat("ก", 31) + `","icon":"gift","target":"search","value":"ชา"}]`, "ไม่เกิน 30"},
		{`[{"label":"x","icon":"gear","target":"search","value":"ชา"}]`, "ไอคอนไม่ถูกต้อง"},
		{`[{"label":"x","icon":"","target":"search","value":"ชา"}]`, "เลือกไอคอนหรือใส่รูป"},
		{`[{"label":"x","image":"http://a.b/c.png","target":"search","value":"ชา"}]`, "https://"},
	} {
		if _, _, msg := s.cleanButtons(json.RawMessage(c.in)); !strings.Contains(msg, c.want) {
			t.Errorf("%s: want %q, got %q", c.in, c.want, msg)
		}
	}
	many := "[" + strings.TrimSuffix(strings.Repeat(`{"icon":"food","target":"category","value":"food"},`, maxButtons+1), ",") + "]"
	if _, _, msg := s.cleanButtons(json.RawMessage(many)); !strings.Contains(msg, "ไม่เกิน 16") {
		t.Errorf("too many: %q", msg)
	}
}

func TestButtonsIn(t *testing.T) {
	list := []homeButton{
		{Icon: "food", Target: "category", Value: "food"},
		{Label: "ลด 50", I18n: translations{"en": {Title: "50 off"}}, Icon: "ticket", Target: "coupon", Value: "x"},
	}
	got := buttonsIn(list, "en")
	if got[0].Label != "" || got[1].Label != "50 off" || got[1].I18n != nil {
		t.Errorf("en: %+v", got)
	}
	if zh := buttonsIn(list, "zh"); zh[1].Label != "ลด 50" {
		t.Errorf("zh falls back to Thai: %+v", zh)
	}
	if list[1].Label != "ลด 50" || list[1].I18n == nil {
		t.Error("the shared feed was changed")
	}
}
