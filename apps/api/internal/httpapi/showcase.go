package httpapi

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// Showcase: a Homepage that looks lived in, for UAT and sales demos. Real
// brand names with offers we made up (each says so), pictures we drew
// (scripts/showcase_images.py), banners and shelves. Seeding it first
// deletes every campaign, banner and shelf on the platform, with the
// claims of those campaigns; the shops themselves stay. Never on a
// platform with real customers.

//go:embed showcase/showcase.json showcase/img/*.jpg
var showcaseFiles embed.FS

// showcaseNotice ends every showcase campaign's text: brand names are real,
// the offers are not.
const showcaseNotice = "\n\n* ข้อมูลตัวอย่างสำหรับทดสอบระบบ ไม่ใช่โปรโมชั่นจริงของแบรนด์"

type showcaseData struct {
	Shops []struct {
		Slug, Name string
		Campaigns  []struct {
			Key, Title, Desc, Category, Mode string
			Tags                             []string
			Capacity, Opens, Days            int
		}
	}
	Banners []struct{ Title, Campaign string }
	Shelves []struct {
		Title, Kind string
		Items       []string
	}
}

func loadShowcase() (showcaseData, error) {
	var d showcaseData
	b, err := showcaseFiles.ReadFile("showcase/showcase.json")
	if err != nil {
		return d, err
	}
	return d, json.Unmarshal(b, &d)
}

// ShowcaseCounts: what seeding the showcase would delete.
type ShowcaseCounts struct{ Campaigns, Banners, Shelves int }

func CountForShowcase(ctx context.Context, db *pgxpool.Pool) (ShowcaseCounts, error) {
	var c ShowcaseCounts
	ids, err := workspaceIDs(ctx, db)
	if err != nil {
		return c, err
	}
	for _, ws := range ids {
		var n int
		if err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM campaigns WHERE workspace_id = $1`, ws).Scan(&n)
		}); err != nil {
			return c, err
		}
		c.Campaigns += n
	}
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM home_banners), (SELECT count(*) FROM home_shelves)`).Scan(&c.Banners, &c.Shelves); err != nil {
		return c, err
	}
	return c, nil
}

func workspaceIDs(ctx context.Context, db *pgxpool.Pool) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT id::text FROM workspaces`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// showcasePicture: the picture's address. Uploaded to the bucket when there
// is one; without (a developer's machine) it is kept in the page itself.
func showcasePicture(ctx context.Context, store *images.Store, name string) (string, error) {
	raw, err := showcaseFiles.ReadFile("showcase/img/" + name + ".jpg")
	if err != nil {
		return "", err
	}
	if store == nil {
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw), nil
	}
	img, err := images.Process(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if err := store.Put(ctx, img); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return store.URL(img.Key), nil
}

// SeedShowcase deletes every campaign, banner and shelf, then creates the
// showcase and the search demo shops. It returns how many campaigns it made.
func SeedShowcase(ctx context.Context, db *pgxpool.Pool, store *images.Store) (int, error) {
	data, err := loadShowcase()
	if err != nil {
		return 0, err
	}
	// Pictures first: a failed upload leaves the platform as it was.
	pics := map[string]string{}
	for _, shop := range data.Shops {
		for _, c := range shop.Campaigns {
			if pics[c.Key], err = showcasePicture(ctx, store, c.Key); err != nil {
				return 0, err
			}
		}
	}
	for i := range data.Banners {
		name := fmt.Sprintf("banner-%d", i+1)
		if pics[name], err = showcasePicture(ctx, store, name); err != nil {
			return 0, err
		}
	}

	if _, err := db.Exec(ctx, `DELETE FROM home_shelves`); err != nil { // items go with them
		return 0, err
	}
	if _, err := db.Exec(ctx, `DELETE FROM home_banners`); err != nil {
		return 0, err
	}
	ids, err := workspaceIDs(ctx, db)
	if err != nil {
		return 0, err
	}
	for _, ws := range ids {
		if err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `DELETE FROM campaigns WHERE workspace_id = $1`, ws) // claims and codes go with them
			return err
		}); err != nil {
			return 0, err
		}
	}

	now := time.Now()
	day := 24 * time.Hour
	campaign := map[string]string{} // key -> id
	n := 0
	for _, shop := range data.Shops {
		var wsID string
		if err := db.QueryRow(ctx, `
			INSERT INTO workspaces (slug, name) VALUES ($1, $2)
			ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
			RETURNING id::text`, shop.Slug, shop.Name).Scan(&wsID); err != nil {
			return n, fmt.Errorf("%s: %w", shop.Slug, err)
		}
		err := platform.WithWorkspace(ctx, db, wsID, func(tx pgx.Tx) error {
			for _, c := range shop.Campaigns {
				opens := now.Add(time.Duration(c.Opens) * day)
				if c.Opens < 0 {
					opens = opens.Add(-time.Hour)
				}
				closes := opens.Add(time.Duration(c.Days) * day)
				prefix := strings.ToUpper(strings.ReplaceAll(strings.TrimPrefix(shop.Slug, demoSlugPrefix), "-", ""))
				if len(prefix) > 6 {
					prefix = prefix[:6]
				}
				tags := c.Tags
				if tags == nil {
					tags = []string{}
				}
				var id string
				if err := tx.QueryRow(ctx, `
					INSERT INTO campaigns (workspace_id, title, description, image_url, capacity, opens_at, closes_at, status,
					                       redeem_days, code_mode, code_prefix, code_length, show_on_home, category,
					                       claim_mode, tags)
					VALUES ($1, $2, $3, $4, $5, $6, $7, 'open', 30, 'random', $8, 8, true, $9, $10, $11)
					RETURNING id::text`,
					wsID, c.Title, c.Desc+showcaseNotice, pics[c.Key], c.Capacity, opens, closes, prefix,
					c.Category, c.Mode, tags,
				).Scan(&id); err != nil {
					return fmt.Errorf("%s: %w", c.Key, err)
				}
				if err := rebuildPool(ctx, tx, id, wsID, "random", prefix, 8, c.Capacity, nil); err != nil {
					return err
				}
				campaign[c.Key] = id
				n++
			}
			return nil
		})
		if err != nil {
			return n, fmt.Errorf("%s: %w", shop.Slug, err)
		}
	}

	// The search demo shops too: what docs/search-demo.md shows.
	m, err := SeedDemo(ctx, db, false)
	if err != nil {
		return n, fmt.Errorf("search demo: %w", err)
	}
	n += m

	for i, b := range data.Banners {
		id, ok := campaign[b.Campaign]
		if !ok {
			return n, fmt.Errorf("banner %q: no campaign %q", b.Title, b.Campaign)
		}
		if _, err := db.Exec(ctx, `
			INSERT INTO home_banners (title, image_url, campaign_id, sort, active) VALUES ($1, $2, $3, $4, true)`,
			b.Title, pics[fmt.Sprintf("banner-%d", i+1)], id, i); err != nil {
			return n, fmt.Errorf("banner %q: %w", b.Title, err)
		}
	}
	for i, s := range data.Shelves {
		var shelfID string
		if err := db.QueryRow(ctx, `
			INSERT INTO home_shelves (title, kind, max_items, sort, active) VALUES ($1, $2, 12, $3, true)
			RETURNING id::text`, s.Title, s.Kind, i).Scan(&shelfID); err != nil {
			return n, fmt.Errorf("shelf %q: %w", s.Title, err)
		}
		for j, key := range s.Items {
			id, ok := campaign[key]
			if !ok {
				return n, fmt.Errorf("shelf %q: no campaign %q", s.Title, key)
			}
			if _, err := db.Exec(ctx, `INSERT INTO home_shelf_items (shelf_id, campaign_id, sort) VALUES ($1, $2, $3)`,
				shelfID, id, j); err != nil {
				return n, fmt.Errorf("shelf %q: %w", s.Title, err)
			}
		}
	}
	return n, nil
}
