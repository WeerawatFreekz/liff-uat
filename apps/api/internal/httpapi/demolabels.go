package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// demoLabels: a sample promotion for every demo shop's coupons, and provinces
// for the shops we made up (and those whose text or name says where they are).
// Real brands get no invented places.
var demoLabels = []struct {
	series string
	shops  map[string][]string // slug without "demo-" -> provinces; nil = everywhere
}{
	{"ส่งท้ายปี ต้อนรับปีใหม่ 2570", map[string][]string{
		"the-mall": nil, "central": nil, "gourmet-market": nil, "michelin": nil,
		"sweet-moment": {"เชียงใหม่"}, "street-wear": {"กรุงเทพมหานคร"}}},
	{"1 แถม 1 ชวนเพื่อนมาคุ้ม", map[string][]string{
		"starbucks": {"กรุงเทพมหานคร"}, "friday-free-day": nil, "pizza-company": nil, "swensens": nil, "brew-lab": {"เชียงใหม่"}}},
	{"แก้วโปรดคลายร้อน", map[string][]string{
		"cafe-amazon": nil, "chatramue": nil, "after-you": nil, "cha-taiwan": {"สงขลา"}}},
	{"อิ่มคุ้มทั้งแก๊ง", map[string][]string{
		"mk": nil, "bbq-plaza": nil, "kfc": nil, "fuji": nil, "kofuku": nil, "zen": nil,
		"moo-kata": {"ขอนแก่น", "อุดรธานี"}, "baan-mor": {"ขอนแก่น"}, "krua-clean": {"กรุงเทพมหานคร", "นนทบุรี", "สมุทรปราการ"}}},
	{"แลกคะแนนคุ้ม", map[string][]string{
		"gourmet-eats": nil, "downtown": nil, "beauty-buffet": nil, "drpong": nil, "found-found": nil, "harnn": nil,
		"yves-rocher": nil, "iqiyi": nil}},
	{"เที่ยวให้สุด", map[string][]string{
		"centara": nil, "sixt": nil, "avis": nil, "biccamera": nil, "phupha-resort": {"นครราชสีมา"}}},
	{"ดูแลตัวเอง", map[string][]string{
		"watsons": nil, "ram-hero-run": nil, "baibua-spa": {"ภูเก็ต"}, "mue-nuad": {"กรุงเทพมหานคร", "นนทบุรี"},
		"nail-studio": {"ชลบุรี"}, "iron-gym": {"กรุงเทพมหานคร", "ปทุมธานี"}}},
	{"บ้านและครอบครัว", map[string][]string{
		"homepro": nil, "thai-watsadu": nil, "sb-design": nil, "beneat": nil,
		"kids-land": {"ชลบุรี", "ระยอง"}, "happy-paws": {"นนทบุรี"}}},
	{"หนังดีวันหยุด", map[string][]string{
		"major": nil, "sf": nil, "cinema-max": {"กรุงเทพมหานคร", "เชียงใหม่"}}},
}

// LabelDemo gives the demo shops' coupons their sample promotion and
// provinces. It deletes nothing and leaves coupons that already have either.
// Returns how many it changed.
func LabelDemo(ctx context.Context, db *pgxpool.Pool) (int, error) {
	n := 0
	for _, l := range demoLabels {
		for shop, provinces := range l.shops {
			provinces, _ = cleanProvinces(provinces)
			var ws string
			err := db.QueryRow(ctx, `SELECT id::text FROM workspaces WHERE slug = $1`, demoSlugPrefix+shop).Scan(&ws)
			if err == pgx.ErrNoRows {
				continue
			}
			if err != nil {
				return n, err
			}
			if err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
				tag, err := tx.Exec(ctx, `UPDATE campaigns SET series = $2, provinces = $3
					WHERE workspace_id = $1 AND series = '' AND provinces = '{}'`, ws, l.series, provinces)
				n += int(tag.RowsAffected())
				return err
			}); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}
