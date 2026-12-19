package httpapi

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// The website and the API must sell the same plans and promise the same free time.
func TestPlansMatchWebsite(t *testing.T) {
	b, err := os.ReadFile("../../../site/src/plans.ts")
	if err != nil {
		t.Fatal(err)
	}
	site := string(b)
	got := regexp.MustCompile(`name: '(\w+)', price: (\d+), quota: (\d+)`).FindAllStringSubmatch(site, -1)
	if len(got) != len(plans) {
		t.Fatalf("website has %d plans, the API %d", len(got), len(plans))
	}
	for i, p := range plans {
		if want := fmt.Sprint(p.Name, p.Price, p.Quota); want != got[i][1]+got[i][2]+" "+got[i][3] {
			t.Errorf("plan %d: API %s, website %v", i, want, got[i][1:])
		}
	}
	for _, g := range []struct {
		at   time.Time
		name string
	}{{freeMonthUntil.Add(-time.Second), "free month"}, {freeMonthUntil, "usual"}} {
		tr := trialFor(g.at)
		if !strings.Contains(site, fmt.Sprintf("{ days: %d, cap: %d }", tr.Days, tr.Cap)) {
			t.Errorf("%s: website does not say %+v", g.name, tr)
		}
	}
	if !strings.Contains(site, freeMonthUntil.Format("2006-01-02T15:04:05-07:00")) {
		t.Error("website ends the free month at another time")
	}
}

func TestBestPlan(t *testing.T) {
	for n, want := range map[int]string{0: "Starter", 100: "Starter", 250: "Lite", 300: "Lite", 640: "Plus", 1323: "Basic", 9000: "Professional", 20000: "Professional"} {
		if p := bestPlan(n); p == nil || p.Name != want {
			t.Errorf("%d claims: %+v, want %s", n, p, want)
		}
	}
	if p := bestPlan(20001); p != nil {
		t.Errorf("more than any plan takes: %+v", p)
	}
}

func TestTrialReckon(t *testing.T) {
	at := func(s string) *time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, shopClock)
		if err != nil {
			t.Fatal(err)
		}
		return &v
	}
	ends := trialEnd(*at("2027-01-05 15:00"), 30)
	if !ends.Equal(*at("2027-02-05 00:00")) {
		t.Fatalf("30 days from 5 Jan end %v", ends)
	}
	limit := 300
	for _, c := range []struct {
		now, first, last    string
		taken               int
		state               string
		left, days, monthly int
		plan                string
	}{
		{"2027-01-05 15:01", "", "", 0, "running", 30, 0, 0, ""},
		{"2027-01-27 23:59", "2027-01-10 09:00", "2027-01-27 20:00", 180, "running", 8, 18, 300, "Lite"},
		{"2027-01-28 00:01", "2027-01-09 09:00", "2027-01-27 20:00", 60, "soon", 7, 20, 90, "Starter"},
		{"2027-01-12 09:00", "2027-01-10 09:00", "2027-01-12 08:00", 240, "soon", 23, 3, 1029, "Basic"},
		{"2027-01-30 09:00", "2027-01-08 09:00", "2027-01-17 08:00", 300, "ended", 5, 10, 900, "Plus"},
		{"2027-02-04 23:00", "2027-01-10 09:00", "2027-02-01 08:00", 20, "soon", 0, 26, 23, "Starter"},
		{"2027-02-05 00:00", "2027-01-10 09:00", "2027-02-01 08:00", 20, "ended", -1, 26, 23, "Starter"},
	} {
		tr := shopTrial{Cap: &limit, Taken: c.taken, Claimed: c.taken}
		var first, last *time.Time
		if c.first != "" {
			first, last = at(c.first), at(c.last)
		}
		tr.reckon(*at(c.now), &ends, first, last)
		name := ""
		if tr.Plan != nil {
			name = tr.Plan.Name
		}
		if tr.State != c.state || *tr.DaysLeft != c.left || tr.Days != c.days || tr.Monthly != c.monthly || name != c.plan || *tr.LastDay != "2027-02-04" {
			t.Errorf("%s: %s left %d days %d monthly %d plan %s last %s", c.now, tr.State, *tr.DaysLeft, tr.Days, tr.Monthly, name, *tr.LastDay)
		}
	}
}

// TestTrialShop needs a real Postgres (owner role, migrated): SHOP_TEST_DB.
// Everything is done in one transaction that is rolled back.
func TestTrialShop(t *testing.T) {
	dsn := os.Getenv("SHOP_TEST_DB")
	if dsn == "" {
		t.Skip("SHOP_TEST_DB not set")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	one := func(dst any, sql string, args ...any) {
		t.Helper()
		if err := tx.QueryRow(ctx, sql, args...).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	var user, app string
	one(&user, `INSERT INTO users (display_name) VALUES ('trial test') RETURNING id::text`)
	one(&app, `INSERT INTO shop_applications (user_id, shop_name, category, in_place, province, district, terms_version)
		VALUES ($1, 'ร้านทดสอบใช้ฟรี', 'food', false, 'กรุงเทพมหานคร', 'สาทร', 'test') RETURNING id::text`, user)
	for at, want := range map[string]int{"2027-01-31 23:59+07": 300, "2027-02-01 00:00+07": 100} {
		if _, err := tx.Exec(ctx, `UPDATE shop_applications SET created_at = $2::text::timestamptz WHERE id = $1`, app, at); err != nil {
			t.Fatal(err)
		}
		if g, err := trialOf(ctx, tx, app); err != nil || g.Cap != want {
			t.Errorf("applied %s: %+v %v", at, g, err)
		}
	}
	shop, err := (&Server{}).openShop(ctx, tx, app, approval{Rev: 1, Province: "กรุงเทพมหานคร", District: "สาทร"}, trialGrant{30, 300}, "test")
	if err != nil {
		t.Fatal(err)
	}
	list, err := loadTrials(ctx, tx, &shop)
	if err != nil || len(list) != 1 || *list[0].DaysLeft != 30 || *list[0].Cap != 300 || list[0].State != "running" || list[0].Plan != nil {
		t.Fatalf("new shop: %+v %v", list, err)
	}
	full := func() (v bool) {
		one(&v, `SELECT `+shopFullSQL+` FROM workspaces w WHERE id = $1`, shop)
		return v
	}
	if full() {
		t.Error("a new shop is full")
	}
	for _, set := range []string{"trial_ends_at = now()", "trial_ends_at = now() + interval '1 day', claims_taken = 300"} {
		if _, err := tx.Exec(ctx, `UPDATE workspaces SET `+set+` WHERE id = $1`, shop); err != nil {
			t.Fatal(err)
		}
		if !full() {
			t.Error("not full after", set)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE workspaces SET claim_cap = NULL, trial_ends_at = NULL WHERE id = $1`, shop); err != nil {
		t.Fatal(err)
	}
	if full() {
		t.Error("full without any limit")
	}
}
