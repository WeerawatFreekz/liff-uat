package reports

import (
	"context"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Result is a report's numbers for one period.
type Result struct {
	Spec   Spec
	Every  string
	Period Period

	Totals Counts
	Prev   *Counts // the period before, when Spec.Compare
	Opens  int     // app opens, when Spec.Opens

	Group []Row // when Spec.GroupBy is set, largest first (days in order)
	More  int   // rows left out of Group (beyond Spec.Top)

	Words []Word     // when Spec.Searches
	Watch []Watching // when Spec.Watch
}

// Counts for one row. Views and Claims are -1 where they cannot be split that
// way: a coupon page view or a claim has no branch or province.
type Counts struct{ Views, Claims, Used int }

func (c Counts) Rate() (int, bool) {
	if c.Claims <= 0 {
		return 0, false
	}
	return c.Used * 100 / c.Claims, true
}

type Row struct {
	Label, Sub string
	Counts
}

type Word struct {
	Text string
	N    int
}

type Watching struct {
	Title, Shop string
	ClosesAt    time.Time
	Left, Cap   int
	Closing     bool // closes within 7 days
}

type campaign struct {
	id, title, shopID, shop, category, status string
	closesAt                                  time.Time
	capacity, granted                         int
}

var sourceNames = map[string]string{
	"banner": "แบนเนอร์หน้าแรก", "shelf": "ชั้นวางหน้าแรก", "search": "ค้นหา",
	"near": "ใกล้ฉัน", "shop": "หน้าร้าน", "link": "ลิงก์ใน LINE", "": "ไม่ทราบที่มา",
}

var categoryNames = map[string]string{
	"": "ไม่ระบุหมวด", "food": "อาหาร", "drink": "เครื่องดื่ม / คาเฟ่", "dessert": "ขนม / เบเกอรี่",
	"beauty": "ความงาม / สปา", "fashion": "แฟชั่น", "travel": "ท่องเที่ยว / ที่พัก",
	"lifestyle": "ไลฟ์สไตล์ / บันเทิง", "other": "อื่นๆ",
}

func SourceName(s string) string { return sourceNames[s] }

func CategoryName(c string) string {
	if n, ok := categoryNames[c]; ok {
		return n
	}
	return c
}

func loadCampaigns(ctx context.Context, db *pgxpool.Pool) (map[string]campaign, error) {
	rows, err := db.Query(ctx, `
		SELECT c.id::text, c.title, w.id::text, w.name, c.category, c.status, c.closes_at, c.capacity, c.granted_count
		FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id`)
	if err != nil {
		return nil, err
	}
	out := map[string]campaign{}
	var c campaign
	_, err = pgx.ForEachRow(rows, []any{&c.id, &c.title, &c.shopID, &c.shop, &c.category, &c.status, &c.closesAt, &c.capacity, &c.granted}, func() error {
		out[c.id] = c
		return nil
	})
	return out, err
}

func (s *Spec) wants(c campaign, ok bool) bool {
	if !ok {
		// A campaign that cannot be read (a draft): only in reports of everything.
		return len(s.Shops) == 0 && len(s.Campaigns) == 0 && len(s.Categories) == 0
	}
	return (len(s.Shops) == 0 || slices.Contains(s.Shops, c.shopID)) &&
		(len(s.Campaigns) == 0 || slices.Contains(s.Campaigns, c.id)) &&
		(len(s.Categories) == 0 || slices.Contains(s.Categories, c.category))
}

func (s *Spec) wantsSource(src string) bool {
	return len(s.Sources) == 0 || slices.Contains(s.Sources, src)
}

type groupKey struct{ key, label, sub string }

// Build counts a report for period p.
func Build(ctx context.Context, db *pgxpool.Pool, spec Spec, every string, p Period) (*Result, error) {
	camps, err := loadCampaigns(ctx, db)
	if err != nil {
		return nil, err
	}
	branches := map[string][2]string{} // id: name, shop
	if spec.GroupBy == "branch" {
		rows, err := db.Query(ctx, `SELECT b.id::text, b.name, w.name FROM branches b JOIN workspaces w ON w.id = b.workspace_id`)
		if err != nil {
			return nil, err
		}
		var id, name, shop string
		if _, err := pgx.ForEachRow(rows, []any{&id, &name, &shop}, func() error {
			branches[id] = [2]string{name, shop}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	res := &Result{Spec: spec, Every: every, Period: p}

	// groupOf says which row a count belongs to. branch and province exist
	// for used coupons only.
	groupOf := func(day time.Time, cid, src string, branch *string, province string) (groupKey, bool) {
		c, ok := camps[cid]
		switch spec.GroupBy {
		case "shop":
			if !ok {
				return groupKey{"?", "ร้านที่ไม่ได้เผยแพร่", ""}, true
			}
			return groupKey{c.shopID, c.shop, ""}, true
		case "campaign":
			if !ok {
				return groupKey{"?", "คูปองที่ไม่ได้เผยแพร่", ""}, true
			}
			return groupKey{c.id, c.title, c.shop}, true
		case "category":
			return groupKey{c.category, CategoryName(c.category), ""}, true
		case "source":
			return groupKey{src, SourceName(src), ""}, true
		case "day":
			d := day.Format("2006-01-02")
			return groupKey{d, ThaiDate(day), ""}, true
		case "branch":
			if branch == nil {
				return groupKey{"-", "ไม่ระบุสาขา", ""}, true
			}
			b := branches[*branch]
			return groupKey{*branch, b[0], b[1]}, true
		case "province":
			if province == "" {
				return groupKey{"-", "ไม่ระบุจังหวัด", ""}, true
			}
			return groupKey{province, province, ""}, true
		}
		return groupKey{}, false
	}
	usedOnly := spec.GroupBy == "branch" || spec.GroupBy == "province"
	groups := map[string]*Row{}
	add := func(k groupKey, views, claims, used int) {
		r := groups[k.key]
		if r == nil {
			r = &Row{Label: k.label, Sub: k.sub}
			if usedOnly {
				r.Views, r.Claims = -1, -1
			}
			groups[k.key] = r
		}
		if !usedOnly {
			r.Views += views
			r.Claims += claims
		}
		r.Used += used
	}

	count := func(p Period, group bool) (Counts, error) {
		var t Counts
		rows, err := db.Query(ctx, `SELECT day, campaign_id::text, source, branch_id::text, province, granted, used FROM report_claims($1, $2)`, p.From, p.To)
		if err != nil {
			return t, err
		}
		var (
			day            time.Time
			cid, src, prov string
			branch         *string
			granted, used  int
		)
		if _, err := pgx.ForEachRow(rows, []any{&day, &cid, &src, &branch, &prov, &granted, &used}, func() error {
			c, ok := camps[cid]
			if !spec.wants(c, ok) || !spec.wantsSource(src) {
				return nil
			}
			t.Claims += granted
			t.Used += used
			if group {
				if k, ok := groupOf(day, cid, src, branch, prov); ok {
					add(k, 0, granted, used)
				}
			}
			return nil
		}); err != nil {
			return t, err
		}
		rows, err = db.Query(ctx, `
			SELECT (hour AT TIME ZONE 'Asia/Bangkok')::date, campaign_id::text, source, sum(n)::int
			FROM app_stats WHERE kind = 'view' AND hour >= $1 AND hour < $2 GROUP BY 1, 2, 3`, p.From, p.To)
		if err != nil {
			return t, err
		}
		var n int
		if _, err := pgx.ForEachRow(rows, []any{&day, &cid, &src, &n}, func() error {
			c, ok := camps[cid]
			if !spec.wants(c, ok) || !spec.wantsSource(src) {
				return nil
			}
			t.Views += n
			if group {
				if k, ok := groupOf(day, cid, src, nil, ""); ok {
					add(k, n, 0, 0)
				}
			}
			return nil
		}); err != nil {
			return t, err
		}
		return t, nil
	}

	if res.Totals, err = count(p, spec.GroupBy != ""); err != nil {
		return nil, err
	}
	if spec.Compare {
		prev, err := count(p.Before(every), false)
		if err != nil {
			return nil, err
		}
		res.Prev = &prev
	}
	if spec.GroupBy != "" {
		res.Group, res.More = order(spec, groups, p)
	}
	if spec.Opens {
		if err := db.QueryRow(ctx, `SELECT coalesce(sum(n), 0)::int FROM app_stats WHERE kind = 'open' AND hour >= $1 AND hour < $2`,
			p.From, p.To).Scan(&res.Opens); err != nil {
			return nil, err
		}
	}
	if spec.Searches {
		// Words several searches used: a one-off text could be something personal.
		rows, err := db.Query(ctx, `
			SELECT lower(btrim(query)), count(*)::int FROM search_events
			WHERE kind = 'search' AND at >= $1 AND at < $2 AND btrim(query) <> ''
			GROUP BY 1 HAVING count(*) >= 3 ORDER BY 2 DESC, 1 LIMIT 10`, p.From, p.To)
		if err != nil {
			return nil, err
		}
		if res.Words, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Word, error) {
			var w Word
			return w, r.Scan(&w.Text, &w.N)
		}); err != nil {
			return nil, err
		}
	}
	if spec.Watch {
		now := time.Now()
		for _, c := range camps {
			if c.status != "open" || !c.closesAt.After(now) || !spec.wants(c, true) {
				continue
			}
			left := c.capacity - c.granted
			closing := c.closesAt.Before(now.Add(7 * 24 * time.Hour))
			if closing || left*10 <= c.capacity {
				res.Watch = append(res.Watch, Watching{c.title, c.shop, c.closesAt, left, c.capacity, closing})
			}
		}
		sort.Slice(res.Watch, func(i, j int) bool { return res.Watch[i].ClosesAt.Before(res.Watch[j].ClosesAt) })
		if len(res.Watch) > 30 {
			res.Watch = res.Watch[:30]
		}
	}
	return res, nil
}

// order puts rows largest first by the first number shown, or days in order
// (every day of the period, also those with nothing).
func order(spec Spec, groups map[string]*Row, p Period) ([]Row, int) {
	if spec.GroupBy == "day" {
		var out []Row
		for d := p.From; d.Before(p.To); d = d.AddDate(0, 0, 1) {
			if r := groups[d.Format("2006-01-02")]; r != nil {
				out = append(out, *r)
			} else {
				out = append(out, Row{Label: ThaiDate(d)})
			}
		}
		return out, 0
	}
	out := make([]Row, 0, len(groups))
	for _, r := range groups {
		out = append(out, *r)
	}
	val := func(r Row) int {
		switch spec.Metrics[0] {
		case "views":
			return r.Views
		case "claims":
			return r.Claims
		case "rate":
			v, _ := r.Rate()
			return v
		}
		return r.Used
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := val(out[i]), val(out[j]); a != b {
			return a > b
		}
		if out[i].Used != out[j].Used {
			return out[i].Used > out[j].Used
		}
		return out[i].Label < out[j].Label
	})
	if len(out) > spec.Top {
		return out[:spec.Top], len(out) - spec.Top
	}
	return out, 0
}

var thaiMonths = []string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}
var thaiWeekdays = []string{"อา.", "จ.", "อ.", "พ.", "พฤ.", "ศ.", "ส."}

// ThaiDate: "จ. 7 ธ.ค. 69".
func ThaiDate(t time.Time) string {
	t = t.In(Thai)
	return thaiWeekdays[t.Weekday()] + " " + itoa(t.Day()) + " " + thaiMonths[t.Month()-1] + " " + itoa((t.Year()+543)%100)
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
