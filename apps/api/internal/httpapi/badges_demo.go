package httpapi

// Made-up shops for showing the badges page before real shops have numbers.
// Nothing is stored, so no report counts them; the rules are the real ones.

import (
	"fmt"
	"time"
)

type demoBadgeShop struct {
	name, category, area                string
	ever, last, this, days90, back, age int    // people; age in days
	hot                                 string // a coupon taken fast today
}

const (
	demoAri    = "ย่านอารีย์ กรุงเทพมหานคร"
	demoNimman = "ย่านนิมมาน เชียงใหม่"
)

var demoBadgeShops = []demoBadgeShop{
	{"บ้านกาแฟริมคลอง", "drink", demoAri, 12480, 940, 810, 2600, 910, 900, ""},
	{"ชาเย็นยามบ่าย", "drink", demoAri, 3260, 612, 540, 1490, 390, 420, "ชาไทยแก้วที่สองครึ่งราคา"},
	{"คั่วเข้มหลังวัง", "drink", demoAri, 1130, 288, 251, 720, 252, 300, ""},
	{"ลาเต้หน้าต่างฟ้า", "drink", demoAri, 760, 171, 160, 450, 98, 210, ""},
	{"น้ำผลไม้สวนหลังบ้าน", "drink", demoAri, 512, 122, 97, 330, 61, 180, ""},
	{"มัทฉะตรอกสาม", "drink", demoNimman, 236, 88, 75, 205, 74, 95, ""},
	{"โกโก้กลางซอย", "drink", demoNimman, 143, 61, 44, 143, 20, 80, ""},
	{"เอสเปรสโซหัวมุม", "drink", "", 97, 34, 28, 97, 12, 70, ""},
	{"ชานมเดินเล่น", "drink", "", 64, 22, 30, 64, 9, 60, ""},
	{"สมูทตี้ท้ายตลาด", "drink", "", 18, 0, 18, 18, 1, 12, ""},
	{"ใบไม้สปา", "beauty", demoAri, 1890, 233, 214, 640, 268, 640, ""},
	{"คลินิกผิวใสบ้านสวน", "beauty", demoAri, 874, 196, 143, 470, 88, 360, ""},
	{"นวดไทยเรือนไม้", "beauty", demoAri, 655, 104, 92, 300, 120, 330, ""},
	{"ทำเล็บสีลูกกวาด", "beauty", demoAri, 318, 75, 81, 220, 45, 150, "ทาสีเจล ลด 100 บาท"},
	{"ซาลอนกระจกเงา", "beauty", demoAri, 129, 41, 37, 118, 22, 110, ""},
	{"คลินิกทันตกรรมยิ้มสดใส", "beauty", "", 88, 25, 21, 74, 5, 100, ""},
	{"ออนเซ็นไอหมอก", "beauty", demoNimman, 71, 19, 24, 60, 20, 75, ""},
	{"ร้านแว่นตาคมชัด", "beauty", "", 45, 11, 16, 41, 2, 65, ""},
	{"บาร์เบอร์ปลายถนน", "beauty", "", 33, 0, 33, 33, 0, 21, ""},
	{"โยคะลมหายใจ", "beauty", "", 9, 0, 9, 9, 0, 5, ""},
	{"ข้าวซอยบ้านยาย", "food", demoNimman, 1420, 310, 288, 830, 215, 500, ""},
	{"ชาบูหม้อเดียว", "food", "", 402, 96, 84, 260, 41, 200, ""},
	{"โรงแรมริมน้ำพักใจ", "travel", "", 57, 14, 12, 40, 3, 190, ""},
	{"โฮสเทลดาวเหนือ", "travel", demoNimman, 0, 0, 0, 0, 0, 3, ""},
}

func demoBadges(now time.Time) badgeView {
	_, m1 := badgeMonth(now)
	v := badgeView{At: now, Month: m1.AddDate(0, -1, 0).Format("2006-01"), NeedShop: badgeGroupMin, Demo: true}
	v.Groups = categoryGroups()
	for _, area := range []string{demoAri, demoNimman} {
		v.Groups = append(v.Groups, newBadgeGroup("area", "", area))
	}
	coupons := []badgeCoupon{}
	for i, d := range demoBadgeShops {
		id := fmt.Sprintf("demo-%d", i)
		v.Shops = append(v.Shops, badgeShop{ID: id, Name: d.name, Category: d.category, Ever: d.ever, LastMonth: d.last, ThisMonth: d.this,
			Days90: d.days90, Back90: d.back, created: now.AddDate(0, 0, -d.age), open: true})
		for _, g := range v.Groups {
			if g.ID == d.category && g.Kind == "category" || g.Name == d.area {
				g.member[id], g.people[id] = true, d.last
			}
		}
		if d.hot != "" {
			coupons = append(coupons, badgeCoupon{shop: id, title: d.hot, opens: now.AddDate(0, 0, -20), lastDay: 96, before7: 140})
		}
	}
	giveBadges(now, v.Shops, v.Groups, coupons)
	return v
}
