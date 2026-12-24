//go:build shopflow

package httpapi

// Uses the temporary database of shopflow_test.go:
// go test -tags shopflow -count=1 -run '^TestBadgesDB$' -v ./internal/httpapi

import (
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

	v, err := loadBadges(f.ctx, f.app, now)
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
	if v, err = loadBadges(f.ctx, f.app, now); err != nil {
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
