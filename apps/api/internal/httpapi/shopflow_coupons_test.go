//go:build shopflow

package httpapi

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
)

func (f *shopFlow) campaign(t *testing.T, mode string, seats int) string {
	t.Helper()
	return f.id(t, `INSERT INTO campaigns (workspace_id,title,capacity,opens_at,closes_at,claim_mode,code_mode,shared_code)
 VALUES ($1,'Flow coupon',$2,now()-interval '1 hour',now()+interval '1 day',$3,'shared','TEST') RETURNING id::text`, f.a, seats, mode)
}

func (f *shopFlow) branches(t *testing.T, cid string) {
	f.exec(t, "UPDATE campaigns SET branch_quota=true WHERE id=$1", cid)
	f.exec(t, `INSERT INTO campaign_branches(workspace_id,campaign_id,branch_id,quota) VALUES ($1,$2,$3,1),($1,$2,$4,1)`, f.a, cid, f.a1, f.a2)
}

func (f *shopFlow) grant(t *testing.T, u flowUser, cid string) {
	t.Helper()
	flowWant(t, f.post(t, u, claimPath(cid), "{}", 200).Status, "granted")
}

func (f *shopFlow) qr(t *testing.T, u flowUser, cid string) string {
	t.Helper()
	reply := f.post(t, u, walletPath(cid)+"/scan-code", "{}", 200)
	if reply.State != "ready" || reply.Code == "" {
		t.Fatal("expected a fresh QR")
	}
	return reply.Code
}

func scanBody(code, b string) string { return fmt.Sprintf(`{"code":%q,"branchId":%q}`, code, b) }

func (f *shopFlow) claimRules(t *testing.T) {
	for _, tc := range []struct {
		name, update string
		code         int
		problem      string
	}{
		{"upcoming", "opens_at=now()+interval '1 hour'", 409, "not_open"},
		{"ended", "closes_at=now()-interval '10 minutes'", 409, "closed"},
		{"closed", "status='closed'", 409, "closed"},
		{"draft", "status='draft'", 404, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cid := f.campaign(t, "instant", 1)
			f.exec(t, "UPDATE campaigns SET "+tc.update+" WHERE id=$1", cid)
			flowWant(t, f.post(t, f.buyer, claimPath(cid), "{}", tc.code).Error, tc.problem)
			f.check(t, "SELECT count(*)=0 FROM claims WHERE campaign_id=$1", cid)
		})
	}
	t.Run("Paused", func(t *testing.T) {
		cid := f.campaign(t, "instant", 1)
		f.s.paused.Store(true)
		defer f.s.paused.Store(false)
		flowWant(t, f.post(t, f.buyer, claimPath(cid), "{}", 503).Error, "claims_paused")
		f.check(t, "SELECT granted_count=0 FROM campaigns WHERE id=$1", cid)
	})
	t.Run("BranchSeats", func(t *testing.T) {
		cid := f.campaign(t, "instant", 2)
		f.branches(t, cid)
		path := claimPath(cid)
		f.post(t, flowUser{}, path, "{}", 401)
		for _, suffix := range []string{"", "?branch=" + f.b1} {
			flowWant(t, f.post(t, f.buyer, path+suffix, "{}", 400).Error, "branch_required")
		}
		a1, a2 := path+"?branch="+f.a1, path+"?branch="+f.a2
		f.exec(t, "UPDATE branches SET paused_at=now() WHERE id=$1", f.a1)
		flowWant(t, f.post(t, f.buyer, a1, "{}", 409).Error, "branch_paused")
		f.exec(t, "UPDATE branches SET paused_at=NULL WHERE id=$1", f.a1)
		flowWant(t, f.post(t, f.buyer, a1, "{}", 200).Status, "granted")
		flowWant(t, f.post(t, f.buyer, a2, "{}", 200).Branch, f.a1)
		flowWant(t, f.post(t, f.other, a1, "{}", 200).Status, "branch_full")
		flowWant(t, f.post(t, f.other, a2, "{}", 200).Status, "granted")
		f.check(t, "SELECT count(*)=2 AND bool_and(granted=1) FROM campaign_branches WHERE campaign_id=$1", cid)
		overview := shopPath(f.a) + "/overview"
		rows := f.get(t, f.staff, overview, 200).Branches
		if len(rows) != 1 || rows[0].ID != f.a1 || rows[0].Claimed != 1 {
			t.Fatalf("unexpected staff overview %+v", rows)
		}
		if len(f.get(t, f.alice, overview, 200).Branches) != 2 || len(f.get(t, f.bob, shopPath(f.b)+"/overview", 200).Branches) != 0 {
			t.Fatal("unexpected owner totals")
		}
	})
	t.Run("OwnerAndCode", func(t *testing.T) {
		cid := f.campaign(t, "instant", 1)
		f.exec(t, "UPDATE campaigns SET confirm_by='code' WHERE id=$1", cid)
		f.grant(t, f.buyer, cid)
		path := walletPath(cid)
		f.get(t, f.buyer, path+"/details", 200)
		f.get(t, f.other, path+"/details", 404)
		for _, action := range []string{"/redeem", "/start", "/used", "/scan-code"} {
			f.post(t, f.other, path+action, `{}`, 404)
		}
		flowWant(t, f.post(t, f.buyer, path+"/scan-code", "{}", 409).Error, "no_scan")
		flowWant(t, f.post(t, f.buyer, path+"/used", "{}", 409).Error, "staff_confirm")
		flowWant(t, f.post(t, f.buyer, path+"/redeem", `{"code":"2221"}`, 400).Error, "wrong_code")
		f.check(t, "SELECT redeemed_at IS NULL FROM claims WHERE campaign_id=$1", cid)
		for range 2 {
			flowWant(t, f.post(t, f.buyer, path+"/redeem", `{"code":"1000"}`, 200).State, "used")
		}
		f.check(t, `SELECT count(*)=1 AND bool_and(e.method='shop_code') FROM redemption_events e JOIN claims c ON c.id=e.claim_id WHERE c.campaign_id=$1`, cid)
	})
	t.Run("TapWithoutCode", func(t *testing.T) {
		shop := f.id(t, "INSERT INTO workspaces (slug,name) VALUES ($1,'Main branch') RETURNING id::text", "main-"+f.a)
		cid := f.campaign(t, "instant", 1)
		f.exec(t, "UPDATE campaigns SET workspace_id=$2 WHERE id=$1", cid, shop)
		f.grant(t, f.buyer, cid)
		flowWant(t, f.post(t, f.buyer, walletPath(cid)+"/redeem", "{}", 200).State, "used")
		f.check(t, `SELECT count(*)=1 AND bool_and(method='tap' AND branch_id IS NULL) FROM redemption_events WHERE workspace_id=$1`, shop)
	})
	for _, mode := range []string{"link", "app"} {
		t.Run(mode, func(t *testing.T) {
			cid := f.campaign(t, "instant", 1)
			f.exec(t, "UPDATE campaigns SET use_mode=$2,use_url='https://shop.example.test/use' WHERE id=$1", cid, mode)
			f.grant(t, f.buyer, cid)
			for range 2 {
				flowWant(t, f.post(t, f.buyer, walletPath(cid)+"/used", "{}", 200).State, "used")
			}
			f.check(t, "SELECT count(*)=1 AND bool_and(method='self') FROM redemption_events WHERE claim_id=(SELECT id FROM claims WHERE campaign_id=$1)", cid)
		})
	}
}

// All goroutines enter the handler from the same start barrier. Assert the
// committed results, since successful retries may legitimately return 200.
func flowTogether(n int, fn func(int)) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() { <-start; fn(i) })
	}
	close(start)
	wg.Wait()
}

func (f *shopFlow) concurrent(t *testing.T) {
	cid := f.campaign(t, "instant", 1)
	users := []flowUser{f.buyer, f.other, f.alice, f.bob, f.staff}
	replies := make([]flowReply, len(users))
	flowTogether(len(users), func(i int) { replies[i] = f.post(t, users[i], claimPath(cid), "{}", 200) })
	var winner flowUser
	wins := 0
	for i, r := range replies {
		if r.Status == "granted" {
			wins++
			winner = users[i]
		} else {
			flowWant(t, r.Status, "full")
		}
	}
	if wins != 1 {
		t.Fatalf("last seat: %d winners", wins)
	}
	f.check(t, "SELECT granted_count=1 AND (SELECT count(*) FROM claims WHERE campaign_id=$1)=1 FROM campaigns WHERE id=$1", cid)
	f.grant(t, winner, cid)
	scan := f.qr(t, winner, cid)
	flowTogether(8, func(i int) {
		if i%2 == 0 {
			f.post(t, winner, walletPath(cid)+"/redeem", `{"code":"1111"}`, 200)
		} else {
			res := f.post(t, f.staff, shopPath(f.a)+"/scan", scanBody(scan, f.a1), 200).Result
			if res != "ok" && res != "used" && res != "not_found" {
				t.Errorf("scan result %s", res)
			}
		}
	})
	f.check(t, `SELECT count(*)=1 AND bool_and(c.used_branch_id=$2 AND c.redeemed_at IS NOT NULL)
 FROM claims c JOIN redemption_events e ON e.claim_id=c.id WHERE c.campaign_id=$1 AND e.action='used'`, cid, f.a1)
	cid = f.campaign(t, "instant", 4)
	f.exec(t, "UPDATE campaigns SET code_mode='import',shared_code='' WHERE id=$1", cid)
	f.exec(t, `INSERT INTO coupon_codes(workspace_id,campaign_id,code) SELECT $1,$2,'sample'||n FROM generate_series(1,4) n`, f.a, cid)
	flowTogether(12, func(i int) {
		if r := f.post(t, users[i%4], claimPath(cid), "{}", 200); r.Status != "granted" {
			t.Errorf("repeat claim: %s", r.Status)
		}
	})
	f.check(t, `SELECT count(*)=4 AND count(DISTINCT c.user_id)=4 AND count(DISTINCT c.code)=4 AND bool_and(c.code=p.code)
 FROM claims c JOIN coupon_codes p ON p.claim_id=c.id WHERE c.campaign_id=$1`, cid)
	f.check(t, "SELECT granted_count=4 FROM campaigns WHERE id=$1", cid)
}

func (f *shopFlow) counter(t *testing.T) {
	cid := f.campaign(t, "instant", 2)
	f.branches(t, cid)
	flowWant(t, f.post(t, f.buyer, claimPath(cid)+"?branch="+f.a1, "{}", 200).Status, "granted")
	path := walletPath(cid)
	flowWant(t, f.post(t, f.buyer, path+"/redeem", `{"code":"1112"}`, 400).Error, "wrong_branch")
	old := f.qr(t, f.buyer, cid)
	code := f.qr(t, f.buyer, cid)
	a, b := shopPath(f.a), shopPath(f.b)
	scan := func(user flowUser, shop, qr, branch, want string) {
		t.Helper()
		flowWant(t, f.post(t, user, shop+"/scan", scanBody(qr, branch), 200).Result, want)
	}
	scan(f.staff, a, old, f.a1, "not_found")
	scan(f.bob, b, code, f.b1, "other_shop")
	scan(f.alice, a, code, f.a2, "wrong_branch")
	f.post(t, f.staff, a+"/scan", scanBody(code, f.a2), 403)
	f.exec(t, "UPDATE branches SET paused_at=now() WHERE id=$1", f.a1)
	scan(f.staff, a, code, f.a1, "branch_paused")
	flowWant(t, f.post(t, f.buyer, path+"/redeem", `{"code":"1111"}`, 409).Error, "branch_paused")
	f.exec(t, "UPDATE branches SET paused_at=NULL WHERE id=$1", f.a1)
	f.check(t, "SELECT redeemed_at IS NULL FROM claims WHERE campaign_id=$1", cid)
	scan(f.staff, a, code, f.a1, "ok")
	scan(f.staff, a, code, f.a1, "not_found")
	flowWant(t, f.get(t, f.buyer, path+"/scan-code", 200).State, "used")
	id := f.id(t, "SELECT id::text FROM claims WHERE campaign_id=$1", cid)
	uses := f.get(t, f.staff, a+"/recent", 200).Uses
	if len(uses) != 1 || uses[0].ClaimID != id || len(f.get(t, f.bob, b+"/recent", 200).Uses) != 0 {
		t.Fatal("unexpected use history")
	}
	undo := "/uses/" + id + "/undo"
	f.post(t, f.bob, b+undo, "{}", 404)
	f.call(t, f.alice, "PATCH", a+"/members/"+f.staff.id, flowBranch(f.a2), 200)
	if len(f.get(t, f.staff, a+"/recent", 200).Uses) != 0 {
		t.Fatal("old branch still in recent uses")
	}
	f.post(t, f.staff, a+undo, "{}", 403)
	f.check(t, "SELECT redeemed_at IS NOT NULL AND used_branch_id=$2 FROM claims WHERE id=$1", id, f.a1)
	f.post(t, f.alice, a+undo, "{}", 200)
	flowWant(t, f.post(t, f.alice, a+undo, "{}", 409).Error, "not_used")
	flowWant(t, f.get(t, f.buyer, path+"/scan-code", 200).State, "ready")
	flowWant(t, f.post(t, f.buyer, path+"/redeem", `{"code":"1111"}`, 200).State, "used")
	f.exec(t, "UPDATE claims SET redeemed_at=now()-interval '6 minutes' WHERE id=$1", id)
	flowWant(t, f.post(t, f.alice, a+undo, "{}", 409).Error, "too_late")
	f.check(t, `SELECT count(*) FILTER(WHERE action='used')=2 AND count(*) FILTER(WHERE action='unused')=1 FROM redemption_events WHERE claim_id=$1`, id)
}

func (f *shopFlow) timers(t *testing.T) {
	t.Run("ManualBeforeTimer", func(t *testing.T) {
		cid := f.campaign(t, "instant", 1)
		f.exec(t, "UPDATE campaigns SET timer_minutes=5,timer_end='used' WHERE id=$1", cid)
		f.grant(t, f.buyer, cid)
		visibleCode := func() string {
			for _, c := range f.get(t, f.buyer, "/v1/me/claims", 200).Wallet {
				if c.CampaignID == cid {
					return c.Code
				}
			}
			t.Fatal("timer coupon missing")
			return ""
		}
		flowWant(t, visibleCode(), "")
		f.post(t, f.buyer, walletPath(cid)+"/start", "{}", 200)
		flowWant(t, visibleCode(), "TEST")
		f.post(t, f.buyer, walletPath(cid)+"/redeem", `{"code":"1111"}`, 200)
		f.exec(t, "UPDATE claims SET auto_used_at=now()-interval '1 minute' WHERE campaign_id=$1", cid)
		if _, err := f.app.Exec(f.ctx, "SELECT stamp_auto_used()"); err != nil {
			t.Fatal(err)
		}
		f.check(t, `SELECT count(*)=1 AND bool_and(method='branch_code') FROM redemption_events
			WHERE action='used' AND claim_id=(SELECT id FROM claims WHERE campaign_id=$1)`, cid)
	})
	for _, end := range []string{"used", "expired", "expired_keep"} {
		t.Run(end, func(t *testing.T) {
			cid := f.campaign(t, "instant", 1)
			f.exec(t, "UPDATE campaigns SET timer_minutes=5,timer_end=$2 WHERE id=$1", cid, end)
			f.grant(t, f.buyer, cid)
			path := walletPath(cid)
			for range 2 {
				flowWant(t, f.post(t, f.buyer, path+"/start", "{}", 200).State, "ready")
			}
			f.check(t, "SELECT count(*)=1 FROM redemption_events WHERE action='started' AND claim_id=(SELECT id FROM claims WHERE campaign_id=$1)", cid)
			if end == "used" {
				f.exec(t, "UPDATE claims SET auto_used_at=now()-interval '10 seconds' WHERE campaign_id=$1", cid)
				flowWant(t, f.post(t, f.buyer, path+"/redeem", `{"code":"1000"}`, 200).State, "used")
				for range 2 {
					if _, err := f.app.Exec(f.ctx, "SELECT stamp_auto_used()"); err != nil {
						t.Fatal(err)
					}
				}
				f.check(t, "SELECT count(*)=1 FROM redemption_events WHERE method='auto' AND claim_id=(SELECT id FROM claims WHERE campaign_id=$1)", cid)
			} else {
				f.exec(t, "UPDATE claims SET expires_at=now()-interval '10 seconds' WHERE campaign_id=$1", cid)
				for _, action := range []string{"/redeem", "/scan-code", "/start", "/used"} {
					flowWant(t, f.post(t, f.buyer, path+action, "{}", 409).Error, "expired")
				}
			}
			worker := queue.Releaser{DB: f.app, Q: f.s.Queue, Log: f.s.Log}
			for range 2 {
				if err := worker.Once(f.ctx); err != nil {
					t.Fatal(err)
				}
			}
			if end == "expired" {
				f.check(t, "SELECT released_count=1 AND granted_count=0 FROM campaigns WHERE id=$1", cid)
				flowWant(t, f.post(t, f.buyer, claimPath(cid), "{}", 200).Status, "timeout")
				f.grant(t, f.other, cid)
			} else {
				f.check(t, "SELECT released_count=0 AND granted_count=1 FROM campaigns WHERE id=$1", cid)
				flowWant(t, f.post(t, f.other, claimPath(cid), "{}", 200).Status, "full")
			}
		})
	}
}

func (f *shopFlow) queued(t *testing.T) {
	cid := f.campaign(t, "queue", 1)
	for range 2 {
		flowWant(t, f.post(t, f.buyer, claimPath(cid), "{}", 202).Status, "queued")
	}
	flowWant(t, f.post(t, f.other, claimPath(cid), "{}", 200).Status, "full")
	f.drainQueue(t, cid, f.buyer)
	f.check(t, "SELECT count(*)=1 AND bool_and(user_id=$2 AND status='granted') FROM claims WHERE campaign_id=$1", cid, f.buyer.id)
	flowWant(t, f.post(t, f.buyer, walletPath(cid)+"/redeem", `{"code":"1000"}`, 200).State, "used")
}

func (f *shopFlow) queuedBranches(t *testing.T) {
	cid := f.campaign(t, "queue", 2)
	f.branches(t, cid)
	path := claimPath(cid) + "?branch="
	flowWant(t, f.post(t, f.buyer, path+f.a1, "{}", 202).Status, "queued")
	flowWant(t, f.post(t, f.other, path+f.a1, "{}", 200).Status, "branch_full")
	flowWant(t, f.post(t, f.other, path+f.a2, "{}", 202).Status, "queued")
	f.drainQueue(t, cid, f.buyer, f.other)
	f.check(t, `SELECT count(*)=2 AND bool_and(
		(user_id=$2 AND branch_id=$3) OR (user_id=$4 AND branch_id=$5))
		FROM claims WHERE campaign_id=$1 AND status='granted'`, cid, f.buyer.id, f.a1, f.other.id, f.a2)
	f.check(t, "SELECT count(*)=2 AND bool_and(granted=1) FROM campaign_branches WHERE campaign_id=$1", cid)
}

// Seats cut while people wait in line: the worker counts again when it decides,
// not only when they joined.
func (f *shopFlow) queueSeatsCut(t *testing.T) {
	cid := f.campaign(t, "queue", 2)
	for _, u := range []flowUser{f.buyer, f.other} {
		flowWant(t, f.post(t, u, claimPath(cid), "{}", 202).Status, "queued")
	}
	f.exec(t, "UPDATE campaigns SET capacity=1 WHERE id=$1", cid)
	f.settleQueue(t, cid, "granted", f.buyer)
	f.settleQueue(t, cid, "full", f.other)
	f.check(t, "SELECT granted_count=1 AND (SELECT count(*) FROM claims WHERE campaign_id=$1 AND status='granted')=1 FROM campaigns WHERE id=$1", cid)
}

func (f *shopFlow) drainQueue(t *testing.T, cid string, users ...flowUser) {
	t.Helper()
	f.settleQueue(t, cid, "granted", users...)
}

// settleQueue runs the worker until each of users has the outcome want.
func (f *shopFlow) settleQueue(t *testing.T, cid, want string, users ...flowUser) {
	t.Helper()
	ctx, cancel := context.WithTimeout(f.ctx, 8*time.Second)
	done := make(chan struct{})
	worker := queue.Processor{DB: f.app, Q: f.s.Queue, Log: f.s.Log, Owner: "shopflow"}
	go func() { defer close(done); worker.Run(ctx) }()
	defer func() { cancel(); <-done }()
	for _, u := range users {
		for {
			res := f.get(t, u, "/v1/campaigns/"+cid+"/status", 200)
			if res.Status == want {
				break
			}
			if ctx.Err() != nil || res.Status != "queued" {
				t.Fatalf("queue state %q (%v)", res.Status, ctx.Err())
			}
			time.Sleep(40 * time.Millisecond)
		}
	}
}

func (f *shopFlow) adminCorrection(t *testing.T) {
	admin, _ := f.adminUser(t)
	cid := f.campaign(t, "instant", 1)
	f.grant(t, f.buyer, cid)
	id := f.id(t, "SELECT id::text FROM claims WHERE campaign_id=$1", cid)
	path := func(ws string) string { return "/v1/admin/workspaces/" + ws + "/claims/" + id + "/redeem" }
	f.post(t, admin, path(f.b), `{"used":true}`, 404)
	f.check(t, "SELECT redeemed_at IS NULL FROM claims WHERE id=$1", id)
	for _, used := range []bool{true, false} {
		for range 2 {
			f.post(t, admin, path(f.a), fmt.Sprintf(`{"used":%t,"note":"fixture"}`, used), 200)
		}
		f.check(t, "SELECT (redeemed_at IS NOT NULL)=$2 FROM claims WHERE id=$1", id, used)
	}
	f.check(t, `SELECT count(*)=2 AND count(DISTINCT action)=2 AND bool_and(method='admin') FROM redemption_events WHERE claim_id=$1`, id)
}

func (f *shopFlow) releasedCode(t *testing.T) {
	cid := f.campaign(t, "instant", 1)
	f.exec(t, "UPDATE campaigns SET use_minutes=15,code_mode='random',shared_code='' WHERE id=$1", cid)
	f.exec(t, "INSERT INTO coupon_codes(workspace_id,campaign_id,code) VALUES ($1,$2,'SAMPLE01')", f.a, cid)
	f.grant(t, f.buyer, cid)
	code := f.qr(t, f.buyer, cid)
	f.exec(t, "UPDATE claims SET expires_at=now()-interval '1 minute' WHERE campaign_id=$1", cid)
	flowWant(t, f.post(t, f.staff, shopPath(f.a)+"/scan", scanBody(code, f.a1), 200).Result, "expired")
	worker := queue.Releaser{DB: f.app, Q: f.s.Queue, Log: f.s.Log}
	for range 2 {
		if err := worker.Once(f.ctx); err != nil {
			t.Fatal(err)
		}
	}
	f.grant(t, f.other, cid)
	f.check(t, `SELECT c.user_id=$2 AND c.code=p.code FROM coupon_codes p JOIN claims c ON c.id=p.claim_id WHERE p.campaign_id=$1`, cid, f.other.id)
	for _, tc := range []struct {
		u           flowUser
		state, code string
	}{
		{f.buyer, "expired", ""}, {f.other, "ready", "SAMPLE01"},
	} {
		items := f.get(t, tc.u, "/v1/me/claims", 200).Wallet
		if len(items) != 1 || items[0].State != tc.state || items[0].Code != tc.code {
			t.Fatalf("unexpected wallet after release, want %s", tc.state)
		}
	}
}
