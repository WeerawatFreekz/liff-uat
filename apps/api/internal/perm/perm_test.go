package perm

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestForRole(t *testing.T) {
	if s := ForRole(SuperAdmin, nil); len(s) != len(AdminDefs) {
		t.Errorf("Super Admin has %d of %d", len(s), len(AdminDefs))
	}
	s := ForRole("support", []string{"customers.view", "admins.manage", "gone.away"})
	if !s.Has(CustomersView) || s.Has(AdminsManage) || len(s) != 1 {
		t.Errorf("support = %v; want only customers.view (super-only and unknown keys dropped)", s)
	}
}

func TestGrantable(t *testing.T) {
	if k, ok := Grantable([]string{"claims.view", "system.pause"}); ok || k != "system.pause" {
		t.Errorf("super-only key accepted: %q %v", k, ok)
	}
	if _, ok := Grantable([]string{"claims.view", "reports.manage"}); !ok {
		t.Error("normal keys refused")
	}
}

// The built-in Operation role in the migration must match the catalog: every
// permission except the Super Admin ones, so nobody gained or lost anything
// when roles replaced owner/operator.
func TestOperatorSeedMatchesCatalog(t *testing.T) {
	b, err := os.ReadFile("../migrate/migrations/0044_roles.sql")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)'operator',\s*'admin',.*?ARRAY\[(.*?)\]`).FindSubmatch(b)
	if m == nil {
		t.Fatal("operator seed not found")
	}
	got := map[string]bool{}
	for _, k := range regexp.MustCompile(`'([a-z._]+)'`).FindAllSubmatch(m[1], -1) {
		got[string(k[1])] = true
	}
	// Not in the seed: owner-only before roles (yet grantable now), or added since 0044.
	ownerOnlyBefore := map[Perm]bool{CustomersDelete: true, ShopsAccounts: true, ShopsActAs: true}
	for _, d := range AdminDefs {
		if got[string(d.Key)] == (d.SuperOnly || ownerOnlyBefore[d.Key]) {
			t.Errorf("%s: in seed = %v, super-only = %v", d.Key, got[string(d.Key)], d.SuperOnly)
		}
		delete(got, string(d.Key))
	}
	if len(got) > 0 {
		t.Errorf("unknown keys in seed: %v", strings.Join(keys(got), ", "))
	}
}

func keys(m map[string]bool) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	return
}
