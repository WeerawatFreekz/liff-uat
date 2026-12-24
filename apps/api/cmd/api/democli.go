package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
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

// labelDemoCLI adds sample promotions, provinces and a coupon with branches (see httpapi.LabelDemo).
func labelDemoCLI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	n, err := httpapi.LabelDemo(ctx, db)
	if err != nil {
		return err
	}
	fmt.Printf("%d demo coupons got a sample promotion or were added; coupons that had one were left alone\n", n)
	return nil
}

// demoCampaignsCLI gives the sample campaigns pictures and puts them on the
// Homepage (see httpapi.DemoCampaigns).
func demoCampaignsCLI() error {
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
	store := imageStore(cfg)
	done, err := httpapi.DemoCampaigns(ctx, db, store)
	if err != nil {
		return err
	}
	fmt.Printf("%d campaigns got a sample picture or text, %d shelves and %d banners added; the Homepage shows them within 15 seconds\n",
		done.Covers, done.Shelves, done.Banners)
	if store == nil {
		fmt.Println("no picture bucket set (R2_BUCKET): the pictures show only in the development app")
	}
	return nil
}

// showcaseCLI deletes every campaign, banner and shelf, then fills the
// Homepage with the showcase (see httpapi.SeedShowcase). It says what it
// will delete and goes on only when "DELETE" is typed: run it with a
// terminal (docker compose exec api /app/api -seed-showcase).
func showcaseCLI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	c, err := httpapi.CountForShowcase(ctx, db)
	if err != nil {
		return err
	}
	store := imageStore(cfg)
	where := "kept in the pages (no picture bucket set)"
	if store != nil {
		where = "uploaded to " + cfg.ImageURL
	}
	fmt.Printf("This deletes ALL %d campaigns (with their claims and codes), %d banners and %d shelves,\n", c.Campaigns, c.Banners, c.Shelves)
	fmt.Printf("then adds the showcase shops, campaigns, banners and shelves. Pictures: %s.\n", where)
	fmt.Print(`Type DELETE to go on: `)
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.TrimSpace(answer) != "DELETE" {
		return fmt.Errorf("nothing changed")
	}
	n, err := httpapi.SeedShowcase(ctx, db, store)
	if err != nil {
		return err
	}
	fmt.Printf("%d campaigns ready, with banners and shelves; search finds them within a minute\n", n)
	return nil
}

// demoShopsCLI fills the empty fields of the sample shops (see httpapi.DemoShops).
func demoShopsCLI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	done, err := httpapi.DemoShops(ctx, db)
	if err != nil {
		return err
	}
	fmt.Printf("sample shops: %d got a shop code, %d got English/Chinese names; %d places and %d branches filled; nothing else changed\n",
		done.Codes, done.Names, done.Places, done.Branches)
	return nil
}

// demoPlacesCLI adds sample places with positions and branches (see httpapi.DemoPlaces).
func demoPlacesCLI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	done, err := httpapi.DemoPlaces(ctx, db)
	if err != nil {
		return err
	}
	fmt.Printf("sample places: %d added, %d got a position; %d branches added; nothing else changed\n", done.Places, done.Positions, done.Branches)
	return nil
}

// demoFillCLI completes the sample coupons' text (see httpapi.DemoFill).
func demoFillCLI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	done, err := httpapi.DemoFill(ctx, db)
	if err != nil {
		return err
	}
	fmt.Printf("sample coupons: %d got conditions, %d got English/Chinese text; %d campaigns, banners and shelves got English/Chinese names; nothing else changed\n",
		done.Conditions, done.Translated, done.Names)
	return nil
}

// demoMoreCLI adds the extra sample coupons and reopens ended ones (see
// httpapi.DemoMore).
func demoMoreCLI() error {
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
	store := imageStore(cfg)
	done, err := httpapi.DemoMore(ctx, db, store)
	if err != nil {
		return err
	}
	fmt.Printf("%d sample coupons added, %d ended ones open again for 30 days, %d sample branches added, %d campaign covers added; nothing deleted\n",
		done.Coupons, done.Renewed, done.Places.Branches, done.Campaigns.Covers)
	if store == nil {
		fmt.Println("no picture bucket set (R2_BUCKET): the pictures show only in the development app")
	}
	return nil
}

// demoFullCLI fills everything the sample shops lack: what -demo-more,
// -demo-shops and -demo-fill do, then their own pages (httpapi.DemoPages).
func demoFullCLI() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	store := imageStore(cfg)
	more, err := httpapi.DemoMore(ctx, db, store)
	if err != nil {
		return err
	}
	fmt.Printf("coupons: %d added, %d ended ones open again for 30 days; places: %d added; branches: %d added\n",
		more.Coupons, more.Renewed, more.Places.Places, more.Places.Branches)
	shops, err := httpapi.DemoShops(ctx, db)
	if err != nil {
		return err
	}
	fill, err := httpapi.DemoFill(ctx, db)
	if err != nil {
		return err
	}
	fmt.Printf("texts: %d shops got English/Chinese names; %d coupons got conditions, %d English/Chinese\n", shops.Names, fill.Conditions, fill.Translated)
	pages, err := httpapi.DemoPages(ctx, db, store)
	if err != nil {
		return err
	}
	fmt.Printf("shop pages: %d filled (logo, cover, kind, a few words); %d coupons got a picture; %d row of shops added to the Homepage\n",
		pages.Shops, pages.Pictures, pages.Shelves)
	fmt.Println("nothing deleted; the app shows it within a minute")
	if store == nil {
		fmt.Println("no picture bucket set (R2_BUCKET): the pictures show only in the development app")
	}
	return nil
}

// demoBadgesCLI gives the sample shops made-up use, or takes it away (see httpapi.DemoBadges).
func demoBadgesCLI(remove bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	done, err := httpapi.DemoBadges(ctx, db, time.Now(), remove)
	if err != nil {
		return err
	}
	if remove {
		fmt.Printf("made-up use taken away from %d sample shops\n", done.Shops)
		return nil
	}
	fmt.Printf("%d sample shops: %d made-up uses added, %d with a hot coupon, %d new; real shops not changed\n", done.Shops, done.Uses, done.Hot, done.New)
	fmt.Println("reports count them until -remove-demo-badges")
	return nil
}
