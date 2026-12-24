//go:build shopflow

package httpapi

// Uses the temporary database of shopflow_test.go:
// go test -tags shopflow -count=1 -run '^TestBadgesDB$' -v ./internal/httpapi

import (
	"fmt"
	"testing"
	"time"
)

func TestBadgesDB(t *testing.T) {
	f := newFlowDB(t).fixture(t)
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, thaiTime)
	nov, dec := time.Date(2026, 11, 10, 12, 0, 0, 0, thaiTime), time.Date(2026, 12, 5, 12, 0, 0, 0, thaiTime)

	area := f.id(t, "INSERT INTO areas(name,province) VALUES('อารีย์','กรุงเทพมหานคร') RETURNING id::text")
	f.exec(t, "UPDATE places SET area_id=$1 WHERE id=(SELECT place_id FROM branches WHERE id=$2)", area, f.a1)
	coupon := func(shop, category string) string {
		return f.id(t, `INSERT INTO campaigns(workspace_id,title,capacity,opens_at,closes_at,category) VALUES($1,'คูปอง',1000,$2,$3,$4) RETURNING id::text`,
			shop, now.AddDate(0, 0, -60), now.AddDate(0, 0, 30), category)
	}
	c1, c2, c3 := coupon(f.a, "drink"), coupon(f.a, "drink"), coupon(f.a, "food")
	private := coupon(f.b, "food")
	f.exec(t, "UPDATE workspaces SET private=true WHERE id=$1", f.b)

	// A claim used at a time, with its events in order.
	use := func(who flowUser, shop, campaign, branch string, at time.Time, events ...[2]string) {
		t.Helper()
		id := f.id(t, `INSERT INTO claims(campaign_id,workspace_id,user_id,queue_no,status,created_at,redeemed_at,used_branch_id)
			VALUES($1,$2,$3,(SELECT count(*)+1 FROM claims),'granted',$4,$4,$5) RETURNING id::text`, campaign, shop, who.id, at, branch)
		for _, e := range events {
			f.exec(t, "INSERT INTO redemption_events(claim_id,workspace_id,action,actor,method) VALUES($1,$2,$3,'test',$4)", id, shop, e[0], e[1])
		}
		if events[len(events)-1][0] == "unused" {
			f.exec(t, "UPDATE claims SET redeemed_at=NULL WHERE id=$1", id)
		}
	}
	used := func(m string) [2]string { return [2]string{"used", m} }

	// Buyer: twice in November on two days, one at each branch: one person, came back.
	use(f.buyer, f.a, c1, f.a1, nov, used("scan"))
	use(f.buyer, f.a, c2, f.a2, nov.AddDate(0, 0, 1), used("branch_code"))
	// Other: twice on one day in December: one person, did not come back.
	use(f.other, f.a, c1, f.a1, dec, used("shop_code"))
	use(f.other, f.a, c2, f.a1, dec.Add(time.Hour), used("scan"))
	// Bob: every way that does not count.
	use(f.bob, f.a, c1, f.a1, nov, used("self"))
	use(f.bob, f.a, c2, f.a1, nov, used("scan"), [2]string{"unused", "shop"})
	use(f.bob, f.a, c3, f.a1, nov, used("scan"), [2]string{"unused", "shop"}, used("admin"))
	use(f.alice, f.a, c1, f.a1, nov, [2]string{"started", "self"}, used("auto"))
	use(f.staff, f.a, c1, f.a1, nov, used("tap"))
	// A Private shop keeps its numbers and gets no badge.
	use(f.buyer, f.b, private, f.b1, nov, used("scan"))

	v, err := loadBadges(f.ctx, f.app, now, false)
	if err != nil {
		t.Fatal(err)
	}
	flowWant(t, v.Month, "2026-11")
	shop := map[string]badgeShop{}
	for _, s := range v.Shops {
		shop[s.ID] = s
	}
	a, b := shop[f.a], shop[f.b]
	if a.Ever != 2 || a.LastMonth != 1 || a.ThisMonth != 1 || a.Days90 != 2 || a.Back90 != 1 || a.Category != "drink" || a.Out != "" || len(a.Badges) != 6 {
		t.Errorf("shop A: %+v", a)
	}
	if b.Ever != 1 || b.Out != "private" || len(b.Badges) != 0 {
		t.Errorf("Private shop: %+v", b)
	}
	found := false
	for _, g := range v.Groups {
		if g.Kind == "area" {
			found = true
			if g.Shops != 1 || g.people[f.a] != 1 { // the second use was at A2, in no area
				t.Errorf("area: %+v %v", g, g.people)
			}
		}
	}
	if !found {
		t.Error("no area")
	}

	// Thirty claims in a day on a coupon that is usually quiet.
	f.exec(t, `WITH u AS (INSERT INTO users(display_name) SELECT 'n' FROM generate_series(1,30) RETURNING id)
		INSERT INTO claims(campaign_id,workspace_id,user_id,queue_no,status,created_at)
		SELECT $1,$2,id,1000+row_number() OVER (),'granted',$3 FROM u`, c3, f.a, now.Add(-time.Hour))
	if v, err = loadBadges(f.ctx, f.app, now, false); err != nil {
		t.Fatal(err)
	}
	for _, s := range v.Shops {
		if s.ID == f.a && !s.row(badgeHot).Got {
			t.Errorf("not hot: %+v", s.Badges)
		}
	}

	// Who used what does not leave the database, and the page needs a login.
	if _, err := f.app.Exec(f.ctx, "SELECT * FROM badge_uses('-infinity', now())"); err == nil {
		t.Error("app_user can read who used coupons")
	}
	f.get(t, flowUser{}, "/v1/admin/shops/badges", 401)
	f.get(t, f.alice, "/v1/admin/shops/badges", 401)
}

// Every badge has a sample shop after DemoBadges, real shops keep their
// numbers, a second run adds nothing, and removing leaves nothing behind.
func TestDemoBadgesDB(t *testing.T) {
	f := newFlowDB(t).fixture(t)
	place := f.id(t, "INSERT INTO places(name,province) VALUES('เซ็นทรัลเวิลด์','กรุงเทพมหานคร') RETURNING id::text")
	for i := range 32 {
		category := "food"
		if i >= 14 {
			category = "beauty"
		}
		if i >= 28 {
			category = "drink"
		}
		ws := f.id(t, "INSERT INTO workspaces(slug,name,category) VALUES($1,$1,$2) RETURNING id::text", fmt.Sprintf("demo-%02d", i), category)
		f.exec(t, "INSERT INTO branches(workspace_id,place_id,name,redeem_code) VALUES($1,$2,'1','1234')", ws, place)
		f.exec(t, "INSERT INTO campaigns(workspace_id,title,capacity,opens_at,closes_at,category) VALUES($1,'ลด 40',500,now()-interval '10 days',now()+interval '30 days',$2)", ws, category)
	}
	real := f.id(t, "INSERT INTO campaigns(workspace_id,title,capacity,granted_count,opens_at,closes_at) VALUES($1,'จริง',10,1,now()-interval '10 days',now()+interval '9 days') RETURNING id::text", f.a)
	f.exec(t, "INSERT INTO claims(campaign_id,workspace_id,user_id,queue_no,status) VALUES($1,$2,$3,1,'granted')", real, f.a, f.buyer.id)

	count := func(sql string) (n int) {
		if err := f.owner.QueryRow(f.ctx, sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	claims, seats := "SELECT count(*) FROM claims", "SELECT sum(granted_count)::int FROM campaigns"
	users, coupons := "SELECT count(*) FROM users", "SELECT count(*) FROM campaigns"
	before := []int{count(claims), count(seats), count(users), count(coupons)}

	// The first of a month has the shortest "this month"; 31 March, the shortest month before.
	for _, now := range []time.Time{time.Now(), time.Date(2027, 1, 1, 0, 30, 0, 0, thaiTime), time.Date(2027, 3, 31, 23, 0, 0, 0, thaiTime)} {
		f.exec(t, "UPDATE campaigns SET opens_at=$1::timestamptz-interval '10 days', closes_at=$1::timestamptz+interval '30 days' WHERE status='open'", now)
		first := 0
		for run := range 2 {
			done, err := DemoBadges(f.ctx, f.app, now, false)
			if err != nil {
				t.Fatal(err)
			}
			if done.Shops != 32 || done.Hot != 2 || done.New != 3 {
				t.Errorf("done: %+v", done)
			}
			if n := count(claims); run == 0 {
				first = n
			} else if n != first {
				t.Errorf("a second run: %d claims, then %d", first, n)
			}
		}
		f.check(t, "SELECT NOT EXISTS (SELECT 1 FROM claims WHERE created_at > $1 OR redeemed_at > $1) OR $1 < now()", now)
		f.check(t, "SELECT bool_and(granted_count = (SELECT count(*) FROM claims WHERE campaign_id=c.id)) FROM campaigns c")

		v, err := loadBadges(f.ctx, f.app, now, true)
		if err != nil {
			t.Fatal(err)
		}
		front := map[string]int{}
		for _, s := range v.Shops {
			front[s.Front]++
		}
		t.Logf("%s: %d claims, %v", now.Format(time.DateOnly), first, front)
		for _, kind := range []string{badgeTop, badgeHot, badgeArea, badgeLove, badgePeople, badgeNew, ""} {
			if front[kind] == 0 {
				t.Errorf("%s: no shop shows %q: %v", now.Format(time.DateOnly), kind, front)
			}
		}
		if len(v.Shops) != 32 {
			t.Errorf("%d sample shops", len(v.Shops))
		}
		if v, err = loadBadges(f.ctx, f.app, now, false); err != nil {
			t.Fatal(err)
		}
		for _, s := range v.Shops {
			if s.Out == "sample" && len(s.Badges) > 0 || s.Out == "" && s.Ever > 0 {
				t.Errorf("real shops: %+v", s)
			}
		}
		// What the app gets has every kind too, with what its words need.
		start := time.Now()
		set, err := loadBadgeSet(f.ctx, f.app, now)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("counted in %s", time.Since(start).Round(time.Millisecond))
		kinds, steps := map[string]bool{}, map[int]bool{}
		for _, tags := range set.shops {
			for _, x := range tags {
				kinds[x.Kind] = true
				if x.Kind == badgePeople {
					steps[x.N] = true
				}
				ranked := x.Kind == badgeTop || x.Kind == badgeArea
				if ranked != (len(x.Names) > 0 && x.Month != "") || (x.Kind == badgePeople || x.Kind == badgeLove) != (x.N > 0) {
					t.Errorf("tag: %+v", x)
				}
			}
		}
		for _, n := range []int{100, 500, 1000, 2000, 3000, 4000, 5000, 6000, 7000, 8000, 9000, badgePeopleMax} {
			if !steps[n] {
				t.Errorf("no shop with %s people", peopleLabel(n))
			}
		}
		if len(kinds) != 6 || len(set.hot) != 2 {
			t.Errorf("kinds %v, hot %v", kinds, set.hot)
		}
	}

	if _, err := DemoBadges(f.ctx, f.app, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	for i, sql := range []string{claims, seats, users, coupons} {
		if n := count(sql); n != before[i] {
			t.Errorf("%s: %d before, %d after removing", sql, before[i], n)
		}
	}
}
