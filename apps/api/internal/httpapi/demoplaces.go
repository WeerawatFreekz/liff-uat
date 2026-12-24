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
	{"KKC", "เซ็นทรัล ขอนแก่น", "ขอนแก่น", []string{"เมืองขอนแก่น", "ถนนศรีจันทร์"}, 16.4330, 102.8256, 1000, "Central Khon Kaen", "孔敬尚泰"},
	{"UDON", "เซ็นทรัล อุดร", "อุดรธานี", []string{"เมืองอุดรธานี", "ถนนประจักษ์"}, 17.4062, 102.8003, 1000, "Central Udon", "乌隆尚泰"},
	{"HATYAI", "เซ็นทรัล หาดใหญ่", "สงขลา", []string{"หาดใหญ่", "ถนนกาญจนวณิชย์"}, 6.9917, 100.4827, 1000, "Central Hatyai", "合艾尚泰"},
	{"WESTGATE", "เซ็นทรัล เวสต์เกต", "นนทบุรี", []string{"บางใหญ่", "ถนนรัตนาธิเบศร์"}, 13.8769, 100.4115, 1000, "Central WestGate", "尚泰西门"},
	{"RANGSIT", "ฟิวเจอร์พาร์ค รังสิต", "ปทุมธานี", []string{"ธัญบุรี", "รังสิต", "ถนนพหลโยธิน"}, 13.9892, 100.6180, 1000, "Future Park Rangsit", "未来公园兰实"},
	{"RAYONG", "เซ็นทรัล ระยอง", "ระยอง", []string{"เมืองระยอง", "ถนนบางนา-ตราด"}, 12.6975, 101.2677, 1000, "Central Rayong", "罗勇尚泰"},
	{"KHAOYAI", "ถนนธนะรัชต์ เขาใหญ่", "นครราชสีมา", []string{"ปากช่อง", "เขาใหญ่"}, 14.5290, 101.3720, 1000, "Thanarat Road, Khao Yai", "考艾他那叻路"},
	{"BKP", "เดอะมอลล์บางกะปิ", "กรุงเทพมหานคร", []string{"บางกะปิ", "รามคำแหง"}, 13.766, 100.642, 1000, "The Mall Bangkapi", "The Mall 购物中心 Bangkapi"},
	{"BKAE", "เดอะมอลล์บางแค", "กรุงเทพมหานคร", []string{"บางแค", "เพชรเกษม"}, 13.713, 100.408, 1000, "The Mall Bangkae", "The Mall 购物中心 Bangkae"},
}

// demoPlaceKinds: what the sample places are, those that are not malls.
var demoPlaceKinds = map[string]string{"JJ": "market", "NIMMAN": "other", "KHAOYAI": "other"}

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
	"sample-fashion":      {"JJ"},
	"sample-shabu":        {"LADPRAO"},
	"sample-spa":          {"CMFEST"},

	// In the provinces their coupons are for (demoLabels).
	"demo-baan-mor":      {"KKC"},
	"demo-baibua-spa":    {"PHUKET"},
	"demo-brew-lab":      {"NIMMAN", "CMFEST"},
	"demo-cha-taiwan":    {"HATYAI"},
	"demo-cinema-max":    {"LADPRAO", "CMFEST"},
	"demo-happy-paws":    {"WESTGATE"},
	"demo-iron-gym":      {"LADPRAO", "RANGSIT"},
	"demo-kids-land":     {"PATTAYA", "RAYONG"},
	"demo-krua-clean":    {"LADPRAO", "WESTGATE", "MEGA"},
	"demo-moo-kata":      {"KKC", "UDON"},
	"demo-mue-nuad":      {"CTW", "WESTGATE"},
	"demo-nail-studio":   {"PATTAYA"},
	"demo-phupha-resort": {"KHAOYAI"},
	"demo-street-wear":   {"JJ", "CTW"},
	"demo-sweet-moment":  {"NIMMAN"},

	// Made-up branches too. Without: what is online, abroad or an event.
	"demo-avis":            {"PHUKET", "PATTAYA"},
	"demo-beauty-buffet":   {"MEGA", "LADPRAO"},
	"demo-centara":         {"PHUKET", "PATTAYA"},
	"demo-downtown":        {"CTW"},
	"demo-drpong":          {"CTW"},
	"demo-found-found":     {"PARAGON"},
	"demo-friday-free-day": {"CTW"},
	"demo-gourmet-eats":    {"PARAGON"},
	"demo-harnn":           {"PARAGON", "ICONSIAM"},
	"demo-homepro":         {"RANGSIT", "PHUKET"},
	"demo-kofuku":          {"PARAGON"},
	"demo-sb-design":       {"LADPRAO", "WESTGATE"},
	"demo-sixt":            {"PHUKET", "PATTAYA"},
	"demo-thai-watsadu":    {"WESTGATE", "PHUKET"},
	"demo-the-mall":        {"BKP", "BKAE"},
	"demo-yves-rocher":     {"MEGA", "CMFEST"},
	"demo-zen":             {"CTW", "LADPRAO"},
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
			tag, err := tx.Exec(ctx, `INSERT INTO places (name, province, tags, lat, lng, radius_m, i18n, kind) VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8)
				ON CONFLICT (name) DO NOTHING`, p.name, p.province, p.tags, p.lat, p.lng, p.radius, demoNames([2]string{p.en, p.zh}), or(demoPlaceKinds[p.key], "mall"))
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
