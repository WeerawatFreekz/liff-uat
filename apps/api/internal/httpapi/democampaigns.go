package httpapi

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// demoCovers: a picture (showcase/campaigns, scripts/campaign_covers.py) and a
// text for each campaign of demoLabels. The first also gets a banner.
var demoCovers = []struct{ series, picture, text string }{
	{"ส่งท้ายปี ต้อนรับปีใหม่ 2570", "new-year", "รวมส่วนลดและของแถมส่งท้ายปีจากหลายร้าน"},
	{"1 แถม 1 ชวนเพื่อนมาคุ้ม", "bogo", "ชวนเพื่อนมาด้วยกัน ซื้อหนึ่งได้ถึงสอง"},
	{"แก้วโปรดคลายร้อน", "cool-drinks", "ชา กาแฟ และของหวานเย็นๆ ราคาพิเศษ"},
	{"อิ่มคุ้มทั้งแก๊ง", "feast", "ชาบู ปิ้งย่าง และมื้อใหญ่สำหรับทั้งโต๊ะ"},
	{"แลกคะแนนคุ้ม", "points", "ใช้คะแนนที่มีแลกสิทธิพิเศษจากร้านที่ร่วมรายการ"},
	{"เที่ยวให้สุด", "travel", "ที่พัก รถเช่า และส่วนลดสำหรับทริปต่อไป"},
	{"ดูแลตัวเอง", "self-care", "นวด สปา ออกกำลังกาย และของใช้ดูแลตัวเอง"},
	{"บ้านและครอบครัว", "home-family", "ของแต่งบ้าน บริการในบ้าน และกิจกรรมของเด็กๆ"},
	{"หนังดีวันหยุด", "movies", "ตั๋วหนังและป๊อปคอร์นราคาพิเศษ"},
	{"อร่อยระดับมิชลิน", "fine-dining", "ร้านอร่อยที่มิชลินไกด์แนะนำ และเมนูพิเศษจากเชฟ"},
}

const demoCoverNotice = "\n* ข้อมูลตัวอย่างสำหรับทดสอบระบบ ไม่ใช่โปรโมชั่นจริง"

// DemoCampaignsDone: what DemoCampaigns changed.
type DemoCampaignsDone struct{ Covers, Shelves, Banners int }

// DemoCampaigns gives the sample campaigns a picture and a text, and puts them
// on the Homepage: shelves of categories and campaigns on top, and a first
// banner that opens a campaign. It deletes nothing, keeps pictures and texts
// that are there, and adds no shelf or banner of a kind that exists.
func DemoCampaigns(ctx context.Context, db *pgxpool.Pool, store *images.Store) (DemoCampaignsDone, error) {
	var done DemoCampaignsDone
	used, err := usedSeries(ctx, db)
	if err != nil {
		return done, err
	}
	// Pictures first: a failed upload leaves the platform as it was.
	pics := map[string]string{}
	for _, c := range demoCovers {
		if !used[c.series] {
			continue
		}
		raw, err := showcaseFiles.ReadFile("showcase/campaigns/" + c.picture + ".jpg")
		if err != nil {
			return done, err
		}
		if pics[c.series], err = storePicture(ctx, store, c.picture, raw); err != nil {
			return done, err
		}
	}
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		for _, c := range demoCovers {
			if !used[c.series] {
				continue
			}
			tag, err := tx.Exec(ctx, `
				INSERT INTO series_info AS i (name, image_url, description) VALUES ($1, $2, $3)
				ON CONFLICT (name) DO UPDATE SET
				  image_url   = CASE WHEN i.image_url = '' THEN $2 ELSE i.image_url END,
				  description = CASE WHEN i.description = '' THEN $3 ELSE i.description END,
				  updated_at  = now()
				WHERE i.image_url = '' OR i.description = ''`, c.series, pics[c.series], c.text+demoCoverNotice)
			if err != nil {
				return err
			}
			done.Covers += int(tag.RowsAffected())
		}
		if len(pics) == 0 {
			return nil
		}
		// With no shelves at all the app shows its default ones, which have both.
		for _, sh := range []struct{ title, kind string }{{"แคมเปญแนะนำ", "series_cards"}, {"เลือกตามหมวดหมู่", "category_cards"}} {
			tag, err := tx.Exec(ctx, `
				INSERT INTO home_shelves (title, kind, sort)
				SELECT $1, $2, min(sort) - 1 FROM home_shelves
				HAVING count(*) > 0 AND count(*) FILTER (WHERE kind = $2) = 0`, sh.title, sh.kind)
			if err != nil {
				return err
			}
			done.Shelves += int(tag.RowsAffected())
		}
		first := demoCovers[0]
		if !used[first.series] {
			return nil
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO home_banners (title, image_url, target, series, sort)
			SELECT $1, $2, 'series', $1, COALESCE(min(sort), 1) - 1 FROM home_banners
			HAVING count(*) FILTER (WHERE target = 'series') = 0`, first.series, pics[first.series])
		done.Banners = int(tag.RowsAffected())
		return err
	})
	return done, err
}

// usedSeries: the campaigns that have coupons, in any shop.
func usedSeries(ctx context.Context, db *pgxpool.Pool) (map[string]bool, error) {
	ids, err := workspaceIDs(ctx, db)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, ws := range ids {
		if err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT DISTINCT series FROM campaigns WHERE workspace_id = $1 AND series <> ''`, ws)
			if err != nil {
				return err
			}
			names, err := pgx.CollectRows(rows, pgx.RowTo[string])
			for _, n := range names {
				used[n] = true
			}
			return err
		}); err != nil {
			return nil, fmt.Errorf("campaigns of %s: %w", ws, err)
		}
	}
	return used, nil
}
