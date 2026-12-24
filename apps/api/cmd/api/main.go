package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	neturl "net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/auth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/config"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/httpapi"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/migrate"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reports"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/search"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe /healthz on localhost and exit (for Docker HEALTHCHECK)")
	runMigrate := flag.Bool("migrate", false, "apply database migrations (MIGRATE_DATABASE_URL, owner role) and exit")
	invite := flag.String("admin-invite", "", "create an admin console account and print its setup link")
	reset := flag.String("admin-reset", "", "wipe an admin's password and authenticator and print a new setup link")
	resetMFA := flag.String("admin-reset-mfa", "", "wipe an admin's authenticator and recovery codes, keep the password, and print a setup link")
	disable := flag.String("admin-disable", "", "block an admin account and sign it out everywhere")
	importImages := flag.Bool("images-import", false, "copy campaign and banner pictures that are links to other sites into the R2 bucket")
	smallImages := flag.Bool("images-small", false, "add the small copy for cards and lists to pictures stored before there was one; deletes nothing")
	seedDemo := flag.Bool("seed-demo", false, "create (or recreate) the demo shops and campaigns for showing search")
	removeDemo := flag.Bool("remove-demo", false, "delete the demo shops and campaigns")
	seedShowcase := flag.Bool("seed-showcase", false, "UAT only: delete ALL campaigns, banners and shelves, then add the showcase (asks first)")
	labelDemo := flag.Bool("label-demo", false, "give the demo shops' coupons a sample promotion and provinces, and add a sample coupon with seats per branch; deletes nothing")
	demoMore := flag.Bool("demo-more", false, "UAT pitch: add more sample coupons (showcase/more.json), reopen sample coupons that ended, add sample branches; deletes nothing")
	demoFill := flag.Bool("demo-fill", false, "fill the sample coupons' empty conditions and English/Chinese text, and the English/Chinese names of the sample campaigns, banners and shelves; deletes nothing")
	demoPlaces := flag.Bool("demo-places", false, "UAT testing: add sample places with positions and branches of the sample shops at them; deletes nothing")
	demoShops := flag.Bool("demo-shops", false, "fill the empty codes and English/Chinese names of the sample shops, places and branches; deletes nothing")
	demoCampaigns := flag.Bool("demo-campaigns", false, "give the sample campaigns a picture and put them on the Homepage; deletes nothing")
	demoFull := flag.Bool("demo-full", false, "UAT only: fill everything the sample shops lack (-demo-more, -demo-shops, -demo-fill, then logo, cover, words and coupon pictures); fills only what is empty, deletes nothing")
	demoBadges := flag.Bool("demo-badges", false, "UAT only: give the sample shops made-up customers and uses, so that every badge shows; reports count them. Run again to renew")
	removeDemoBadges := flag.Bool("remove-demo-badges", false, "take away what -demo-badges added")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe())
	}
	if *seedShowcase {
		if err := showcaseCLI(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *demoFull {
		if err := demoFullCLI(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *demoMore {
		if err := demoMoreCLI(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *demoFill {
		if err := demoFillCLI(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *demoPlaces {
		if err := demoPlacesCLI(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *demoShops {
		if err := demoShopsCLI(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *demoCampaigns {
		if err := demoCampaignsCLI(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *demoBadges || *removeDemoBadges {
		if err := demoBadgesCLI(*removeDemoBadges); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *labelDemo {
		if err := labelDemoCLI(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *seedDemo || *removeDemo {
		if err := demoCLI(*removeDemo); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *smallImages {
		if err := imagesSmall(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if *importImages {
		if err := imagesImport(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	for action, email := range map[string]string{"invite": *invite, "reset": *reset, "reset-mfa": *resetMFA, "disable": *disable} {
		if email == "" {
			continue
		}
		if err := adminCLI(action, email); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}

	log := slog.New(reqid.Handler{Handler: slog.NewJSONHandler(os.Stdout, nil)})
	if *runMigrate {
		url := os.Getenv("MIGRATE_DATABASE_URL")
		if url == "" {
			log.Error("MIGRATE_DATABASE_URL is not set")
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := migrate.Run(ctx, url, log); err != nil {
			log.Error("migrate failed", "err", err)
			os.Exit(1)
		}
		return
	}
	if err := run(log); err != nil {
		log.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

// limitMemory tells Go how much memory the container has, so it cleans up
// before the limit instead of being stopped at it.
func limitMemory() {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	b, err := os.ReadFile("/sys/fs/cgroup/memory.max")
	if err != nil {
		return // not in a container
	}
	if n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil { // "max" = no limit
		debug.SetMemoryLimit(n / 100 * 85)
	}
}

func run(log *slog.Logger) error {
	limitMemory()
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	if names := cfg.ExamplePasswords(); len(names) > 0 && cfg.Strict() {
		log.Error("settings still hold the example password, which is public: change them", "names", names)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	rdb := platform.OpenRedis(cfg.RedisAddr, cfg.RedisPass)
	defer rdb.Close()

	sealer, err := adminauth.NewSealer(cfg.DataKey)
	if err != nil {
		return err
	}
	crypto, err := phone.NewCrypto(cfg.DataKey)
	if err != nil {
		return err
	}
	otp, err := phone.NewProvider(cfg.OTPProvider, phone.Credentials{
		TBSKey: cfg.SMSKey, TBSSecret: cfg.SMSSecret, TBSSender: cfg.SMSSender,
		BoostKey: cfg.BoostKey, BoostSender: cfg.BoostSender,
	}, log)
	if err != nil {
		return err
	}
	log.Info("otp provider", "provider", cfg.OTPProvider)
	if cfg.AuthDevBypass || cfg.OTPFixedCode != "" {
		log.Warn("TEST MODE: dev login and/or fixed OTP enabled; never use in production")
	}
	api := &httpapi.Server{
		DB: db, Redis: rdb, Log: log, WebURL: cfg.WebURL, LiffID: cfg.LiffID, VendorURL: cfg.VendorURL,
		Line: &auth.LineVerifier{
			ChannelIDs: cfg.LineChannelIDs,
			DevBypass:  cfg.AuthDevBypass,
			Client:     &http.Client{Timeout: 5 * time.Second},
			OnFallback: func(err error) {
				log.Warn("LINE keys unavailable; verifying ID token with LINE's endpoint", "err", err)
			},
		},
		Phone:        crypto,
		OTP:          otp,
		Queue:        &queue.Queue{R: rdb},
		OTPFixedCode: cfg.OTPFixedCode,
		OTPPerHour:   cfg.OTPPerHour,
		OTPPerDay:    cfg.OTPPerDay,
		OTPPerMonth:  cfg.OTPPerMonth,
		Turnstile: &httpapi.Turnstile{
			SiteKey:  cfg.TurnstileSiteKey,
			Secret:   cfg.TurnstileSecret,
			Hostname: cfg.TurnstileHostname,
			Client:   &http.Client{Timeout: 5 * time.Second},
		},
		AdminToken:  cfg.AdminToken,
		AdminSealer: sealer,
		AdminIssuer: cfg.AdminIssuer,
		Images:      imageStore(cfg),
		Embed:       embedder(cfg),
		Reports: &reports.Sender{DB: db, AdminURL: cfg.AdminURL, Mail: &reports.Resend{
			Key: cfg.ResendKey, From: cfg.ReportFrom, URL: cfg.ResendURL, Client: &http.Client{Timeout: 30 * time.Second},
		}},
	}
	if llm := interpreter(cfg); llm != nil {
		api.Interpreter = llm
		llm.OnFail = func(model string, err error) {
			log.Warn("llm model failed", "model", model, "err", err) // the text itself is not logged
		}
		for i, m := range llm.Models {
			log.Info("search: long texts read by a language model", "order", i+1, "host", urlHost(m.URL), "model", m.Model)
		}
	}
	if api.Embed != nil {
		log.Info("search: by meaning", "model", cfg.EmbedModel)
	}
	if api.Images != nil {
		log.Info("image uploads", "bucket", cfg.R2Bucket, "url", cfg.ImageURL)
	}

	api.WatchPause(ctx)
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("api listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		errCh <- srv.ListenAndServe()
	}()

	go api.RunStats(ctx)
	defer api.FlushStats() // after the last requests below

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
	}

	// Let in-flight requests finish before the container is stopped.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// imageStore is the R2 bucket for uploads, or nil when it is not set up.
func imageStore(cfg config.Config) *images.Store {
	if cfg.R2Bucket == "" {
		return nil
	}
	return &images.Store{
		Endpoint: cfg.R2Endpoint(), Bucket: cfg.R2Bucket,
		AccessKey: cfg.R2AccessKey, SecretKey: cfg.R2SecretKey,
		PublicURL: cfg.ImageURL, Client: &http.Client{Timeout: 30 * time.Second},
	}
}

func probe() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://127.0.0.1" + addr + "/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

// embedder: the embeddings service for search by meaning; nil = off.
// interpreter: the language models for long search texts, in order. A key
// alone means Typhoon's hosted API; LLM_URL alone (no key) means a model on
// our own machines; LLM_2_*, LLM_3_* stand behind it. None: off.
func interpreter(cfg config.Config) *search.Chain {
	client := &http.Client{Timeout: 5 * time.Second}
	var models []*search.Interpreter
	url := cfg.LLMURL
	if url == "" && cfg.LLMKey != "" {
		url = "https://api.opentyphoon.ai/v1"
	}
	if url != "" {
		models = append(models, &search.Interpreter{URL: url, Key: cfg.LLMKey, Model: cfg.LLMModel, Effort: cfg.LLMEffort, Client: client})
	}
	for _, m := range cfg.LLMMore {
		models = append(models, &search.Interpreter{URL: m.URL, Key: m.Key, Model: m.Model, Effort: m.Effort, Client: client})
	}
	return search.NewChain(models...)
}

func urlHost(raw string) string {
	if u, err := neturl.Parse(raw); err == nil {
		return u.Host
	}
	return ""
}

func embedder(cfg config.Config) *search.Embedder {
	if cfg.EmbedURL == "" {
		return nil
	}
	return &search.Embedder{URL: cfg.EmbedURL, Model: cfg.EmbedModel, Client: &http.Client{Timeout: 30 * time.Second}}
}
