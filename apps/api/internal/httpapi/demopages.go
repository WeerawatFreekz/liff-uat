package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// pagesData: showcase/pages.json, what the sample shops show on their own
// page. Pictures are in showcase/pages/ (scripts/showcase_images.py --pages):
// <slug>-logo, <slug>-cover and the key of each coupon.
type pagesData struct {
	Shops []struct {
		Slug, Category, Th, En, Zh string
	} `json:"shops"`
	Coupons []struct{ Key, Shop, Title string } `json:"coupons"`
}

func loadPages() (pagesData, error) {
	var d pagesData
	b, err := showcaseFiles.ReadFile("showcase/pages.json")
	if err != nil {
		return d, err
	}
	return d, json.Unmarshal(b, &d)
}

// Ends the words of every sample shop: brand names are real, the rest is not.
var demoAboutNotice = map[string]string{"th": "\n(ข้อมูลตัวอย่าง)", "en": "\n(Sample data)", "zh": "\n（示例数据）"}

// DemoPagesDone: what DemoPages filled.
type DemoPagesDone struct{ Shops, Pictures, Shelves int }

// DemoPages fills the pages of the sample shops: logo, cover, kind of shop and
// a few words in three languages, a picture for their coupons that have none,
// and the row of shops on the Homepage. It fills only what is empty, deletes
// nothing, leaves other shops alone and can be run again.
func DemoPages(ctx context.Context, db *pgxpool.Pool, store *images.Store) (DemoPagesDone, error) {
	var done DemoPagesDone
	data, err := loadPages()
	if err != nil {
		return done, err
	}
	picture := func(name string) (string, error) {
		raw, err := showcaseFiles.ReadFile("showcase/pages/" + name + ".jpg")
		if err != nil {
			return "", err
		}
		return storePicture(ctx, store, name, raw)
	}
	named := map[string]string{} // shop and title of a coupon -> its picture
	for _, c := range data.Coupons {
		named[c.Shop+"\n"+c.Title] = c.Key
	}
	for _, s := range data.Shops {
		var ws, logo, cover string
		err := db.QueryRow(ctx, `SELECT id::text, logo_url, cover_url FROM workspaces WHERE slug = $1`, s.Slug).Scan(&ws, &logo, &cover)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // that sample shop is not here
		} else if err != nil {
			return done, err
		}
		// Pictures before the row: a failed upload leaves the shop as it was.
		if logo == "" {
			if logo, err = picture(s.Slug + "-logo"); err != nil {
				return done, err
			}
		}
		if cover == "" {
			if cover, err = picture(s.Slug + "-cover"); err != nil {
				return done, err
			}
		}
		changed, err := fillShopPage(ctx, db, ws, logo, cover, s.Category, map[string]string{"th": s.Th, "en": s.En, "zh": s.Zh})
		if err != nil {
			return done, fmt.Errorf("%s: %w", s.Slug, err)
		}
		if changed {
			done.Shops++
		}
		type coupon struct{ id, title string }
		var bare []coupon
		if err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT id::text, title FROM campaigns WHERE workspace_id = $1 AND image_url = ''`, ws)
			if err != nil {
				return err
			}
			bare, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (coupon, error) {
				var c coupon
				return c, r.Scan(&c.id, &c.title)
			})
			return err
		}); err != nil {
			return done, err
		}
		for _, c := range bare {
			pic := cover // one somebody added by hand
			if key, ok := named[s.Slug+"\n"+c.title]; ok {
				if pic, err = picture(key); err != nil {
					return done, err
				}
			}
			if err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
				tag, err := tx.Exec(ctx, `UPDATE campaigns SET image_url = $2 WHERE id = $1 AND image_url = ''`, c.id, pic)
				done.Pictures += int(tag.RowsAffected())
				return err
			}); err != nil {
				return done, err
			}
		}
	}
	// The row of shops, right after the first shelf. With no shelves at all the
	// app shows its default ones, which have it.
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var first *int
		var has bool
		if err := tx.QueryRow(ctx, `SELECT min(sort), COALESCE(bool_or(kind = 'shops'), false) FROM home_shelves`).Scan(&first, &has); err != nil || first == nil || has {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE home_shelves SET sort = sort + 1 WHERE sort > $1`, *first); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO home_shelves (title, kind, sort, i18n) VALUES ('ร้านใน SLUXPOP', 'shops', $1, $2::jsonb)`,
			*first+1, demoNames([2]string{"Shops on SLUXPOP", "SLUXPOP 的商家"}))
		done.Shelves = 1
		return err
	})
	return done, err
}

// fillShopPage writes the fields of a shop's page that are empty.
func fillShopPage(ctx context.Context, db *pgxpool.Pool, ws, logo, cover, category string, about map[string]string) (changed bool, err error) {
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var l, c, cat, th string
		var tr translations
		if err := tx.QueryRow(ctx, `SELECT logo_url, cover_url, category, about, i18n FROM workspaces WHERE id = $1 FOR UPDATE`, ws).
			Scan(&l, &c, &cat, &th, &tr); err != nil {
			return err
		}
		fill := func(field *string, with string) {
			if *field == "" && with != "" {
				*field, changed = with, true
			}
		}
		fill(&l, logo)
		fill(&c, cover)
		fill(&cat, category)
		if th == "" { // a shop's own words are not translated by ours
			fill(&th, about["th"]+demoAboutNotice["th"])
			if tr == nil {
				tr = translations{}
			}
			for _, lang := range []string{"en", "zh"} {
				w := tr[lang]
				fill(&w.Description, about[lang]+demoAboutNotice[lang])
				tr[lang] = w
			}
		}
		if !changed {
			return nil
		}
		_, err := tx.Exec(ctx, `UPDATE workspaces SET logo_url = $2, cover_url = $3, category = $4, about = $5, i18n = $6::jsonb WHERE id = $1`,
			ws, l, c, cat, th, tr)
		return err
	})
	return changed, err
}
