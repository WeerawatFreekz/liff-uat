package httpapi

import (
	"testing"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/apptexts"
)

func TestReadTexts(t *testing.T) {
	row := func(thai, en, zh string) apptexts.Row {
		r := apptexts.Row{Sheet: "s", Line: 2, Thai: thai, New: map[string]string{}}
		if en != "" {
			r.New["en"] = en
		}
		if zh != "" {
			r.New["zh"] = zh
		}
		return r
	}
	now := apptexts.Changes{"en": {"ปิด": "Shut"}}
	rep, set := readTexts([]apptexts.Row{
		row("ปิด", "Close", "关"),                 // back to ours, and a new one
		row("ปิด", "Dismiss", ""),                // another for the same
		row("ยกเลิก", "Cancel", ""),              // as it is
		row("เหลือ {n} ครั้ง", "left", ""),       // without its variable
		row("ไม่มีข้อความนี้", "x", ""),          // not ours
		row("บันทึก", "Save everything now", ""), // long for a button
		{Sheet: "s", Line: 8, Thai: "ตั้งค่า", New: map[string]string{"th": "การตั้งค่า"}},
		{Sheet: "s", Line: 9, Thai: "ปิด", Comment: "?"},
	}, now)
	bad, long := 0, 0
	for _, c := range rep.Changes {
		if c.Error != "" {
			bad++
		}
		if c.Long {
			long++
		}
	}
	if rep.Ready != 4 || rep.Same != 1 || bad != 3 || long != 1 || len(rep.Comments) != 1 {
		t.Errorf("%+v", rep)
	}
	if set["en"]["ปิด"] != "Close" || set["zh"]["ปิด"] != "关" || len(set["en"]) != 2 || len(set["zh"]) != 1 || set["th"]["ตั้งค่า"] != "การตั้งค่า" {
		t.Errorf("%v", set)
	}
}
