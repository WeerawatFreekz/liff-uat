package httpapi

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// demoShopNames: the English and Chinese names of the sample shops (slug
// demo-*, sample-*), for "ร้านค้า / สาขา". Brands keep their own English
// name; the Chinese is the name the brand uses where it has one, otherwise
// the brand with what it sells.
var demoShopNames = map[string][2]string{
	"demo-after-you":       {"After You", "After You 甜品咖啡馆"},
	"demo-avis":            {"AVIS", "安飞士 AVIS 租车"},
	"demo-baan-mor":        {"Baan Mor Suki Shabu", "班摩 寿喜锅涮涮锅"},
	"demo-baibua-spa":      {"Baibua Spa", "莲叶水疗"},
	"demo-bbq-plaza":       {"Bar B Q Plaza", "Bar B Q Plaza 烧烤广场"},
	"demo-beauty-buffet":   {"Beauty Buffet", "Beauty Buffet 美妆"},
	"demo-beneat":          {"BeNeat", "BeNeat 家政清洁"},
	"demo-biccamera":       {"BicCamera", "必酷 BicCamera"},
	"demo-brew-lab":        {"Brew Lab Coffee", "Brew Lab 咖啡"},
	"demo-cafe-amazon":     {"Café Amazon", "亚马逊咖啡 Café Amazon"},
	"demo-centara":         {"Centara Hotels & Resorts", "盛泰乐酒店及度假村"},
	"demo-central":         {"Central Department Store", "尚泰百货 Central"},
	"demo-cha-taiwan":      {"Taiwan Tea Bar", "台湾茶吧"},
	"demo-chatramue":       {"ChaTraMue", "手标泰茶 ChaTraMue"},
	"demo-cinema-max":      {"Cinema Max", "Cinema Max 影院"},
	"demo-downtown":        {"DOWNTOWN.TH", "DOWNTOWN.TH 服饰"},
	"demo-drpong":          {"Dr.PONG", "Dr.PONG 护肤"},
	"demo-found-found":     {"found & found", "found & found 咖啡"},
	"demo-friday-free-day": {"CHAGEE, Oh! Juice, naisnow", "霸王茶姬 CHAGEE、Oh! Juice、naisnow"},
	"demo-fuji":            {"Fuji Restaurant", "富士日本料理 Fuji"},
	"demo-gourmet-eats":    {"Gourmet Eats", "Gourmet Eats 美食广场"},
	"demo-gourmet-market":  {"Gourmet Market", "Gourmet Market 超市"},
	"demo-happy-paws":      {"Happy Paws Grooming", "Happy Paws 宠物美容"},
	"demo-harnn":           {"HARNN", "HARNN 天然香氛水疗"},
	"demo-homepro":         {"HomePro", "HomePro 家居建材"},
	"demo-iqiyi":           {"iQIYI", "爱奇艺"},
	"demo-iron-gym":        {"Iron Gym", "Iron Gym 健身房"},
	"demo-kfc":             {"KFC", "肯德基"},
	"demo-kids-land":       {"Kids Land Indoor Playground", "Kids Land 室内游乐园"},
	"demo-kofuku":          {"KOFUKU", "KOFUKU 日式料理"},
	"demo-krua-clean":      {"Krua Clean", "健康轻食厨房"},
	"demo-major":           {"Major Cineplex", "Major Cineplex 影城"},
	"demo-michelin":        {"MICHELIN Guide Food Festival", "米其林指南美食节"},
	"demo-mk":              {"MK Restaurants", "MK 火锅餐厅"},
	"demo-moo-kata":        {"Lung Uan Moo Kata", "胖叔泰式烤肉锅"},
	"demo-mue-nuad":        {"Mue Thong Health Massage", "金手健康按摩"},
	"demo-nail-studio":     {"Nail Studio by Fai", "Fai 美甲工作室"},
	"demo-phupha-resort":   {"Phupha Resort Khao Yai", "考艾山崖度假村"},
	"demo-pizza-company":   {"The Pizza Company", "The Pizza Company 比萨"},
	"demo-ram-hero-run":    {"RAM HERO RUN 2027", "RAM HERO RUN 2027 跑步赛"},
	"demo-sb-design":       {"SB Design Square", "SB Design Square 家具"},
	"demo-sf":              {"SF Cinema", "SF 影城"},
	"demo-shop":            {"Demo Shop", "示例商店"},
	"demo-sixt":            {"SIXT", "SIXT 租车"},
	"demo-starbucks":       {"Starbucks", "星巴克"},
	"demo-street-wear":     {"Street Wear BKK", "Street Wear BKK 潮流服饰"},
	"demo-sweet-moment":    {"Sweet Moment Bakery", "Sweet Moment 烘焙"},
	"demo-swensens":        {"Swensen's", "Swensen's 冰淇淋"},
	"demo-tha-suk":         {"Tha Suk Boat Noodles", "塔苏船面"},
	"demo-thai-watsadu":    {"Thai Watsadu", "Thai Watsadu 建材"},
	"demo-the-mall":        {"The Mall Lifestore", "The Mall 购物中心"},
	"demo-watsons":         {"Watsons", "屈臣氏"},
	"demo-yves-rocher":     {"Yves Rocher", "伊夫黎雪 Yves Rocher"},
	"demo-zen":             {"ZEN Japanese Restaurant", "ZEN 日本料理"},
	"sample-bakery":        {"Mae Malee Bakery", "玛丽妈妈烘焙"},
	"sample-cafe":          {"Baan Kafae", "咖啡之家"},
	"sample-fashion":       {"Sabai T-Shirt Shop", "舒适T恤店"},
	"sample-shabu":         {"Mor Ron Shabu", "热锅涮涮锅"},
	"sample-spa":           {"Bai Mai Spa", "绿叶水疗"},
	"sample-tea":           {"Good Bubble Milk Tea", "好珍珠奶茶"},
}

// demoPlaceNames and demoBranchNames: the sample places and branches
// (demolabels.go), by their Thai name.
var demoPlaceNames = map[string][2]string{
	"เดอะมอลล์บางกะปิ": {"The Mall Bangkapi", "The Mall 购物中心 Bangkapi"},
	"เดอะมอลล์บางแค":   {"The Mall Bangkae", "The Mall 购物中心 Bangkae"},
}

var demoBranchNames = map[string][2]string{
	"บางกะปิ": {"Bangkapi", "Bangkapi 分店"},
	"บางแค":   {"Bangkae", "Bangkae 分店"},
}

// demoPlaceTags: tags for sample places that have none.
var demoPlaceTags = map[string][]string{
	"เดอะมอลล์บางกะปิ": {"บางกะปิ", "รามคำแหง"},
	"เดอะมอลล์บางแค":   {"บางแค", "เพชรเกษม"},
}

func demoNames(n [2]string) string {
	b, _ := json.Marshal(map[string]map[string]string{"en": {"title": n[0]}, "zh": {"title": n[1]}})
	return string(b)
}

// demoShopCode: DEMO-STARBUCKS for demo-starbucks, SAMPLE-CAFE for sample-cafe.
func demoShopCode(slug string) string {
	c := strings.ToUpper(slug)
	if rest, ok := strings.CutPrefix(c, "DEMO-"); ok {
		c = "DEMO-" + rest
	}
	if len(c) > 32 {
		c = strings.TrimRight(c[:32], "-")
	}
	return c
}

// DemoShopsDone: what DemoShops filled in.
type DemoShopsDone struct{ Codes, Names, Places, Branches int }

// DemoShops fills the empty fields of the sample shops (slug demo-* or
// sample-*) in "ร้านค้า / สาขา": a shop code where the shop has no code and no
// branch, and English and Chinese names; also the names and tags of the sample
// places and branches. It keeps what is there, deletes nothing, leaves other
// shops alone and can be run again.
func DemoShops(ctx context.Context, db *pgxpool.Pool) (DemoShopsDone, error) {
	var done DemoShopsDone
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text, slug FROM workspaces WHERE slug LIKE 'demo-%' OR slug LIKE 'sample-%' ORDER BY slug`)
		if err != nil {
			return err
		}
		type shop struct{ id, slug string }
		shops, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (shop, error) {
			var s shop
			return s, r.Scan(&s.id, &s.slug)
		})
		if err != nil {
			return err
		}
		for _, s := range shops {
			// A code staff type at the shop. Shops with branches use the branch codes.
			tag, err := tx.Exec(ctx, `
				UPDATE workspaces w SET redeem_code = $2 WHERE w.id = $1 AND w.redeem_code = ''
				AND NOT EXISTS (SELECT 1 FROM branches b WHERE b.workspace_id = w.id)`, s.id, demoShopCode(s.slug))
			if err != nil {
				return err
			}
			done.Codes += int(tag.RowsAffected())
			if n, ok := demoShopNames[s.slug]; ok && n[0] != "" {
				// Each language and field only where it is empty.
				tag, err := tx.Exec(ctx, `
					UPDATE workspaces SET i18n = $2::jsonb || i18n
					  || jsonb_build_object('en', ($2::jsonb -> 'en') || coalesce(i18n -> 'en', '{}'))
					  || jsonb_build_object('zh', ($2::jsonb -> 'zh') || coalesce(i18n -> 'zh', '{}'))
					WHERE id = $1 AND (coalesce(i18n #>> '{en,title}', '') = '' OR coalesce(i18n #>> '{zh,title}', '') = '')`,
					s.id, demoNames(n))
				if err != nil {
					return err
				}
				done.Names += int(tag.RowsAffected())
			}
		}
		for name, n := range demoPlaceNames {
			tag, err := tx.Exec(ctx, `
				UPDATE places SET i18n = $2::jsonb || i18n
				  || jsonb_build_object('en', ($2::jsonb -> 'en') || coalesce(i18n -> 'en', '{}'))
				  || jsonb_build_object('zh', ($2::jsonb -> 'zh') || coalesce(i18n -> 'zh', '{}')),
				  tags = CASE WHEN tags = '{}' THEN $3 ELSE tags END
				WHERE name = $1 AND (coalesce(i18n #>> '{en,title}', '') = '' OR coalesce(i18n #>> '{zh,title}', '') = '' OR tags = '{}')`,
				name, demoNames(n), demoPlaceTags[name])
			if err != nil {
				return err
			}
			done.Places += int(tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		return done, err
	}
	// Branches are closed per shop.
	rows, err := db.Query(ctx, `SELECT DISTINCT b.workspace_id::text FROM branches b JOIN workspaces w ON w.id = b.workspace_id
		WHERE w.slug LIKE 'demo-%' OR w.slug LIKE 'sample-%'`)
	if err != nil {
		return done, err
	}
	shops, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return done, err
	}
	for _, ws := range shops {
		err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			for name, n := range demoBranchNames {
				tag, err := tx.Exec(ctx, `
					UPDATE branches SET i18n = $3::jsonb || i18n
					  || jsonb_build_object('en', ($3::jsonb -> 'en') || coalesce(i18n -> 'en', '{}'))
					  || jsonb_build_object('zh', ($3::jsonb -> 'zh') || coalesce(i18n -> 'zh', '{}'))
					WHERE workspace_id = $1 AND name = $2
					AND (coalesce(i18n #>> '{en,title}', '') = '' OR coalesce(i18n #>> '{zh,title}', '') = '')`, ws, name, demoNames(n))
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
