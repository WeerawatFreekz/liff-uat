package perm

import (
	"os"
	"strings"
	"testing"
)

func TestForShopRole(t *testing.T) {
	own := ForShopRole(ShopOwner, nil)
	for _, d := range ShopDefs {
		if !own.Has(d.Key) {
			t.Errorf("Owner Admin lacks %s", d.Key)
		}
	}
	br := ForShopRole(ShopBranch, []string{"shop.redeem", "shop.team_x", "campaigns.edit"})
	if !br.Has(ShopRedeem) || len(br) != 1 {
		t.Errorf("Branch set = %v, want only shop.redeem (unknown and Admin keys dropped)", br.ShopList())
	}
}

// The Branch role seeded by 0045 must name only shop permissions, and never
// every branch or the team.
func TestBranchSeed(t *testing.T) {
	b, err := os.ReadFile("../migrate/migrations/0045_shop_accounts.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	i := strings.Index(sql, "('shop_branch'")
	j := strings.Index(sql[i:], ");")
	seed := sql[i : i+j]
	for _, bad := range []string{"shop.all_branches", "shop.team"} {
		if strings.Contains(seed, bad) {
			t.Errorf("Branch seed gives %s", bad)
		}
	}
	for _, k := range []string{"shop.overview", "shop.coupons", "shop.redeem"} {
		if !strings.Contains(seed, k) {
			t.Errorf("Branch seed lacks %s", k)
		}
	}
}
