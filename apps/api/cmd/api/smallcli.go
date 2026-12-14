package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/config"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
)

// imagesSmall makes the small copy of the pictures stored before there was
// one. Safe to run again: it adds what is missing, and changes or deletes nothing.
func imagesSmall() error {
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
	return addSmall(ctx, store, &http.Client{Timeout: 20 * time.Second})
}

func addSmall(ctx context.Context, store *images.Store, client *http.Client) error {
	keys, err := store.List(ctx, images.Prefix)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, k := range keys {
		have[k] = true
	}
	added, failed, before, after := 0, 0, 0, 0
	for _, key := range keys {
		if strings.Contains(key, "-640.") || have[images.SmallKey(key)] {
			continue
		}
		data, err := fetchStored(ctx, client, store.URL(key))
		var small images.Image
		if err == nil {
			small, err = images.SmallCopy(data, key)
		}
		if err == nil {
			err = store.Put(ctx, small)
		}
		if err != nil {
			failed++
			fmt.Printf("FAIL %s: %v\n", key, err)
			continue
		}
		added, before, after = added+1, before+len(data), after+len(small.Data)
	}
	fmt.Printf("%d small copies added (%d KB -> %d KB), %d failed\n", added, before/1024, after/1024, failed)
	if failed > 0 {
		return fmt.Errorf("%d pictures have no small copy; the app shows the full picture for them", failed)
	}
	return nil
}

func fetchStored(ctx context.Context, client *http.Client, link string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, images.MaxBytes+1))
}
