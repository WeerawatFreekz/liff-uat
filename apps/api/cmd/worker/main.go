// Command worker processes campaign claim queues in order (see internal/queue).
// Run more worker containers for more campaigns in parallel; each campaign is
// still handled by one worker at a time, so its queue order is kept.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/config"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("worker stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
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

	host, _ := os.Hostname()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	owner := host + "-" + hex.EncodeToString(b)

	log.Info("worker started", "owner", owner)
	// "For you" shelf: turns page views into related-campaign scores.
	go (&recs.Covisit{R: rdb, Consumer: owner, OnError: func(err error) { log.Warn("covisit", "err", err) }}).Run(ctx)
	(&queue.Processor{Q: &queue.Queue{R: rdb}, DB: db, Log: log, Owner: owner}).Run(ctx)
	log.Info("worker shutting down")
	return nil
}
