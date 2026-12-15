// Command logkeeper runs in the logs container. Every few seconds it moves
// Activity log rows out of the database into hash-chained files and copies the
// System log of the stack's containers. "logkeeper -verify" checks the chain.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/logkeeper"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

func main() {
	verify := flag.Bool("verify", false, "check the Activity log chain and exit")
	flag.Parse()
	dir := env("LOGS_DIR", "/data")
	activityDir := filepath.Join(dir, "activity")

	if *verify {
		n, err := logkeeper.Verify(activityDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "BROKEN after %d lines: %v\n", n, err)
			os.Exit(1)
		}
		fmt.Printf("ok: %d lines, chain unbroken\n", n)
		return
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log, dir, activityDir); err != nil {
		log.Error("logkeeper stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, dir, activityDir string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	url := os.Getenv("LOGS_DATABASE_URL")
	if url == "" {
		return fmt.Errorf("LOGS_DATABASE_URL is not set")
	}
	db, err := platform.OpenDB(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close()
	chain, err := logkeeper.OpenChain(activityDir)
	if err != nil {
		return err
	}
	out := &logkeeper.Outbox{DB: db, Chain: chain, Batch: 500}
	sys := &logkeeper.System{
		Containers: env("DOCKER_CONTAINERS_DIR", "/docker/containers"),
		Project:    env("COMPOSE_PROJECT", "platform"),
		Dir:        filepath.Join(dir, "system"),
	}
	if err := os.MkdirAll(sys.Dir, 0o750); err != nil {
		return err
	}
	if _, err := os.Stat(sys.Containers); err != nil {
		log.Warn("system log copy off: Docker's containers folder is not mounted", "path", sys.Containers)
		sys = nil
	}
	log.Info("logkeeper started", "dir", dir)

	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var moved, copied int
	lastReport := time.Now()
	failing := false
	for {
		select {
		case <-ctx.Done():
			log.Info("logkeeper shutting down")
			return nil
		case <-tick.C:
		}
		ok := true
		for { // empty the outbox before waiting again
			n, err := out.Move(ctx)
			moved += n
			if err != nil {
				ok = false
				if !failing {
					log.Error("activity log move failed", "err", err)
				}
				break
			}
			if n < out.Batch {
				break
			}
		}
		if sys != nil {
			n, err := sys.Copy()
			copied += n
			if err != nil {
				ok = false
				if !failing {
					log.Error("system log copy failed", "err", err)
				}
			}
		}
		if ok && failing {
			log.Info("logkeeper working again")
		}
		failing = !ok
		if time.Since(lastReport) >= 5*time.Minute { // a heartbeat, not a line per tick
			log.Info("logkeeper", "activity_moved", moved, "system_copied", copied)
			moved, copied, lastReport = 0, 0, time.Now()
		}
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
