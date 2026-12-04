package main

import (
	"context"
	"fmt"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/config"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/httpapi"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// demoCLI adds or removes the demo shops (see httpapi.SeedDemo).
func demoCLI(remove bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	n, err := httpapi.SeedDemo(ctx, db, remove)
	if err != nil {
		return err
	}
	if remove {
		fmt.Println("demo shops removed")
	} else {
		fmt.Printf("%d demo campaigns ready; search finds them within a minute (meaning search after the worker embeds them)\n", n)
	}
	return nil
}
