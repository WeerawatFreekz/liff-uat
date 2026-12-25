//go:build shopflow

package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// vendorRead asks as the shop's website does and reads the answer into v.
func (f *shopFlow) vendorRead(t *testing.T, u flowUser, path string, v any) {
	t.Helper()
	req := httptest.NewRequest("GET", "https://shop.example.test"+path, nil).WithContext(f.ctx)
	req.Header.Set("Cookie", sessCookie+"="+u.token)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatal(err)
	}
}

func (f *shopFlow) branchesOf(t *testing.T, u flowUser, ws string) map[string]shopOwnBranch {
	t.Helper()
	var out struct{ Branches []shopOwnBranch }
	f.vendorRead(t, u, shopPath(ws)+"/branches", &out)
	m := map[string]shopOwnBranch{}
	for _, b := range out.Branches {
		m[b.Name] = b
	}
	return m
}

func (f *shopFlow) couponOf(t *testing.T, ws, id string) ownCoupon {
	t.Helper()
	var out struct{ Coupons []ownCoupon }
	f.vendorRead(t, f.alice, shopPath(ws)+"/coupons", &out)
	for _, c := range out.Coupons {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("coupon %s is not in the shop's list", id)
	return ownCoupon{}
}

func (f *shopFlow) vendorBranches(t *testing.T) {
	a, b := shopPath(f.a)+"/branches", shopPath(f.b)+"/branches"
	street := `{"name":"สาขาบางนา","province":"กรุงเทพมหานคร","district":"บางนา","lat":13.66,"lng":100.6,"hours":"ทุกวัน 10:00–20:00"}`

	t.Run("OnlyTheOwner", func(t *testing.T) {
		for _, u := range []flowUser{f.staff, f.bob, f.other} {
			flowWant(t, f.post(t, u, a, street, 403).Error, "no_permission")
			flowWant(t, f.call(t, u, "PATCH", a+"/"+f.a1, `{"paused":true}`, 403).Error, "no_permission")
			f.get(t, u, a, 403)
		}
		// Another shop's branch is not found, whoever asks from their own shop.
		f.call(t, f.bob, "PATCH", b+"/"+f.a1, `{"paused":true}`, 404)
		f.check(t, "SELECT paused_at IS NULL FROM branches WHERE id=$1", f.a1)
	})
	t.Run("OpenOnTheStreet", func(t *testing.T) {
		got := f.post(t, f.alice, a, street, 201)
		f.check(t, `SELECT b.name='บางนา' AND length(b.redeem_code)=6 AND b.paused_at IS NULL AND p.kind='store' AND p.district='บางนา' AND p.lat IS NOT NULL
			FROM branches b JOIN places p ON p.id=b.place_id WHERE b.id=$1`, got.ID)
		f.post(t, f.alice, a, street, 409) // the same name again
		f.check(t, "SELECT count(*)=1 FROM activity_outbox WHERE action='shop.branch_open' AND target_id=$1 AND result='ok'", got.ID)
		f.check(t, "SELECT NOT EXISTS (SELECT 1 FROM activity_outbox WHERE action LIKE 'shop.branch%' AND detail::text LIKE '%'||(SELECT redeem_code FROM branches WHERE id=$1)||'%')", got.ID)
	})
	t.Run("OpenInAMall", func(t *testing.T) {
		mall := f.id(t, "INSERT INTO places(name,province,kind) VALUES('Test Mall','ชลบุรี','mall') RETURNING id::text")
		got := f.post(t, f.alice, a, fmt.Sprintf(`{"name":"Mall","placeId":%q,"floor":"ชั้น 2"}`, mall), 201)
		f.check(t, "SELECT place_id=$2 AND floor='ชั้น 2' FROM branches WHERE id=$1", got.ID, mall)
		store := f.id(t, "INSERT INTO places(name,province,kind) VALUES('A shop','ชลบุรี','store') RETURNING id::text")
		f.post(t, f.alice, a, fmt.Sprintf(`{"name":"X","placeId":%q}`, store), 400)
		f.post(t, f.alice, a, `{"name":"X","placeId":"nonsense"}`, 400)
		// One we do not have opens all the same, at an address.
		f.post(t, f.alice, a, `{"name":"New Mall","mall":"New Mall","province":"ชลบุรี","district":"ศรีราชา"}`, 201)
		f.post(t, f.alice, a, `{"name":"X","province":"ชลบุรี","district":"บางนา"}`, 400)
	})
	t.Run("CloseAndOpen", func(t *testing.T) {
		f.call(t, f.alice, "PATCH", a+"/"+f.a2, `{"paused":true}`, 200)
		if b := f.branchesOf(t, f.alice, f.a)["A2"]; !b.Paused || !b.ByShop {
			t.Fatalf("closed by the shop: %+v", b)
		}
		f.call(t, f.alice, "PATCH", a+"/"+f.a2, `{"paused":false,"hours":"จ-ศ","name":"A two"}`, 200)
		f.check(t, "SELECT paused_at IS NULL AND NOT paused_by_shop AND hours='จ-ศ' AND name='A two' FROM branches WHERE id=$1", f.a2)
		// One SLUXPOP closed stays closed.
		f.exec(t, "UPDATE branches SET paused_at=now(), paused_note='x' WHERE id=$1", f.a2)
		f.call(t, f.alice, "PATCH", a+"/"+f.a2, `{"paused":false}`, 400)
		f.check(t, "SELECT paused_at IS NOT NULL FROM branches WHERE id=$1", f.a2)
	})
}

func shopCouponBody(title string, seats int, more string) string {
	return fmt.Sprintf(`{"title":%q,"description":"d","conditions":"c","capacity":%d,"closesAt":%q,"useBy":"staff","answers":{"kind":"pct"}%s}`,
		title, seats, time.Now().Add(240*time.Hour).Format(time.RFC3339), more)
}

func (f *shopFlow) vendorCoupons(t *testing.T) {
	path := shopPath(f.a) + "/coupons"
	t.Run("OnlyTheOwner", func(t *testing.T) {
		for _, u := range []flowUser{f.staff, f.bob, f.other} {
			flowWant(t, f.post(t, u, path, shopCouponBody("no", 5, ""), 403).Error, "no_permission")
			f.post(t, u, path+"/images", `{"data":""}`, 403)
		}
		f.get(t, f.staff, path, 200) // sees them, cannot change them
		f.get(t, f.bob, path, 403)
		f.post(t, f.alice, path, shopCouponBody("other shop's branch", 5, fmt.Sprintf(`,"branchIds":[%q]`, f.b1)), 400)
		f.post(t, f.alice, path, shopCouponBody("rank", 5, `,"boost":3`), 400) // only the fields a shop decides
		f.post(t, f.alice, path, shopCouponBody("none", 0, ""), 400)
		flowWant(t, f.post(t, f.alice, path, strings.Replace(shopCouponBody("web", 5, `,"useUrl":"https://shop.example/x"`), `"staff"`, `"web"`, 1), 400).Error, "bad_request")
	})

	id := f.post(t, f.alice, path, shopCouponBody("ลด 10%", 1, ""), 201).ID
	t.Run("GivenOutAtOnce", func(t *testing.T) {
		f.check(t, `SELECT status='open' AND every_branch AND shop_answers->>'kind'='pct' AND (SELECT count(*) FROM coupon_codes WHERE campaign_id=c.id)=1
			AND (SELECT count(*) FROM campaign_branches WHERE campaign_id=c.id)=2 FROM campaigns c WHERE id=$1`, id)
		flowWant(t, f.couponOf(t, f.a, id).State, "on")
	})
	t.Run("ANewBranchJoins", func(t *testing.T) {
		one := f.post(t, f.alice, path, shopCouponBody("one branch", 5, fmt.Sprintf(`,"branchIds":[%q]`, f.a1)), 201).ID
		f.post(t, f.alice, shopPath(f.a)+"/branches", `{"name":"C","province":"ชลบุรี","district":"ศรีราชา"}`, 201)
		f.check(t, "SELECT (SELECT count(*) FROM campaign_branches WHERE campaign_id=$1)=3 AND (SELECT count(*) FROM campaign_branches WHERE campaign_id=$2)=1", id, one)
		f.check(t, "SELECT 'ชลบุรี'=ANY(provinces) FROM campaigns WHERE id=$1", id)
	})
	t.Run("ChangeBeforeAnyoneHasIt", func(t *testing.T) {
		f.call(t, f.alice, "PUT", path+"/"+id, shopCouponBody("ลด 20%", 2, ""), 200)
		f.check(t, "SELECT title='ลด 20%' AND capacity=2 AND (SELECT count(*) FROM coupon_codes WHERE campaign_id=c.id)=2 FROM campaigns c WHERE id=$1", id)
		f.call(t, f.bob, "PUT", shopPath(f.b)+"/coupons/"+id, shopCouponBody("theirs", 2, ""), 404)
		f.call(t, f.bob, "PATCH", shopPath(f.b)+"/coupons/"+id, `{"stopped":true}`, 404)
	})

	press := func(name string) string {
		t.Helper()
		u := f.user(t, name)
		st := f.post(t, u, claimPath(id), "{}", f.wantClaim(t, id)).Status
		if st == "queued" {
			f.drainQueue(t, id, u)
			st = "granted"
		}
		return st
	}
	t.Run("FixedOnceClaimed", func(t *testing.T) {
		flowWant(t, press("one"), "granted")
		if c := f.couponOf(t, f.a, id); !c.Started || c.Granted != 1 {
			t.Fatalf("after a claim: %+v", c)
		}
		flowWant(t, f.call(t, f.alice, "PUT", path+"/"+id, shopCouponBody("ลด 5%", 2, ""), 409).Error, "already_started")
		f.call(t, f.alice, "PATCH", path+"/"+id, `{"title":"ลด 20% วันนี้","titles":{"en":"20% off"}}`, 200)
		f.check(t, "SELECT title='ลด 20% วันนี้' AND i18n->'en'->>'title'='20% off' AND conditions='c' FROM campaigns WHERE id=$1", id)
	})
	t.Run("MoreSeatsWhenFull", func(t *testing.T) {
		flowWant(t, press("two"), "granted")
		flowWant(t, press("three"), "full")
		flowWant(t, f.couponOf(t, f.a, id).State, "full")
		codes := "SELECT string_agg(code, ',' ORDER BY id) FROM coupon_codes WHERE campaign_id=$1"
		before := f.id(t, codes, id)
		f.call(t, f.alice, "PATCH", path+"/"+id, `{"addSeats":2}`, 200)
		if after := f.id(t, codes, id); !strings.HasPrefix(after, before+",") {
			t.Fatal("codes already made must stay")
		}
		// A worker that counted against the old seats must not close it again.
		flowWant(t, press("four"), "granted")
		flowWant(t, press("five"), "granted")
		flowWant(t, press("six"), "full")
		f.check(t, "SELECT capacity=4 AND granted_count=4 FROM campaigns WHERE id=$1", id)
	})
	t.Run("StopAndGoOn", func(t *testing.T) {
		f.call(t, f.alice, "PATCH", path+"/"+id, `{"stopped":true}`, 200)
		flowWant(t, f.couponOf(t, f.a, id).State, "stopped")
		f.call(t, f.alice, "PATCH", path+"/"+id, `{"stopped":false}`, 200)
		f.exec(t, "UPDATE campaigns SET status='closed' WHERE id=$1", id) // by SLUXPOP
		flowWant(t, f.couponOf(t, f.a, id).State, "held")
		f.call(t, f.alice, "PATCH", path+"/"+id, `{"stopped":false}`, 400)
		f.check(t, "SELECT status='closed' FROM campaigns WHERE id=$1", id)
		f.exec(t, "UPDATE campaigns SET status='open' WHERE id=$1", id)
	})
	t.Run("LongerNotShorter", func(t *testing.T) {
		at := func(d time.Duration) string {
			return fmt.Sprintf(`{"closesAt":%q}`, time.Now().Add(d).Format(time.RFC3339))
		}
		f.call(t, f.alice, "PATCH", path+"/"+id, at(480*time.Hour), 200)
		f.call(t, f.alice, "PATCH", path+"/"+id, at(24*time.Hour), 400)
		f.check(t, "SELECT closes_at > now()+interval '19 days' FROM campaigns WHERE id=$1", id)
	})
	t.Run("NoOpenBranch", func(t *testing.T) {
		f.exec(t, "UPDATE branches SET paused_at=now() WHERE workspace_id=$1", f.a)
		f.post(t, f.alice, path, shopCouponBody("nowhere", 5, ""), 400)
	})
	t.Run("Logged", func(t *testing.T) {
		for _, a := range []string{"shop.coupon_create", "shop.coupon_update", "shop.coupon_stop", "shop.coupon_resume"} {
			f.check(t, "SELECT count(*)>0 FROM activity_outbox WHERE action=$1 AND workspace_id=$2 AND actor_id=$3 AND result='ok'", a, f.a, f.alice.id)
		}
	})
}

// wantClaim: 202 while seats are left (the queue), 200 for "full".
func (f *shopFlow) wantClaim(t *testing.T, id string) int {
	if f.couponOf(t, f.a, id).State == "full" {
		return 200
	}
	return 202
}

// A result worked out before seats were added must not shut the door after.
func (f *shopFlow) lateFull(t *testing.T) {
	path := shopPath(f.a) + "/coupons"
	id := f.post(t, f.alice, path, shopCouponBody("late", 1, ""), 201).ID
	f.exec(t, "UPDATE campaigns SET claim_mode='instant' WHERE id=$1", id)
	claim := func(name string) string {
		t.Helper()
		st, err := f.s.Queue.ClaimNow(f.ctx, f.app, id, f.user(t, name).id, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return st.Status
	}
	flowWant(t, claim("a"), "granted")
	flowWant(t, claim("b"), "full")
	f.call(t, f.alice, "PATCH", path+"/"+id, `{"addSeats":1}`, 200)
	for _, tc := range []struct {
		seats int
		full  bool
	}{{1, false}, {2, true}} {
		if err := f.s.Queue.MarkFull(f.ctx, id, tc.seats); err != nil {
			t.Fatal(err)
		}
		if full, _ := f.s.Queue.IsFull(f.ctx, id); full != tc.full {
			t.Fatalf("counted against %d seats: full=%v", tc.seats, full)
		}
	}
}

// The shop's one square picture is its logo; the wide one its cover, or none.
func (f *shopFlow) shopPictures(t *testing.T) {
	for _, cover := range []string{"", "https://img.example.test/cover.jpg"} {
		owner := f.user(t, "Owner")
		name, err := f.s.Phone.Encrypt("Owner")
		if err != nil {
			t.Fatal(err)
		}
		app := f.id(t, `INSERT INTO shop_applications (user_id, shop_name, category, in_place, province, district, photo_url, cover_url, hours, contact_name_enc, terms_version)
			VALUES ($1, 'Pictures', 'food', false, 'กรุงเทพมหานคร', 'บางนา', 'https://img.example.test/logo.jpg', $2, 'daily', $3, '1') RETURNING id::text`, owner.id, cover, name)
		var shop string
		if err := pgx.BeginFunc(f.ctx, f.app, func(tx pgx.Tx) (err error) {
			shop, err = f.s.openShop(f.ctx, tx, app, approval{Rev: 1, Province: "กรุงเทพมหานคร", District: "บางนา"}, trialGrant{Days: 30, Cap: 300}, "admin@example.test")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		p, err := f.s.loadShopPage(f.ctx, shop)
		if err != nil {
			t.Fatal(err)
		}
		flowWant(t, p.LogoURL, "https://img.example.test/logo.jpg")
		flowWant(t, p.CoverURL, cover)
		// Its owner can open a branch and make a coupon straight away.
		f.post(t, owner, shopPath(shop)+"/coupons", shopCouponBody("first", 5, ""), 201)
	}
}
