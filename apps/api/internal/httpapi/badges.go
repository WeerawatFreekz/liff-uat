package httpapi

// Badges a shop earns from its numbers; none can be bought. Admin sees
// who has which and why; customers see them on coupons and shops (badges_app.go).
//
// People = real uses only, each person once per shop (0056_badges.sql). Sample
// and Private shops get no badge and are not counted in a ranking.

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	badgeGroupMin  = 10 // shops in a category or an area before it is ranked
	badgeRankMin   = 30 // people in the month, to be ranked
	badgeAreaTop   = 3
	badgeLoveMin   = 50 // people in 90 days
	badgeLovePct   = 30 // of them came back
	badgeHotMin    = 20 // claims in 24 hours
	badgeHotTimes  = 2  // more than this many times a usual day
	badgeHotOpen   = 3  // days open before there is a usual day
	badgeNewDays   = 30
	badgePeopleMax = 10_000 // from here "9,999+"
)

// The kinds in the order that decides which one shows where there is room for
// one. A Secret Coupon goes before them all, but that is set on the coupon.
const (
	badgeTop    = "top"    // most people in its category last month
	badgeHot    = "hot"    // a coupon is taken much faster than usual
	badgeArea   = "area"   // top 3 of an area last month
	badgeLove   = "love"   // customers come back
	badgePeople = "people" // 100+, 500+, 1,000+ ...
	badgeNew    = "new"
)

type badgeRow struct {
	Kind string `json:"kind"`
	Got  bool   `json:"got"`
	Note string `json:"note"` // why it has it, or what is missing
}

type badgeShop struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Out       string     `json:"out"`      // sample | private: takes no part; "" = does
	Category  string     `json:"category"` // the shop's, else the one most of its coupons are in
	Ever      int        `json:"ever"`
	LastMonth int        `json:"lastMonth"`
	ThisMonth int        `json:"thisMonth"`
	Days90    int        `json:"days90"`
	Back90    int        `json:"back90"`
	Badges    []badgeRow `json:"badges"`
	Front     string     `json:"front"` // the one that shows where there is room for one
	Used      string     `json:"used"`  // "500+": what its badge for people says; "" = under 100

	tags    []badgeTag // those it has, for customers
	created time.Time
	open    bool // has a coupon to claim now
}

// badgeGroup is a category or an area, and whether it can be ranked.
type badgeGroup struct {
	Kind  string   `json:"kind"` // category | area
	ID    string   `json:"id"`   // the category's key; areas: ""
	Name  string   `json:"name"`
	Shops int      `json:"shops"`
	Got   []string `json:"got"` // the shops that got the badge

	short  string         // for customers: the category's key, an area's own name
	people map[string]int // by shop, last month
	member map[string]bool
}

type badgeCoupon struct {
	id, shop, title  string
	opens            time.Time
	lastDay, before7 int
}

type badgeView struct {
	At       time.Time    `json:"at"`
	Month    string       `json:"month"` // 2026-11: the month the rankings are of
	NeedShop int          `json:"needShops"`
	Demo     bool         `json:"demo"` // the sample shops among themselves
	Shops    []badgeShop  `json:"shops"`
	Groups   []badgeGroup `json:"groups"`

	hot map[string]bool // coupons taken much faster than usual
}

// peopleStep: the number on the badge; 0 = none yet.
func peopleStep(n int) int {
	switch {
	case n < 100:
		return 0
	case n < 500:
		return 100
	case n < 1000:
		return 500
	}
	return min(n, badgePeopleMax) / 1000 * 1000
}

func peopleLabel(step int) string {
	if step >= badgePeopleMax {
		return "9,999+"
	}
	return commas(step) + "+"
}

// winners: the shops of a group in the first top places. Equal numbers share a
// place. None when the group is too small.
func (g *badgeGroup) winners(top int) map[string]int {
	out := map[string]int{}
	if g.Shops < badgeGroupMin {
		return out
	}
	for id, n := range g.people {
		place := 1
		for _, m := range g.people {
			if m > n {
				place++
			}
		}
		if n >= badgeRankMin && place <= top {
			out[id] = place
		}
	}
	return out
}

// isHot: taken much faster than on a usual day, by the days it was open.
func (c badgeCoupon) isHot(now time.Time) bool {
	open := now.Sub(c.opens).Hours() / 24
	if open < badgeHotOpen || c.lastDay < badgeHotMin {
		return false
	}
	return float64(c.lastDay) > badgeHotTimes*float64(c.before7)/min(open-1, 7)
}

// giveBadges applies the rules (pure, for tests). It fills Badges and Front of
// every shop, and Shops and Got of every group.
func giveBadges(now time.Time, shops []badgeShop, groups []badgeGroup, coupons []badgeCoupon) {
	in, name := map[string]bool{}, map[string]string{}
	for _, s := range shops {
		in[s.ID], name[s.ID] = s.Out == "", s.Name
	}
	places := make([]map[string]int, len(groups))
	for i := range groups {
		g := &groups[i]
		for id := range g.member {
			if !in[id] {
				delete(g.member, id)
			}
		}
		for id := range g.people {
			if !g.member[id] {
				delete(g.people, id)
			}
		}
		g.Shops, g.Got = len(g.member), []string{}
		top := 1
		if g.Kind == "area" {
			top = badgeAreaTop
		}
		places[i] = g.winners(top)
		for id := range places[i] {
			g.Got = append(g.Got, name[id])
		}
		sort.Strings(g.Got)
	}
	hot := map[string][]string{}
	for _, c := range coupons {
		if c.isHot(now) {
			hot[c.shop] = append(hot[c.shop], c.title)
		}
	}

	for i := range shops {
		s := &shops[i]
		s.Badges, s.Front, s.tags = []badgeRow{}, "", nil
		if s.Out != "" {
			continue
		}
		add := func(kind string, got bool, note string) {
			s.Badges = append(s.Badges, badgeRow{kind, got, note})
			if got && s.Front == "" {
				s.Front = kind
			}
			if got {
				s.tags = append(s.tags, badgeTag{Kind: kind})
			}
		}
		tag := func() *badgeTag { return &s.tags[len(s.tags)-1] } // the one just given
		// Ranked places: its category, then its areas.
		rank := func(kind, badge, none string) {
			won, notes, names := []string{}, []string{}, []string{}
			for j, g := range groups {
				if g.Kind != kind || !g.member[s.ID] {
					continue
				}
				switch place := places[j][s.ID]; {
				case place > 0:
					won = append(won, fmt.Sprintf("อันดับ %d ของ%s จาก %d ร้าน", place, g.Name, g.Shops))
					names = append(names, g.short)
				case g.Shops < badgeGroupMin:
					notes = append(notes, fmt.Sprintf("%s มี %d ร้าน ต้องมี %d ร้านจึงจัดอันดับ", g.Name, g.Shops, badgeGroupMin))
				case g.people[s.ID] < badgeRankMin:
					notes = append(notes, fmt.Sprintf("%s เดือนก่อนมี %d คน ต้องมี %d คน", g.Name, g.people[s.ID], badgeRankMin))
				default:
					notes = append(notes, fmt.Sprintf("%s เดือนก่อนมี %d คน ร้านอื่นมากกว่า", g.Name, g.people[s.ID]))
				}
			}
			switch {
			case len(won) > 0:
				add(badge, true, strings.Join(won, ", "))
				tag().Names = names
			case len(notes) > 0:
				add(badge, false, strings.Join(notes, ", "))
			default:
				add(badge, false, none)
			}
		}
		rank("category", badgeTop, "ร้านยังไม่มีหมวด หรืออยู่หมวดอื่นๆ ซึ่งไม่จัดอันดับ")
		if h := hot[s.ID]; len(h) > 0 {
			add(badgeHot, true, "ติดที่คูปอง: "+strings.Join(h, ", "))
		} else {
			add(badgeHot, false, fmt.Sprintf("ยังไม่มีคูปองที่คนรับใน 24 ชม. เกิน %d เท่าของปกติและถึง %d คน", badgeHotTimes, badgeHotMin))
		}
		rank("area", badgeArea, "ไม่มีสาขาที่เปิดอยู่ในย่านที่ตั้งไว้")
		pct := 0
		if s.Days90 > 0 {
			pct = s.Back90 * 100 / s.Days90
		}
		note := fmt.Sprintf("ใน 90 วัน กลับมา %s จาก %s คน (%d%%)", commas(s.Back90), commas(s.Days90), pct)
		loved := s.Days90 >= badgeLoveMin && s.Back90*100 >= s.Days90*badgeLovePct
		if !loved {
			note += fmt.Sprintf(" ต้องมี %d คนและกลับมา %d%%", badgeLoveMin, badgeLovePct)
		}
		add(badgeLove, loved, note)
		if loved {
			tag().N = pct
		}
		if step := peopleStep(s.Ever); step > 0 {
			s.Used = peopleLabel(step)
			add(badgePeople, true, "ใช้ "+s.Used+" จากคนใช้จริง "+commas(s.Ever)+" คน")
			tag().N = step
		} else {
			add(badgePeople, false, fmt.Sprintf("มี %d คน ขาดอีก %d คนถึง 100+", s.Ever, 100-s.Ever))
		}
		last := s.created.AddDate(0, 0, badgeNewDays)
		switch {
		case !now.Before(last):
			add(badgeNew, false, fmt.Sprintf("เข้าร่วมเกิน %d วันแล้ว", badgeNewDays))
		case !s.open:
			add(badgeNew, false, "ยังไม่มีคูปองที่เปิดให้รับ")
		default:
			add(badgeNew, true, fmt.Sprintf("เหลืออีก %d วัน", int(math.Ceil(last.Sub(now).Hours()/24))))
		}
	}
}

// badgeCategories: ranked ones, as the forms name them. "other" is no kind of
// shop, so nobody is first in it.
var badgeCategories = [][2]string{
	{"food", "หมวดอาหาร"}, {"drink", "หมวดเครื่องดื่ม / คาเฟ่"}, {"dessert", "หมวดขนม / เบเกอรี่"}, {"beauty", "หมวดความงาม / สปา"},
	{"fashion", "หมวดแฟชั่น"}, {"travel", "หมวดท่องเที่ยว / ที่พัก"}, {"lifestyle", "หมวดไลฟ์สไตล์ / บันเทิง"},
}

func newBadgeGroup(kind, id, name, short string) badgeGroup {
	return badgeGroup{Kind: kind, ID: id, Name: name, short: short, people: map[string]int{}, member: map[string]bool{}}
}

func categoryGroups() []badgeGroup {
	out := []badgeGroup{}
	for _, c := range badgeCategories {
		out = append(out, newBadgeGroup("category", c[0], c[1], c[0]))
	}
	return out
}

// badgeMonth: last month, from its first moment up to this month's (Thai days).
func badgeMonth(now time.Time) (from, to time.Time) {
	y, m, _ := now.In(thaiTime).Date()
	to = time.Date(y, m, 1, 0, 0, 0, 0, thaiTime)
	return to.AddDate(0, -1, 0), to
}

// loadBadges: real shops, or with sample only the sample shops, among themselves.
func loadBadges(ctx context.Context, db querier, now time.Time, sample bool) (badgeView, error) {
	m0, m1 := badgeMonth(now)
	v := badgeView{At: now, Month: m0.Format("2006-01"), NeedShop: badgeGroupMin, Demo: sample}

	rows, err := db.Query(ctx, `
		SELECT w.id::text, w.name, CASE WHEN w.slug LIKE $4 AND NOT $5 THEN 'sample' WHEN w.private THEN 'private' ELSE '' END,
		       COALESCE(NULLIF(w.category, ''), (SELECT mode() WITHIN GROUP (ORDER BY c.category) FROM campaigns c
		                WHERE c.workspace_id = w.id AND c.category <> ''), ''),
		       COALESCE(p.ever, 0), COALESCE(p.month, 0), COALESCE(p.since, 0), COALESCE(p.days90, 0), COALESCE(p.back90, 0), w.created_at,
		       EXISTS (SELECT 1 FROM campaigns c WHERE c.workspace_id = w.id AND c.status = 'open' AND c.opens_at <= $3 AND c.closes_at > $3)
		FROM workspaces w LEFT JOIN badge_people($1, $2, $3) p ON p.workspace_id = w.id
		WHERE w.slug LIKE $4 OR NOT $5
		ORDER BY COALESCE(p.ever, 0) DESC, w.name`, m0, m1, now, demoSlugPrefix+"%", sample)
	if err != nil {
		return v, err
	}
	v.Shops, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (badgeShop, error) {
		var s badgeShop
		return s, r.Scan(&s.ID, &s.Name, &s.Out, &s.Category, &s.Ever, &s.LastMonth, &s.ThisMonth, &s.Days90, &s.Back90, &s.created, &s.open)
	})
	if err != nil {
		return v, err
	}

	v.Groups = categoryGroups()
	for _, g := range v.Groups {
		for _, s := range v.Shops {
			if s.Category == g.ID {
				g.member[s.ID], g.people[s.ID] = true, s.LastMonth
			}
		}
	}
	rows, err = db.Query(ctx, `
		SELECT DISTINCT a.name, a.province, a.id::text, b.workspace_id::text, COALESCE(n.people, 0)
		FROM areas a JOIN places p ON p.area_id = a.id JOIN branches b ON b.place_id = p.id AND b.paused_at IS NULL
		LEFT JOIN badge_area_people($1, $2) n ON n.area_id = a.id AND n.workspace_id = b.workspace_id
		ORDER BY 1, 2, 3`, m0, m1)
	if err != nil {
		return v, err
	}
	var area, province, id, shop, last string
	var n int
	if _, err = pgx.ForEachRow(rows, []any{&area, &province, &id, &shop, &n}, func() error {
		if id != last {
			last = id
			short := strings.TrimPrefix(area, "ย่าน")
			v.Groups = append(v.Groups, newBadgeGroup("area", "", "ย่าน"+short+" "+province, short))
		}
		g := v.Groups[len(v.Groups)-1]
		g.member[shop], g.people[shop] = true, n
		return nil
	}); err != nil {
		return v, err
	}

	rows, err = db.Query(ctx, `
		SELECT c.id::text, c.workspace_id::text, c.title, c.opens_at, n.last_day, n.week_before
		FROM badge_claims($1) n JOIN campaigns c ON c.id = n.campaign_id
		WHERE c.status = 'open' AND c.closes_at > $1 ORDER BY n.last_day DESC, c.title`, now)
	if err != nil {
		return v, err
	}
	coupons, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (badgeCoupon, error) {
		var c badgeCoupon
		return c, r.Scan(&c.id, &c.shop, &c.title, &c.opens, &c.lastDay, &c.before7)
	})
	if err != nil {
		return v, err
	}
	giveBadges(now, v.Shops, v.Groups, coupons)
	v.hot = map[string]bool{}
	for _, c := range coupons {
		if c.isHot(now) {
			v.hot[c.id] = true
		}
	}
	// An area with no shop that takes part says nothing.
	v.Groups = slices.DeleteFunc(v.Groups, func(g badgeGroup) bool { return g.Kind == "area" && g.Shops == 0 })
	return v, nil
}

// GET /v1/admin/shops/badges[?demo=1] — who has which badge now, and what the
// others lack; demo: the sample shops instead.
func (s *Server) adminBadges(w http.ResponseWriter, r *http.Request) {
	v, err := loadBadges(r.Context(), s.DB, time.Now(), r.URL.Query().Get("demo") == "1")
	if err != nil {
		s.internal(w, "badges", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
