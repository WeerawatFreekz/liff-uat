package httpapi

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
)

func TestOtherShops(t *testing.T) {
	f := &homeFeed{cards: map[string]homeCard{}}
	for _, c := range []struct {
		id, shop, category, phase string
		pop                       float64
	}{
		{"own", "a", "travel", "open", 99},
		{"same kind as the shop", "b", "drink", "open", 90},
		{"same kind as a coupon of it", "c", "dessert", "open", 80},
		{"spa", "d", "beauty", "open", 10},
		{"spa again", "d", "beauty", "open", 9},
		{"cinema", "e", "lifestyle", "open", 20},
		{"claimed", "f", "fashion", "open", 70},
		{"not open yet", "g", "fashion", "upcoming", 70},
	} {
		f.cards[c.id] = homeCard{ID: c.id, shopID: c.shop, Category: c.category, Phase: c.phase}
		f.cands = append(f.cands, recs.Candidate{ID: c.id, Pop: c.pop})
	}
	p := shopPage{Category: "drink", Coupons: []pageCoupon{{homeCard: homeCard{Category: "dessert"}}}}
	p.ID = "a"
	var got []string
	for _, c := range f.otherShops(p, map[string]bool{"claimed": true}) {
		got = append(got, c.ID)
	}
	if want := []string{"cinema", "spa"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestShopPageInput(t *testing.T) {
	s := &Server{}
	in := shopPageInput{LineOA: " Padaeng ", About: " กาแฟ ", I18n: translations{"en": {Title: "never the name", Description: "Coffee"}}}
	if msg := in.clean(s); msg != "" || in.LineOA != "@padaeng" || in.About != "กาแฟ" || in.I18n["en"] != (words{Description: "Coffee"}) {
		t.Errorf("%q %+v", msg, in)
	}
	for name, bad := range map[string]shopPageInput{
		"long":    {About: strings.Repeat("ก", 301)},
		"line":    {LineOA: "ป้าแดง"},
		"picture": {LogoURL: "javascript:alert(1)"},
		"lang":    {I18n: translations{"fr": {Description: "x"}}},
	} {
		if bad.clean(s) == "" {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestLinkURL(t *testing.T) {
	s := &Server{WebURL: "https://app.test", LiffID: "1-a"}
	for channel, want := range map[string]string{
		"rich_menu": "https://miniapp.line.me/1-a/q/AB", "sign": "https://miniapp.line.me/1-a/q/AB", "facebook": "https://app.test/q/AB",
	} {
		if got := s.linkURL(channel, "AB"); got != want {
			t.Errorf("%s: %s", channel, got)
		}
	}
	s.LiffID = ""
	if got := s.linkURL("sign", "AB"); got != "https://app.test/q/AB" {
		t.Error(got)
	}
}

// TestEnsureLinks needs a real Postgres (owner role, migrated): SHOP_TEST_DB.
// Everything is done in one transaction that is rolled back.
func TestEnsureLinks(t *testing.T) {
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
	var ws, place string
	if err := tx.QueryRow(ctx, `INSERT INTO workspaces (slug, name) VALUES ('shop-link-test', 'link test') RETURNING id::text`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO places (name, province) VALUES ('link test', 'กรุงเทพมหานคร') RETURNING id::text`).Scan(&place); err != nil {
		t.Fatal(err)
	}
	s := &Server{WebURL: "https://app.test"}
	branches := []branchRef{}
	for _, name := range []string{"A", "B"} {
		b := branchRef{Name: name}
		if err := tx.QueryRow(ctx, `INSERT INTO branches (workspace_id, place_id, name, redeem_code) VALUES ($1, $2, $3, $3 || 'x99') RETURNING id::text`, ws, place, name).Scan(&b.ID); err != nil {
			t.Fatal(err)
		}
		branches = append(branches, b)
	}
	ensure := func() (bool, []shopLink) {
		t.Helper()
		have, err := s.openLinks(ctx, tx, ws)
		if err != nil {
			t.Fatal(err)
		}
		made, err := ensureLinks(ctx, tx, ws, branches, have)
		if err != nil {
			t.Fatal(err)
		}
		if have, err = s.openLinks(ctx, tx, ws); err != nil {
			t.Fatal(err)
		}
		return made, have
	}
	if made, l := ensure(); !made || len(l) != 4 { // rich menu, Facebook, two signs
		t.Fatalf("first: %v %+v", made, l)
	}
	if made, l := ensure(); made || len(l) != 4 {
		t.Fatalf("again: %v %d links", made, len(l))
	}
	if _, err := tx.Exec(ctx, `DELETE FROM branches WHERE id = $1`, branches[1].ID); err != nil {
		t.Fatal(err)
	}
	branches = branches[:1]
	if made, l := ensure(); made || len(l) != 3 {
		t.Fatalf("a branch gone: %v %d links", made, len(l))
	}
	var gone int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM shop_links WHERE workspace_id = $1 AND for_branch AND branch_id IS NULL AND closed_at IS NULL`, ws).Scan(&gone); err != nil || gone != 1 {
		t.Errorf("the sign of a branch that is gone should still open the shop: %d %v", gone, err)
	}
}
