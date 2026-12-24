package httpapi

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// Demo shops and campaigns for showing what search can do (UAT / sales demos).
// Texts are written the way a shop would write them, with few tags, so that
// finding them by a typo, the English keyboard, a synonym or a whole sentence
// is the search's work, not a keyword planted for it. The cases each one is
// meant to answer are in docs/search-demo.md.
type demoCampaign struct {
	title, desc, category string
	tags                  []string
}

type demoShop struct {
	slug, name string
	campaigns  []demoCampaign
}

const demoSlugPrefix = "demo-"

var demoShops = []demoShop{
	{"demo-baibua-spa", "ใบบัว สปา", []demoCampaign{{
		"นวดน้ำมันอโรมา 60 นาที ลด 40%",
		"ผ่อนคลายความเหนื่อยล้าจากวันทำงานหนัก ด้วยน้ำมันหอมระเหยลาเวนเดอร์ ห้องส่วนตัวเงียบสงบ เปิดเพลงเบา ๆ ให้หลับสบาย",
		"beauty", []string{"อโรมา"},
	}}},
	{"demo-mue-nuad", "มือทอง นวดเพื่อสุขภาพ", []demoCampaign{{
		"นวดคอ บ่า ไหล่ 30 นาที ฟรี",
		"แก้อาการตึงคอ ปวดบ่า ปวดหลัง จากการนั่งหน้าคอมพิวเตอร์นาน ๆ โดยหมอนวดที่ผ่านการอบรม",
		"beauty", nil,
	}}},
	{"demo-brew-lab", "Brew Lab Coffee", []demoCampaign{{
		"อเมริกาโน่เย็น ซื้อ 1 แถม 1",
		"เมล็ดคั่วกลางจากดอยช้าง หอมเข้ม ปลุกความสดชื่นยามเช้า ร้านมีปลั๊กไฟและ Wi-Fi นั่งทำงานได้ทั้งวัน",
		"drink", nil,
	}}},
	{"demo-cha-taiwan", "ไต้หวันทีบาร์", []demoCampaign{{
		"ชานมไข่มุกบราวน์ชูการ์ ลด 50%",
		"ไข่มุกเคี่ยวสดทุกชั่วโมง หนึบนุ่ม หวานหอมน้ำตาลทรายแดง เลือกระดับความหวานได้",
		"drink", nil,
	}}},
	{"demo-moo-kata", "หมูกระทะลุงอ้วน", []demoCampaign{{
		"บุฟเฟ่ต์หมูกระทะ มา 4 จ่าย 3",
		"ปาร์ตี้กับเพื่อน ๆ หลังเลิกงาน หมูหมักสูตรเด็ด น้ำจิ้มซีฟู้ดรสจัดจ้าน เปิดถึงเที่ยงคืน",
		"food", nil,
	}}},
	{"demo-baan-mor", "บ้านหม้อ สุกี้ชาบู", []demoCampaign{{
		"ชาบูน้ำซุปดำ ลด 100 บาท เมื่อทานครบ 500",
		"เนื้อวัวสไลซ์บาง ผักสดจากฟาร์ม น้ำซุปเข้มข้นเคี่ยว 12 ชั่วโมง",
		"food", []string{"shabu"},
	}}},
	{"demo-sweet-moment", "Sweet Moment Bakery", []demoCampaign{{
		"เค้กช็อกโกแลต 1 ปอนด์ ลด 20%",
		"ของขวัญวันเกิดหรือวันครบรอบ เขียนชื่อและข้อความบนหน้าเค้กฟรี เซอร์ไพรส์คนพิเศษ สั่งล่วงหน้า 1 วัน",
		"dessert", nil,
	}}},
	{"demo-iron-gym", "Iron Gym", []demoCampaign{{
		"ทดลองเข้าฟิตเนสฟรี 7 วัน",
		"มีเทรนเนอร์ช่วยวางโปรแกรม เครื่องคาร์ดิโอและเวทครบ เหมาะกับคนอยากลดน้ำหนัก ลดพุง กระชับหุ่น",
		"lifestyle", nil,
	}}},
	{"demo-krua-clean", "ครัวคลีน", []demoCampaign{{
		"ข้าวกล่องคลีน อกไก่ ลด 25%",
		"แคลอรีต่ำ โปรตีนสูง ไม่ใส่ผงชูรส เหมาะกับคนคุมอาหารและคนออกกำลังกาย",
		"food", nil,
	}}},
	{"demo-phupha-resort", "ภูผา รีสอร์ท เขาใหญ่", []demoCampaign{{
		"ห้องพักวิวภูเขา ลด 30% วันธรรมดา",
		"อากาศเย็นสบายตลอดปี ใกล้อุทยานแห่งชาติ พาครอบครัวมาพักผ่อนสูดอากาศบริสุทธิ์ รวมอาหารเช้า",
		"travel", nil,
	}}},
	{"demo-nail-studio", "Nail Studio by Fai", []demoCampaign{{
		"ทาเจลสีพื้น ฟรีเพ้นท์ลาย 2 นิ้ว",
		"สีเจลติดทนนาน 3 สัปดาห์ มีสีพาสเทลและกากเพชรให้เลือกกว่า 200 สี",
		"beauty", []string{"เล็บเจล"},
	}}},
	{"demo-kids-land", "Kids Land สวนสนุกในร่ม", []demoCampaign{{
		"บัตรเข้าเล่น เด็กเข้าฟรี 1 คน",
		"สไลเดอร์ บ่อบอล บ้านลม เล่นได้ทั้งวัน ในห้องแอร์ปลอดภัย ผู้ปกครองนั่งพักดูได้",
		"lifestyle", nil,
	}}},
	{"demo-happy-paws", "Happy Paws Grooming", []demoCampaign{{
		"อาบน้ำตัดขนสุนัข ลด 30%",
		"ช่างตัดขนมีประสบการณ์ ดูแลน้องหมาน้องแมวอย่างอ่อนโยน มีบริการรับส่งถึงบ้าน",
		"other", nil,
	}}},
	{"demo-cinema-max", "Cinema Max", []demoCampaign{{
		"ตั๋วหนัง 2 ที่นั่ง 199 บาท",
		"ฉายภาพยนตร์เรื่องใหม่ทุกสัปดาห์ ที่นั่งคู่สำหรับคู่รัก รับป๊อปคอร์นฟรี 1 ถัง",
		"lifestyle", nil,
	}}},
	{"demo-street-wear", "Street Wear BKK", []demoCampaign{{
		"เสื้อยืดและกางเกงขาสั้น ลด 50% ทั้งร้าน",
		"ผ้าคอตตอนใส่สบาย ระบายอากาศดี สีสันสดใส ใส่เที่ยวทะเลหรือเดินห้างก็ได้",
		"fashion", nil,
	}}},
}

// demoAliases: how people write the demo brands in Thai. A brand's Thai
// name is an alias the admin adds (การค้นหา > กลุ่มคำ); these show how.
var demoAliases = [][]string{
	{"brew lab", "บรูแล็บ", "บรูแลบ", "บรู แล็บ"},
	{"iron gym", "ไอรอน", "ไอรอนยิม", "ไอร่อน"},
}

// SeedDemo creates (or recreates) the demo shops and their campaigns, open
// from now for 60 days. Running it again replaces them, claims included.
// With remove, it deletes them instead. Returns how many campaigns exist after.
func SeedDemo(ctx context.Context, db *pgxpool.Pool, remove bool) (int, error) {
	if remove {
		if _, err := db.Exec(ctx, `DELETE FROM workspaces WHERE slug LIKE $1`, demoSlugPrefix+"%"); err != nil {
			return 0, err
		}
		if _, err := db.Exec(ctx, `DELETE FROM users WHERE id IN `+demoBadgeUsers); err != nil { // of -demo-badges
			return 0, err
		}
		for _, words := range demoAliases {
			if _, err := db.Exec(ctx, `DELETE FROM search_synonyms WHERE words = $1`, words); err != nil {
				return 0, err
			}
		}
		return 0, nil
	}
	for _, words := range demoAliases {
		if _, err := db.Exec(ctx, `
			INSERT INTO search_synonyms (words, kind)
			SELECT $1::text[], 'same'
			WHERE NOT EXISTS (SELECT 1 FROM search_synonyms WHERE $1::text[] && words)`, words); err != nil {
			return 0, fmt.Errorf("aliases: %w", err)
		}
	}
	now := time.Now()
	n := 0
	for _, shop := range demoShops {
		var wsID string
		if err := db.QueryRow(ctx, `
			INSERT INTO workspaces (slug, name) VALUES ($1, $2)
			ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
			RETURNING id::text`, shop.slug, shop.name).Scan(&wsID); err != nil {
			return n, fmt.Errorf("%s: %w", shop.slug, err)
		}
		err := platform.WithWorkspace(ctx, db, wsID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `DELETE FROM campaigns WHERE workspace_id = $1`, wsID); err != nil {
				return err
			}
			for _, c := range shop.campaigns {
				tags := c.tags
				if tags == nil {
					tags = []string{}
				}
				var id string
				if err := tx.QueryRow(ctx, `
					INSERT INTO campaigns (workspace_id, title, description, capacity, opens_at, closes_at, status,
					                       use_minutes, code_mode, code_prefix, code_length, show_on_home, category,
					                       claim_mode, tags)
					VALUES ($1, $2, $3, 200, $4, $5, 'open', 43200, 'random', 'DEMO', 8, true, $6, 'instant', $7)
					RETURNING id::text`,
					wsID, c.title, c.desc, now.Add(-time.Hour), now.AddDate(0, 0, 60), c.category, tags,
				).Scan(&id); err != nil {
					return err
				}
				if err := rebuildPool(ctx, tx, id, wsID, "random", "DEMO", 8, 200, nil); err != nil {
					return err
				}
				n++
			}
			return nil
		})
		if err != nil {
			return n, fmt.Errorf("%s: %w", shop.slug, err)
		}
	}
	if _, err := LabelDemo(ctx, db); err != nil { // the showcase's shops too, when it called this
		return n, fmt.Errorf("labels: %w", err)
	}
	return n, nil
}
