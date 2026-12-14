package httpapi

import (
	"context"
	"fmt"
	"time"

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
// provinces, and adds a sample coupon with seats per branch. It deletes nothing
// and leaves coupons that already have a promotion or provinces.
// Returns how many it changed or added.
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
	made, err := demoBranchCoupon(ctx, db)
	if err != nil {
		return n, fmt.Errorf("branch sample: %w", err)
	}
	return n + made, nil
}

// demoBranches: a made-up shop with two branches, to show a coupon with seats
// per branch. Positions are approximate.
var demoBranches = []struct {
	place, province string
	tags            []string
	lat, lng        float64
	name, code      string
	quota           int
}{
	{"เดอะมอลล์บางกะปิ", "กรุงเทพมหานคร", []string{"บางกะปิ", "รามคำแหง"}, 13.766, 100.642, "บางกะปิ", "DEMO-BKP", 100},
	{"เดอะมอลล์บางแค", "กรุงเทพมหานคร", []string{"บางแค", "เพชรเกษม"}, 13.713, 100.408, "บางแค", "DEMO-BKAE", 50},
}

// demoBranchCoupon creates the sample coupon, its shop, branches and places,
// whatever of them is missing. Returns how many coupons it created.
func demoBranchCoupon(ctx context.Context, db *pgxpool.Pool) (int, error) {
	var ws string
	if err := db.QueryRow(ctx, `
		INSERT INTO workspaces (slug, name) VALUES ($1, 'ก๋วยเตี๋ยวเรือท่าสุข')
		ON CONFLICT (slug) DO UPDATE SET slug = EXCLUDED.slug RETURNING id::text`, demoSlugPrefix+"tha-suk").Scan(&ws); err != nil {
		return 0, err
	}
	n := 0
	err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
		var has bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaigns WHERE workspace_id = $1)`, ws).Scan(&has); err != nil || has {
			return err
		}
		var list []branchChoice
		for _, b := range demoBranches {
			if _, err := tx.Exec(ctx, `INSERT INTO places (name, province, tags, lat, lng) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (name) DO NOTHING`, b.place, b.province, b.tags, b.lat, b.lng); err != nil {
				return err
			}
			var id string
			if err := tx.QueryRow(ctx, `INSERT INTO branches (workspace_id, place_id, name, redeem_code)
				SELECT $1::uuid, id, $3, $4 FROM places WHERE name = $2
				ON CONFLICT (workspace_id, name) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`,
				ws, b.place, b.name, b.code).Scan(&id); err != nil {
				return err
			}
			list = append(list, branchChoice{ID: id, Quota: &b.quota})
		}
		total, _, _ := branchSeats(list)
		now := time.Now()
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO campaigns (workspace_id, title, description, capacity, opens_at, closes_at, status, use_minutes,
			                       code_mode, code_prefix, code_length, show_on_home, category, claim_mode, tags, series)
			VALUES ($1, 'คูปอง A: ก๋วยเตี๋ยวเรือ 1 ชาม ฟรี',
			        E'เลือกสาขาที่จะใช้ก่อนกดรับ แต่ละสาขามีจำนวนสิทธิ์ของตัวเอง

ข้อมูลตัวอย่างสำหรับทดสอบระบบ ไม่ใช่โปรโมชั่นจริง',
			        $2, $3, $4, 'open', 43200, 'random', 'DEMO', 8, true, 'food', 'instant', '{}', 'อิ่มคุ้มทั้งแก๊ง')
			RETURNING id::text`, ws, total, now.Add(-time.Hour), now.AddDate(0, 0, 60)).Scan(&id); err != nil {
			return err
		}
		if err := setBranches(ctx, tx, ws, id, list, true); err != nil {
			return err
		}
		n = 1
		return rebuildPool(ctx, tx, id, ws, "random", "DEMO", 8, total, nil)
	})
	return n, err
}
