//go:build shopflow

package httpapi

import (
	"crypto/rand"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

func flowBranch(id string) string { return fmt.Sprintf(`{"role":"shop_branch","branchIds":[%q]}`, id) }

func (f *shopFlow) shopScope(t *testing.T) {
	a, b := shopPath(f.a), shopPath(f.b)
	for _, tc := range []struct {
		route string
		staff int
	}{
		{"overview", 200}, {"team", 403}, {"recent", 200}, {"page", 403}, {"logo", 403}, {"account", 403}, {"usage", 200}, {"help", 200},
	} {
		t.Run(tc.route, func(t *testing.T) {
			// Confirm that both shops have a working page for their own owner first.
			f.get(t, f.alice, a+"/"+tc.route, 200)
			f.get(t, f.bob, b+"/"+tc.route, 200)
			f.get(t, f.staff, a+"/"+tc.route, tc.staff)
			for _, u := range []flowUser{f.alice, f.staff, f.other} {
				flowWant(t, f.get(t, u, b+"/"+tc.route, 403).Error, "no_permission")
			}
			f.get(t, f.bob, a+"/"+tc.route, 403)
			f.get(t, flowUser{}, b+"/"+tc.route, 401)
		})
	}
	t.Run("Visibility", func(t *testing.T) {
		f.call(t, f.alice, "PUT", a+"/visibility", `{"private":true}`, 200)
		f.call(t, f.alice, "PUT", b+"/visibility", `{"private":true}`, 403)
		f.call(t, f.staff, "PUT", a+"/visibility", `{"private":false}`, 403)
		f.check(t, "SELECT private FROM workspaces WHERE id=$1", f.a)
		f.check(t, "SELECT NOT private FROM workspaces WHERE id=$1", f.b)
	})
	// Writing the shop's page: only those who may edit it, and only their own shop.
	t.Run("PageWrites", func(t *testing.T) {
		f.call(t, f.alice, "PUT", a+"/page", `{"about":"owner of A"}`, 200)
		for _, u := range []flowUser{f.staff, f.bob, f.other} {
			flowWant(t, f.call(t, u, "PUT", a+"/page", `{"about":"not allowed"}`, 403).Error, "no_permission")
			flowWant(t, f.post(t, u, a+"/images", `{"data":""}`, 403).Error, "no_permission")
		}
		f.call(t, f.alice, "PUT", b+"/page", `{"about":"not allowed"}`, 403)
		f.post(t, f.alice, b+"/images", `{"data":""}`, 403)
		// This server has no picture storage: getting that far means the owner was let through.
		flowWant(t, f.post(t, f.alice, a+"/images", `{"data":""}`, 503).Error, "uploads_off")
		f.check(t, "SELECT about='owner of A' FROM workspaces WHERE id=$1", f.a)
		f.check(t, "SELECT about='' FROM workspaces WHERE id=$1", f.b)
	})
	t.Run("TeamBoundaries", func(t *testing.T) {
		f.call(t, f.alice, "DELETE", b+"/members/"+f.bob.id, "", 403)
		f.call(t, f.alice, "PATCH", a+"/members/"+f.bob.id, flowBranch(f.a1), 404)
		f.call(t, f.alice, "PATCH", a+"/members/"+f.staff.id, flowBranch(f.b1), 400)
		f.call(t, f.staff, "DELETE", a+"/members/"+f.alice.id, "", 403)
		f.call(t, f.alice, "DELETE", a+"/members/me", "", 400)
		f.check(t, "SELECT role='shop_owner' FROM memberships WHERE workspace_id=$1 AND user_id=$2", f.b, f.bob.id)
		f.check(t, "SELECT role='shop_owner' FROM memberships WHERE workspace_id=$1 AND user_id=$2", f.a, f.alice.id)
		f.check(t, "SELECT count(*)=1 AND bool_and(branch_id=$3) FROM member_branches WHERE workspace_id=$1 AND user_id=$2", f.a, f.staff.id, f.a1)
	})
	t.Run("InviteLifecycle", func(t *testing.T) {
		f.post(t, f.alice, a+"/invites", flowBranch(f.b1), 400)
		f.post(t, f.staff, a+"/invites", flowBranch(f.a1), 403)
		for _, state := range []string{"revoked", "expired", "accepted"} {
			inv := f.post(t, f.alice, a+"/invites", flowBranch(f.a2), 200)
			if inv.Token == "" || inv.ID == "" {
				t.Fatal("missing test invite")
			}
			body := fmt.Sprintf(`{"token":%q}`, inv.Token)
			f.call(t, f.bob, "DELETE", b+"/invites/"+inv.ID, "", 404)
			switch state {
			case "revoked":
				f.call(t, f.alice, "DELETE", a+"/invites/"+inv.ID, "", 200)
			case "expired":
				f.exec(t, "UPDATE shop_invites SET expires_at=now()-interval '1 minute' WHERE id=$1", inv.ID)
			case "accepted":
				f.post(t, f.other, "/v1/vendor/invites/accept", body, 200)
				f.expectBranch(t, f.other, f.a, f.a2)
			}
			flowWant(t, f.post(t, f.buyer, "/v1/vendor/invites/accept", body, 404).Error, "invite_gone")
		}
		f.check(t, "SELECT count(*)=0 FROM memberships WHERE user_id=$1", f.buyer.id)
	})
}

func (f *shopFlow) expectBranch(t *testing.T, u flowUser, ws, b string) {
	t.Helper()
	shops := f.get(t, u, "/v1/vendor/me", 200).Shops
	if len(shops) != 1 || shops[0].ID != ws || shops[0].AllBranches || len(shops[0].Branches) != 1 || shops[0].Branches[0].ID != b {
		t.Fatalf("unexpected shop assignments: %+v", shops)
	}
}

func (f *shopFlow) staffChanges(t *testing.T) {
	a, b := shopPath(f.a), shopPath(f.b)
	second := f.session(t, f.staff.id, false)
	member := a + "/members/" + f.staff.id
	f.expectBranch(t, f.staff, f.a, f.a1)
	f.call(t, f.alice, "PATCH", member, `{"role":"shop_owner"}`, 200)
	f.get(t, second, a+"/team", 200)
	f.call(t, f.alice, "PATCH", member, flowBranch(f.a2), 200)
	f.expectBranch(t, second, f.a, f.a2)
	f.get(t, second, a+"/team", 403)
	f.post(t, f.staff, a+"/scan", fmt.Sprintf(`{"branchId":%q}`, f.a1), 403)
	// Give the same account a job in B. Removal in A must leave B and its wallet intact.
	inv := f.post(t, f.bob, b+"/invites", flowBranch(f.b1), 200)
	f.post(t, second, "/v1/vendor/invites/accept", fmt.Sprintf(`{"token":%q}`, inv.Token), 200)
	f.get(t, f.staff, a+"/overview", 200)
	f.get(t, f.staff, b+"/overview", 200)
	cid := f.campaign(t, "instant", 1)
	f.grant(t, f.buyer, cid)
	scan := f.qr(t, f.buyer, cid)
	f.call(t, f.alice, "DELETE", member, "", 200)
	for _, u := range []flowUser{f.staff, second} {
		f.expectBranch(t, u, f.b, f.b1)
		f.get(t, u, a+"/overview", 403)
		f.get(t, u, a+"/recent", 403)
		f.post(t, u, a+"/scan", scanBody(scan, f.a2), 403)
		f.get(t, u, b+"/overview", 200)
	}
	f.check(t, "SELECT redeemed_at IS NULL FROM claims WHERE campaign_id=$1", cid)
	f.check(t, "SELECT count(*)=0 FROM member_branches WHERE user_id=$1 AND workspace_id=$2", f.staff.id, f.a)
	flowWant(t, f.post(t, f.alice, a+"/scan", scanBody(scan, f.a2), 200).Result, "ok")
	f.call(t, second, "DELETE", b+"/members/me", "", 200)
	f.get(t, f.staff, b+"/overview", 403)
	f.get(t, f.staff, "/v1/vendor/me", 200)
}

func (f *shopFlow) sessions(t *testing.T) {
	const me = "/v1/vendor/me"
	pass := func(u flowUser) string {
		p := f.post(t, u, "/v1/auth/pass", "{}", 200).Pass
		if p == "" {
			t.Fatal("missing session pass")
		}
		return fmt.Sprintf(`{"pass":%q}`, p)
	}
	exchange := func(body string) flowUser {
		out := f.post(t, flowUser{}, "/v1/auth/pass/use", body, 200)
		if out.Cookie == "" {
			t.Fatal("missing session cookie")
		}
		return flowUser{id: f.staff.id, token: out.Cookie}
	}
	device := f.session(t, f.staff.id, false)
	line := f.session(t, f.staff.id, true)
	f.post(t, line, "/v1/auth/pass", "{}", 403)
	body := pass(f.staff)
	sibling := exchange(body)
	f.post(t, flowUser{}, "/v1/auth/pass/use", body, 401)
	pending := pass(f.staff)
	f.get(t, sibling, me, 200)
	f.post(t, sibling, "/v1/auth/logout", "{}", 200)
	for _, u := range []flowUser{sibling, f.staff} {
		f.get(t, u, me, 401)
	}
	f.post(t, flowUser{}, "/v1/auth/pass/use", pending, 401)
	f.get(t, device, me, 200)
	f.get(t, line, me, 200)
	expired := f.session(t, f.staff.id, false)
	if err := f.cache.HSet(f.ctx, sessKey+hashToken(expired.token), "a", time.Now().Add(-time.Hour).Unix()).Err(); err != nil {
		t.Fatal(err)
	}
	f.get(t, expired, me, 401)
	copied := exchange(pass(device))
	admin, _ := f.adminUser(t)
	f.post(t, admin, "/v1/admin/customers/"+f.staff.id+"/logout", "{}", 200)
	for _, u := range []flowUser{device, line, copied} {
		f.get(t, u, me, 401)
	}
	if n := f.s.countSessions(f.ctx, f.staff.id); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
	f.get(t, f.alice, me, 200)
}

// Seed a signed-in test admin. Use the real permission and MFA checks on
// subsequent actions without depending on a setup email or a browser.
func (f *shopFlow) adminUser(t *testing.T) (flowUser, []byte) {
	t.Helper()
	sealer, err := adminauth.NewSealer(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	f.s.AdminSealer = sealer
	secret, _, err := adminauth.NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := sealer.Seal(secret)
	if err != nil {
		t.Fatal(err)
	}
	id := f.id(t, `INSERT INTO admin_users(email,role,status,totp_enc,totp_last_step)
		VALUES($1,'owner','active',$2,0) RETURNING id::text`, strings.ToLower(rand.Text())+"@example.test", enc)
	token := rand.Text()
	f.exec(t, "INSERT INTO admin_sessions(id_hash,admin_id,expires_at) VALUES ($1,$2,now()+interval '1 hour')", adminauth.HashToken(token), id)
	return flowUser{id: id, token: token, admin: true}, secret
}

func (f *shopFlow) blockAccount(t *testing.T) {
	admin, secret := f.adminUser(t)
	second := f.session(t, f.staff.id, true)
	path := shopPath(f.a) + "/overview"
	f.get(t, f.staff, path, 200)
	f.get(t, second, path, 200)
	body := fmt.Sprintf(`{"blocked":true,"reason":"shopflow test","code":%q}`, adminauth.TOTPCode(secret, time.Now().Unix()/30))
	f.post(t, admin, "/v1/admin/customers/"+f.staff.id+"/block", body, 200)
	f.check(t, "SELECT blocked_at IS NOT NULL FROM users WHERE id=$1", f.staff.id)
	f.get(t, f.staff, path, 401)
	f.get(t, second, path, 401)
	f.get(t, f.alice, path, 200)
	f.post(t, admin, "/v1/admin/auth/logout", "{}", 200)
	f.get(t, admin, "/v1/admin/auth/me", 401)
}

func (f *shopFlow) walletAndRLS(t *testing.T) {
	a, b := f.campaign(t, "instant", 2), f.campaign(t, "instant", 2)
	f.exec(t, "UPDATE campaigns SET workspace_id=$2 WHERE id=$1", b, f.b)
	f.grant(t, f.buyer, a)
	f.grant(t, f.buyer, b)
	f.grant(t, f.other, b)
	for _, tc := range []struct {
		who flowUser
		ids []string
	}{
		{f.buyer, []string{a, b}}, {f.other, []string{b}}, {f.staff, nil},
	} {
		got := f.get(t, tc.who, "/v1/me/claims", 200).Wallet
		want := map[string]bool{}
		for _, cid := range tc.ids {
			want[cid] = true
		}
		for _, c := range got {
			if !want[c.CampaignID] {
				t.Fatal("unexpected or duplicate wallet entry")
			}
			delete(want, c.CampaignID)
		}
		if len(want) > 0 {
			t.Fatal("missing wallet entry")
		}
	}
	// Count both campaigns together. Only the database role and transaction
	// scope should determine which of the three grants are visible.
	for _, tc := range []struct {
		scope string
		user  bool
		want  int
	}{
		{f.a, false, 1}, {f.b, false, 2}, {f.buyer.id, true, 2}, {f.other.id, true, 1}, {f.staff.id, true, 0},
	} {
		scope := platform.WithWorkspace
		if tc.user {
			scope = platform.WithUser
		}
		err := scope(f.ctx, f.app, tc.scope, func(tx pgx.Tx) error {
			var n int
			err := tx.QueryRow(f.ctx, "SELECT count(*) FROM claims WHERE campaign_id IN ($1,$2)", a, b).Scan(&n)
			if err == nil && n != tc.want {
				return fmt.Errorf("RLS returned %d grants, expected %d", n, tc.want)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
