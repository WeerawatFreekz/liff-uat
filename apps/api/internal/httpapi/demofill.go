package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// fillText: a sample coupon's conditions and its English and Chinese text
// (showcase/fill.json).
type fillText struct {
	Cond []string `json:"cond"`
	En   fillLang `json:"en"`
	Zh   fillLang `json:"zh"`
}

type fillLang struct {
	Title string   `json:"title"`
	Desc  string   `json:"desc"`
	Cond  []string `json:"cond"`
}

// The lines every sample coupon's conditions end with: real brands, made-up
// offers.
var fillTail = map[string][]string{
	"th": {"ไม่สามารถแลกเปลี่ยนหรือทอนเป็นเงินสดได้", "ข้อมูลตัวอย่างสำหรับทดสอบระบบ ไม่ใช่โปรโมชั่นจริงของแบรนด์"},
	"en": {"Cannot be exchanged for cash.", "Sample data for testing. Not a real promotion of the brand."},
	"zh": {"不可兑换现金。", "测试用示例数据，并非品牌的真实促销。"},
}

// numbered: "1. ...\n2. ..." with the tail lines of that language.
func numbered(lines []string, lang string) string {
	all := append(append([]string{}, lines...), fillTail[lang]...)
	for i, l := range all {
		all[i] = fmt.Sprintf("%d. %s", i+1, l)
	}
	return strings.Join(all, "\n")
}

// detailsOnly: a sample description without the conditions and the sample
// notice written into it before conditions had their own field.
func detailsOnly(desc string) string {
	if i := strings.Index(desc, "\nเงื่อนไข:"); i >= 0 {
		desc = desc[:i]
	}
	var keep []string
	for _, l := range strings.Split(desc, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "* ข้อมูลตัวอย่าง") && !strings.HasPrefix(strings.TrimSpace(l), "ข้อมูลตัวอย่างสำหรับทดสอบ") {
			keep = append(keep, l)
		}
	}
	return strings.TrimSpace(strings.Join(keep, "\n"))
}

type fillFile struct {
	Coupons map[string]fillText            `json:"coupons"`
	Series  map[string]map[string]fillLang `json:"series"`  // name -> en / zh
	Near    map[string]map[string]fillLang `json:"near"`    // name -> en / zh
	Banners map[string]map[string]string   `json:"banners"` // title -> en / zh title
	Shelves map[string]map[string]string   `json:"shelves"` // title -> en / zh title
}

func loadFill() (fillFile, error) {
	var f fillFile
	b, err := showcaseFiles.ReadFile("showcase/fill.json")
	if err != nil {
		return f, err
	}
	return f, json.Unmarshal(b, &f)
}

// The sample notice under a campaign's description, by language.
var fillNotice = map[string]string{
	"en": "* Sample data for testing. Not a real promotion.",
	"zh": "* 测试用示例数据，并非真实促销。",
}

// fillNames gives the rows of table whose column col is key the English and
// Chinese title (and description) that are empty. Returns how many rows
// changed.
func fillNames(ctx context.Context, tx pgx.Tx, table, col, key string, by map[string]fillLang, notice bool) (int, error) {
	rows, err := tx.Query(ctx, `SELECT ctid::text, i18n FROM `+table+` WHERE `+col+` = $1`, key)
	if err != nil {
		return 0, err
	}
	type row struct {
		ctid string
		tr   translations
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.ctid, &x.tr)
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, x := range list {
		if x.tr == nil {
			x.tr = translations{}
		}
		changed := false
		for lang, l := range by {
			w := x.tr[lang]
			if w.Title == "" && l.Title != "" {
				w.Title, changed = l.Title, true
			}
			if w.Description == "" && l.Desc != "" {
				w.Description, changed = l.Desc, true
				if notice {
					w.Description += "\n" + fillNotice[lang]
				}
			}
			x.tr[lang] = w
		}
		if !changed {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE `+table+` SET i18n = $2::jsonb WHERE ctid = $1::tid`, x.ctid, x.tr); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// DemoFillDone: what DemoFill filled.
type DemoFillDone struct{ Conditions, Translated, Names int }

// DemoFill completes the sample coupons (shops demo-*, sample-*) found in
// showcase/fill.json by their Thai title: conditions where there are none
// (taking them and the sample notice out of the description), and English
// and Chinese title, details and conditions where those are empty. Campaigns,
// banners, shelves and "near me" with a name in the file get their English
// and Chinese names where empty. It keeps what is there, deletes nothing and
// can be run again.
func DemoFill(ctx context.Context, db *pgxpool.Pool) (DemoFillDone, error) {
	var done DemoFillDone
	file, err := loadFill()
	if err != nil {
		return done, err
	}
	fill := file.Coupons
	// Campaigns, banners, shelves and "near me" by their Thai name.
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		titles := func(m map[string]map[string]string) map[string]map[string]fillLang {
			out := map[string]map[string]fillLang{}
			for k, v := range m {
				out[k] = map[string]fillLang{"en": {Title: v["en"]}, "zh": {Title: v["zh"]}}
			}
			return out
		}
		for _, t := range []struct {
			table, col string
			names      map[string]map[string]fillLang
			notice     bool
		}{
			{"series_info", "name", file.Series, true},
			{"near_campaign", "name", file.Near, false},
			{"home_banners", "title", titles(file.Banners), false},
			{"home_shelves", "title", titles(file.Shelves), false},
		} {
			for key, by := range t.names {
				n, err := fillNames(ctx, tx, t.table, t.col, key, by, t.notice)
				if err != nil {
					return fmt.Errorf("%s %q: %w", t.table, key, err)
				}
				done.Names += n
			}
		}
		return nil
	})
	if err != nil {
		return done, err
	}
	rows, err := db.Query(ctx, `SELECT c.id::text, c.workspace_id::text, c.title FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id
		WHERE w.slug LIKE 'demo-%' OR w.slug LIKE 'sample-%'`)
	if err != nil {
		return done, err
	}
	type row struct{ id, ws, title string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.id, &x.ws, &x.title)
	})
	if err != nil {
		return done, err
	}
	for _, c := range list {
		f, ok := fill[c.title]
		if !ok {
			continue
		}
		err := platform.WithWorkspace(ctx, db, c.ws, func(tx pgx.Tx) error {
			var desc, cond string
			var tr translations
			if err := tx.QueryRow(ctx, `SELECT description, conditions, i18n FROM campaigns WHERE id = $1 FOR UPDATE`, c.id).
				Scan(&desc, &cond, &tr); err != nil {
				return err
			}
			if cond == "" {
				if _, err := tx.Exec(ctx, `UPDATE campaigns SET description = $2, conditions = $3 WHERE id = $1`,
					c.id, detailsOnly(desc), numbered(f.Cond, "th")); err != nil {
					return err
				}
				done.Conditions++
			}
			if tr == nil {
				tr = translations{}
			}
			changed := false
			for lang, l := range map[string]fillLang{"en": f.En, "zh": f.Zh} {
				w := tr[lang]
				if w.Title == "" && l.Title != "" {
					w.Title, changed = l.Title, true
				}
				if w.Description == "" && l.Desc != "" {
					w.Description, changed = l.Desc, true
				}
				if w.Conditions == "" && len(l.Cond) > 0 {
					w.Conditions, changed = numbered(l.Cond, lang), true
				}
				tr[lang] = w
			}
			if !changed {
				return nil
			}
			done.Translated++
			_, err := tx.Exec(ctx, `UPDATE campaigns SET i18n = $2::jsonb WHERE id = $1`, c.id, tr)
			return err
		})
		if err != nil {
			return done, fmt.Errorf("%s: %w", c.title, err)
		}
	}
	return done, nil
}
