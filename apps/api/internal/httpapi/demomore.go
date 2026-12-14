package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// moreData: showcase/more.json, sample coupons for words people search
// that had none.
type moreData struct {
	Series map[string]struct {
		Desc string   `json:"desc"`
		En   fillLang `json:"en"`
		Zh   fillLang `json:"zh"`
	} `json:"series"`
	Coupons []struct {
		Key, Shop, Series, Title, Category, Desc, Mode string
		Tags                                           []string
		Capacity, Opens, Days                          int
		Cond                                           []string
		En, Zh                                         fillLang
	} `json:"coupons"`
}

// DemoMoreDone: what DemoMore changed.
type DemoMoreDone struct {
	Coupons, Renewed int
	Places           DemoPlacesDone
	Campaigns        DemoCampaignsDone
}

// DemoMore makes the sample data ready to show (UAT only): it adds the
// coupons of showcase/more.json to the sample shops that do not have them
// yet (with conditions, English and Chinese, a picture and a campaign),
// opens again for 30 days the sample coupons that have ended, and gives the
// sample shops their branches at the sample places, and the campaigns their
// cover pictures. It deletes nothing and
// can be run again.
func DemoMore(ctx context.Context, db *pgxpool.Pool, store *images.Store) (DemoMoreDone, error) {
	var done DemoMoreDone
	b, err := showcaseFiles.ReadFile("showcase/more.json")
	if err != nil {
		return done, err
	}
	var data moreData
	if err := json.Unmarshal(b, &data); err != nil {
		return done, err
	}
	// A campaign named in the file: its text and translations, where it has none.
	for name, s := range data.Series {
		tr := translations{"en": {Title: s.En.Title, Description: s.En.Desc}, "zh": {Title: s.Zh.Title, Description: s.Zh.Desc}}
		if _, err := db.Exec(ctx, `INSERT INTO series_info (name, description, i18n) VALUES ($1, $2, $3::jsonb) ON CONFLICT (name) DO NOTHING`,
			name, s.Desc+demoCoverNotice, tr); err != nil {
			return done, fmt.Errorf("campaign %q: %w", name, err)
		}
	}
	now := time.Now()
	day := 24 * time.Hour
	for _, c := range data.Coupons {
		var ws string
		err := db.QueryRow(ctx, `SELECT id::text FROM workspaces WHERE slug = $1`, c.Shop).Scan(&ws)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // that sample shop is not here
		} else if err != nil {
			return done, err
		}
		var has bool
		if err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM campaigns WHERE workspace_id = $1 AND title = $2)`, ws, c.Title).Scan(&has)
		}); err != nil {
			return done, err
		}
		if has {
			continue
		}
		raw, err := showcaseFiles.ReadFile("showcase/img/" + c.Key + ".jpg")
		if err != nil {
			return done, err
		}
		pic, err := storePicture(ctx, store, c.Key, raw) // before the row: a failed upload adds nothing
		if err != nil {
			return done, err
		}
		opens := now.Add(time.Duration(c.Opens) * day)
		if c.Opens < 0 {
			opens = opens.Add(-time.Hour)
		}
		closes := opens.Add(time.Duration(c.Days) * day)
		prefix := strings.ToUpper(strings.ReplaceAll(strings.TrimPrefix(c.Shop, demoSlugPrefix), "-", ""))
		if len(prefix) > 6 {
			prefix = prefix[:6]
		}
		tr := translations{
			"en": {Title: c.En.Title, Description: c.En.Desc, Conditions: numbered(c.En.Cond, "en")},
			"zh": {Title: c.Zh.Title, Description: c.Zh.Desc, Conditions: numbered(c.Zh.Cond, "zh")},
		}
		err = platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			var id string
			if err := tx.QueryRow(ctx, `
				INSERT INTO campaigns (workspace_id, title, description, conditions, image_url, capacity, opens_at, closes_at, status,
				                       use_minutes, code_mode, code_prefix, code_length, show_on_home, category, claim_mode, tags, series, i18n)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'open', 43200, 'random', $9, 8, true, $10, $11, $12, $13, $14::jsonb)
				RETURNING id::text`,
				ws, c.Title, c.Desc, numbered(c.Cond, "th"), pic, c.Capacity, opens, closes, prefix,
				c.Category, c.Mode, c.Tags, c.Series, tr).Scan(&id); err != nil {
				return err
			}
			return rebuildPool(ctx, tx, id, ws, "random", prefix, 8, c.Capacity, nil)
		})
		if err != nil {
			return done, fmt.Errorf("%s: %w", c.Key, err)
		}
		done.Coupons++
	}
	// Sample coupons that have ended: open again, so the showcase is whole.
	ids, err := sampleWorkspaces(ctx, db)
	if err != nil {
		return done, err
	}
	for _, ws := range ids {
		if err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `UPDATE campaigns SET closes_at = now() + interval '30 days'
				WHERE workspace_id = $1 AND status = 'open' AND closes_at < now() + interval '1 day' AND granted_count < capacity`, ws)
			done.Renewed += int(tag.RowsAffected())
			return err
		}); err != nil {
			return done, err
		}
	}
	if done.Places, err = DemoPlaces(ctx, db); err != nil {
		return done, fmt.Errorf("places: %w", err)
	}
	// A new campaign's cover picture (keeps those that are there).
	if done.Campaigns, err = DemoCampaigns(ctx, db, store); err != nil {
		return done, fmt.Errorf("campaigns: %w", err)
	}
	return done, nil
}

func sampleWorkspaces(ctx context.Context, db *pgxpool.Pool) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT id::text FROM workspaces WHERE slug LIKE 'demo-%' OR slug LIKE 'sample-%'`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
