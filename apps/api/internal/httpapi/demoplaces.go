package httpapi

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// Sample places with positions, and branches of the sample shops at them,
// for trying "ร้านค้า / สาขา", branch coupons and "ใกล้ฉัน" on UAT. Positions
// are approximate (the middle of the mall or area), good enough for testing.
type demoPlace struct {
	key, name, province string
	tags                []string
	lat, lng            float64
	radius              int
	en, zh              string
}

var demoPlaces = []demoPlace{
	{"PARAGON", "สยามพารากอน", "กรุงเทพมหานคร", []string{"ปทุมวัน", "สยาม", "ถนนพระราม 1"}, 13.7462, 100.5347, 1000, "Siam Paragon", "暹罗百丽宫"},
	{"CTW", "เซ็นทรัลเวิลด์", "กรุงเทพมหานคร", []string{"ปทุมวัน", "ราชประสงค์", "ถนนพระราม 1"}, 13.7466, 100.5393, 1000, "centralwOrld", "中央世界"},
	{"ICONSIAM", "ไอคอนสยาม", "กรุงเทพมหานคร", []string{"คลองสาน", "เจริญนคร", "ริมแม่น้ำเจ้าพระยา"}, 13.7266, 100.5103, 1000, "ICONSIAM", "暹罗天地"},
	{"LADPRAO", "เซ็นทรัลลาดพร้าว", "กรุงเทพมหานคร", []string{"จตุจักร", "ห้าแยกลาดพร้าว", "ถนนพหลโยธิน"}, 13.8166, 100.5612, 1000, "Central Ladprao", "尚泰拉抛"},
	{"MEGA", "เมกาบางนา", "สมุทรปราการ", []string{"บางพลี", "บางนา", "ถนนบางนา-ตราด"}, 13.6466, 100.6807, 1000, "Mega Bangna", "Mega 邦纳"},
	{"JJ", "ตลาดนัดจตุจักร", "กรุงเทพมหานคร", []string{"จตุจักร", "หมอชิต", "ตลาดนัด"}, 13.7999, 100.5506, 500, "Chatuchak Weekend Market", "乍都乍周末市场"},
	{"CMFEST", "เซ็นทรัลเฟสติวัล เชียงใหม่", "เชียงใหม่", []string{"เมืองเชียงใหม่", "ฟ้าฮ่าม", "ซุปเปอร์ไฮเวย์"}, 18.8079, 99.0181, 1000, "Central Festival Chiang Mai", "清迈尚泰节日"},
	{"NIMMAN", "ถนนนิมมานเหมินท์", "เชียงใหม่", []string{"เมืองเชียงใหม่", "นิมมาน", "สุเทพ"}, 18.7990, 98.9680, 500, "Nimmanhaemin Road", "宁曼路"},
	{"PHUKET", "เซ็นทรัล ภูเก็ต", "ภูเก็ต", []string{"เมืองภูเก็ต", "วิชิต", "ถนนวิรัชหงส์หยก"}, 7.8916, 98.3683, 1000, "Central Phuket", "普吉尚泰"},
	{"PATTAYA", "เซ็นทรัล พัทยา", "ชลบุรี", []string{"บางละมุง", "พัทยากลาง", "ถนนเลียบชายหาด"}, 12.9349, 100.8833, 1000, "Central Pattaya", "芭提雅尚泰"},
}

// demoShopPlaces: which sample shop has a branch at which place (by key).
var demoShopPlaces = map[string][]string{
	"demo-starbucks":      {"PARAGON", "CTW", "ICONSIAM", "CMFEST", "PHUKET"},
	"demo-cafe-amazon":    {"MEGA", "JJ", "NIMMAN", "PATTAYA"},
	"demo-mk":             {"LADPRAO", "MEGA", "CMFEST", "PHUKET", "PATTAYA"},
	"demo-kfc":            {"LADPRAO", "ICONSIAM", "MEGA"},
	"demo-watsons":        {"PARAGON", "CTW", "LADPRAO", "PATTAYA"},
	"demo-after-you":      {"PARAGON", "ICONSIAM", "CMFEST"},
	"demo-swensens":       {"CTW", "MEGA", "PHUKET"},
	"demo-chatramue":      {"JJ", "CTW", "MEGA"},
	"demo-central":        {"CTW", "LADPRAO", "CMFEST", "PATTAYA"},
	"demo-major":          {"PARAGON", "ICONSIAM", "MEGA"},
	"demo-sf":             {"CTW", "LADPRAO"},
	"demo-bbq-plaza":      {"LADPRAO", "MEGA"},
	"demo-pizza-company":  {"LADPRAO", "PATTAYA"},
	"demo-fuji":           {"PARAGON", "CTW"},
	"demo-gourmet-market": {"PARAGON", "ICONSIAM"},
	"sample-cafe":         {"NIMMAN"},
	"sample-tea":          {"JJ", "CTW"},
	"sample-bakery":       {"JJ"},
}

// DemoPlacesDone: what DemoPlaces added.
type DemoPlacesDone struct{ Places, Positions, Branches int }

// DemoPlaces adds the sample places that are missing, gives sample places
// with no position theirs, and adds the branches of the sample shops (slug
// demo-*, sample-*) that are missing. It keeps what is there, deletes
// nothing, skips shops that do not exist and can be run again.
func DemoPlaces(ctx context.Context, db *pgxpool.Pool) (DemoPlacesDone, error) {
	var done DemoPlacesDone
	ids := map[string]string{} // key -> place id
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		for _, p := range demoPlaces {
			tag, err := tx.Exec(ctx, `INSERT INTO places (name, province, tags, lat, lng, radius_m, i18n) VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
				ON CONFLICT (name) DO NOTHING`, p.name, p.province, p.tags, p.lat, p.lng, p.radius, demoNames([2]string{p.en, p.zh}))
			if err != nil {
				return err
			}
			done.Places += int(tag.RowsAffected())
			var id string
			if err := tx.QueryRow(ctx, `SELECT id::text FROM places WHERE name = $1`, p.name).Scan(&id); err != nil {
				return err
			}
			ids[p.key] = id
		}
		// The two older sample places (demolabels.go), if made without a position.
		for _, b := range demoBranches {
			tag, err := tx.Exec(ctx, `UPDATE places SET lat = $2, lng = $3 WHERE name = $1 AND lat IS NULL`, b.place, b.lat, b.lng)
			if err != nil {
				return err
			}
			done.Positions += int(tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		return done, err
	}
	names := map[string]demoPlace{}
	for _, p := range demoPlaces {
		names[p.key] = p
	}
	for slug, keys := range demoShopPlaces {
		var ws string
		err := db.QueryRow(ctx, `SELECT id::text FROM workspaces WHERE slug = $1`, slug).Scan(&ws)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		} else if err != nil {
			return done, err
		}
		err = platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			for _, k := range keys {
				p := names[k]
				code := demoBranchCode(slug, k)
				tag, err := tx.Exec(ctx, `INSERT INTO branches (workspace_id, place_id, name, redeem_code, i18n)
					SELECT $1, $2, $3, $4, $5::jsonb
					WHERE NOT EXISTS (SELECT 1 FROM branches WHERE workspace_id = $1 AND (name = $3 OR redeem_code = $4 OR place_id = $2))
					  AND NOT EXISTS (SELECT 1 FROM workspaces WHERE id = $1 AND redeem_code = $4)`,
					ws, ids[k], p.name, code, demoNames([2]string{p.en, p.en + " 分店"}))
				if err != nil {
					return err
				}
				done.Branches += int(tag.RowsAffected())
			}
			return nil
		})
		if err != nil {
			return done, err
		}
	}
	return done, nil
}

// demoBranchCode: STARBUCKS-PARAGON for demo-starbucks at PARAGON.
func demoBranchCode(slug, key string) string {
	s := strings.ToUpper(slug)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "DEMO-"), "SAMPLE-")
	c := s + "-" + key
	if len(c) > 32 {
		c = c[:32]
	}
	return c
}
