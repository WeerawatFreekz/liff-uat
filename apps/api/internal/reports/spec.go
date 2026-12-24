// Package reports builds the email reports admins set up in "รายงานทางอีเมล":
// what to count (filters, grouping, numbers), for which period, and sending
// them. Reports hold counts only, never people.
package reports

import (
	"errors"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
)

var Thai = time.FixedZone("ICT", 7*3600)

// Spec is what a report counts. Empty filters mean everything.
type Spec struct {
	Shops      []string `json:"shops"`      // workspace ids
	Campaigns  []string `json:"campaigns"`  // campaign ids
	Categories []string `json:"categories"` // campaign categories; "" = not set
	Sources    []string `json:"sources"`    // where the coupon was opened from; "" = not known
	GroupBy    string   `json:"groupBy"`    // "" = totals only
	Metrics    []string `json:"metrics"`    // columns, in this order
	Top        int      `json:"top"`        // rows in the table
	Compare    bool     `json:"compare"`    // totals against the period before
	Opens      bool     `json:"opens"`      // app opens (the whole app)
	Searches   bool     `json:"searches"`   // most searched words (the whole app)
	Watch      bool     `json:"watch"`      // coupons closing soon or nearly gone
}

var (
	GroupBys = []string{"", "shop", "campaign", "category", "source", "day", "branch", "province"}
	Metrics  = []string{"views", "claims", "used", "rate"}
	Sources  = []string{"banner", "shelf", "search", "near", "shop", "link", ""}
	Everys   = []string{"day", "week", "month"}
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Clean checks a spec from an admin and puts it in its usual form.
func (s *Spec) Clean() error {
	for _, ids := range [][]string{s.Shops, s.Campaigns} {
		if len(ids) > 200 {
			return errors.New("เลือกได้ไม่เกิน 200 รายการ")
		}
		for _, id := range ids {
			if !uuidRe.MatchString(id) {
				return errors.New("รายการที่เลือกไม่ถูกต้อง")
			}
		}
	}
	if len(s.Categories) > 50 {
		return errors.New("เลือกหมวดได้ไม่เกิน 50 หมวด")
	}
	for _, c := range s.Categories {
		if len(c) > 40 {
			return errors.New("หมวดไม่ถูกต้อง")
		}
	}
	for _, src := range s.Sources {
		if !slices.Contains(Sources, src) {
			return errors.New("ช่องทางไม่ถูกต้อง")
		}
	}
	if !slices.Contains(GroupBys, s.GroupBy) {
		return errors.New("การแบ่งกลุ่มไม่ถูกต้อง")
	}
	var ms []string
	for _, m := range s.Metrics {
		if !slices.Contains(Metrics, m) {
			return errors.New("ตัวเลขที่เลือกไม่ถูกต้อง")
		}
		if !slices.Contains(ms, m) {
			ms = append(ms, m)
		}
	}
	if len(ms) == 0 {
		return errors.New("เลือกตัวเลขอย่างน้อย 1 อย่าง")
	}
	s.Metrics = ms
	if s.Top <= 0 {
		s.Top = 20
	}
	s.Top = min(s.Top, 100)
	s.Shops, s.Campaigns = dedupe(s.Shops), dedupe(s.Campaigns)
	s.Categories, s.Sources = dedupe(s.Categories), dedupe(s.Sources)
	return nil
}

func dedupe(v []string) []string {
	out := []string{}
	for _, x := range v {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// CleanRecipients checks the email addresses a report goes to.
func CleanRecipients(in []string) ([]string, error) {
	out := []string{}
	for _, raw := range in {
		e := strings.ToLower(strings.TrimSpace(raw))
		if e == "" {
			continue
		}
		a, err := mail.ParseAddress(e)
		if err != nil || a.Address != e || a.Name != "" || len(e) > 254 || !strings.Contains(e[strings.IndexByte(e, '@'):], ".") {
			return nil, errors.New("อีเมลไม่ถูกต้อง: " + e)
		}
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("ใส่อีเมลผู้รับอย่างน้อย 1 คน")
	}
	if len(out) > 30 {
		return nil, errors.New("ผู้รับได้ไม่เกิน 30 คน")
	}
	return out, nil
}

// Period is the days a report covers, from Thai midnight to Thai midnight
// (To not included).
type Period struct{ From, To time.Time }

// Last day of the period, for display.
func (p Period) LastDay() time.Time { return p.To.AddDate(0, 0, -1) }

func thaiDay(t time.Time) time.Time {
	y, m, d := t.In(Thai).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, Thai)
}

// PeriodFor is what a report sent at "at" covers: yesterday, the 7 days up to
// yesterday, or last calendar month.
func PeriodFor(every string, at time.Time) Period {
	today := thaiDay(at)
	switch every {
	case "week":
		return Period{today.AddDate(0, 0, -7), today}
	case "month":
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, Thai)
		return Period{first.AddDate(0, -1, 0), first}
	default:
		return Period{today.AddDate(0, 0, -1), today}
	}
}

// Before is the period of the same length just before p.
func (p Period) Before(every string) Period {
	if every == "month" {
		return Period{p.From.AddDate(0, -1, 0), p.From}
	}
	return Period{p.From.Add(-p.To.Sub(p.From)), p.From}
}

// NextRun is the first send time after "after": every day at hour, every week
// on weekday (1 = Monday) at hour, or every month on monthday at hour, Thai time.
func NextRun(every string, weekday, monthday, hour int, after time.Time) time.Time {
	day := thaiDay(after)
	for i := 0; i < 70; i++ {
		d := day.AddDate(0, 0, i)
		t := time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, Thai)
		if !t.After(after) {
			continue
		}
		wd := int(d.Weekday())
		if wd == 0 {
			wd = 7
		}
		switch every {
		case "week":
			if wd != weekday {
				continue
			}
		case "month":
			if d.Day() != monthday {
				continue
			}
		}
		return t
	}
	return after.Add(24 * time.Hour) // not reached with valid input
}
