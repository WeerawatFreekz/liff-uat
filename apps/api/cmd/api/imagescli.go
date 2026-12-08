package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/config"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// imagesImport copies every campaign and banner picture that is still a link
// to another site into our bucket, and points the row at the copy. Safe to
// run again: pictures already in the bucket are skipped, and a picture that
// cannot be fetched keeps its old link and is reported.
func imagesImport() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	store := imageStore(cfg)
	if store == nil {
		return errors.New("image uploads are not set up (R2_BUCKET is empty)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	// Campaigns sit behind Row-Level Security: read and change them one
	// workspace at a time. Banners and series_info are platform-wide.
	wsIDs, err := queryStrings(ctx, db, `SELECT id::text FROM workspaces`)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var links []string
	add := func(list []string) {
		for _, u := range list {
			if u != "" && !store.Owns(u) && !seen[u] {
				seen[u] = true
				links = append(links, u)
			}
		}
	}
	for _, ws := range wsIDs {
		err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
			list, err := queryStrings(ctx, tx, `SELECT DISTINCT image_url FROM campaigns WHERE image_url <> ''`)
			add(list)
			return err
		})
		if err != nil {
			return err
		}
	}
	banners, err := queryStrings(ctx, db, `SELECT image_url FROM home_banners WHERE image_url <> ''
		UNION SELECT image_url FROM series_info WHERE image_url <> ''`)
	if err != nil {
		return err
	}
	add(banners)

	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" || len(via) > 3 {
				return errors.New("redirect refused")
			}
			return nil
		},
	}
	failed := 0
	for _, link := range links {
		newURL, err := copyImage(ctx, client, store, link)
		if err != nil {
			failed++
			fmt.Printf("FAIL %s: %v\n", link, err)
			continue
		}
		var campaigns int64
		for _, ws := range wsIDs {
			err := platform.WithWorkspace(ctx, db, ws, func(tx pgx.Tx) error {
				tag, err := tx.Exec(ctx, `UPDATE campaigns SET image_url = $2 WHERE image_url = $1`, link, newURL)
				campaigns += tag.RowsAffected()
				return err
			})
			if err != nil {
				return err
			}
		}
		b, err := db.Exec(ctx, `UPDATE home_banners SET image_url = $2 WHERE image_url = $1`, link, newURL)
		if err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `UPDATE series_info SET image_url = $2 WHERE image_url = $1`, link, newURL); err != nil {
			return err
		}
		fmt.Printf("OK   %s -> %s (%d campaigns, %d banners)\n", link, newURL, campaigns, b.RowsAffected())
	}
	fmt.Printf("\n%d links, %d copied, %d failed\n", len(links), len(links)-failed, failed)
	if failed > 0 {
		return fmt.Errorf("%d pictures could not be copied; upload them in the admin console", failed)
	}
	return nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func queryStrings(ctx context.Context, q querier, sql string) ([]string, error) {
	rows, err := q.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func copyImage(ctx context.Context, client *http.Client, store *images.Store, link string) (string, error) {
	if !strings.HasPrefix(link, "https://") {
		return "", errors.New("not an https link")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "platform-image-import/1.0") // some hosts refuse requests without one
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, images.MaxBytes+1))
	if err != nil {
		return "", err
	}
	img, err := images.Process(data)
	if err != nil {
		return "", err
	}
	if err := store.Put(ctx, img); err != nil {
		return "", err
	}
	return store.URL(img.Key), nil
}
