package httpapi

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

// TestOpenShopPin needs a real Postgres (owner role, migrated): SHOP_TEST_DB.
// Everything is done in one transaction that is rolled back.
func TestOpenShopPin(t *testing.T) {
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
	lat, lng := 13.7205, 100.5290
	for name, pin := range map[string]*float64{"no pin": nil, "pinned when approving": &lat} {
		t.Run(name, func(t *testing.T) {
			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			var user, id string
			if err = tx.QueryRow(ctx, `INSERT INTO users (display_name) VALUES ('pin test') RETURNING id::text`).Scan(&user); err != nil {
				t.Fatal(err)
			}
			if err = tx.QueryRow(ctx, `INSERT INTO shop_applications (user_id, shop_name, category, in_place, province, district, terms_version)
				VALUES ($1, 'ร้านทดสอบหมุด', 'food', false, 'กรุงเทพมหานคร', 'สาทร', 'test') RETURNING id::text`, user).Scan(&id); err != nil {
				t.Fatal(err)
			}
			in := approval{Rev: 1, Province: "กรุงเทพมหานคร", District: "สาทร"}
			if pin != nil {
				in.Lat, in.Lng = &lat, &lng
			}
			shop, err := (&Server{}).openShop(ctx, tx, id, in, trialGrant{30, 300}, "test")
			if err != nil {
				t.Fatal(err)
			}
			var kind, district, branch, status string
			var got *float64
			if err = tx.QueryRow(ctx, `SELECT p.kind, p.district, p.lat, b.name, a.status FROM branches b JOIN places p ON p.id = b.place_id
				JOIN shop_applications a ON a.workspace_id = b.workspace_id WHERE b.workspace_id = $1`, shop).Scan(&kind, &district, &got, &branch, &status); err != nil {
				t.Fatal(err)
			}
			if kind != "store" || district != "สาทร" || branch != "เขตสาทร" || status != "approved" || (got == nil) != (pin == nil) {
				t.Errorf("%s %s %q %s lat %v", kind, district, branch, status, got)
			}
		})
	}
}
