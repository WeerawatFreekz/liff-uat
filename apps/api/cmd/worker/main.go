// Command worker processes background jobs from a Redis Stream.
// Slow or bursty work (LINE webhooks, push messages, reports) goes here so
// the API can answer quickly. Run more worker containers to process faster.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/config"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const (
	stream = "jobs"
	group  = "workers"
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

	rdb := platform.OpenRedis(cfg.RedisAddr, cfg.RedisPass)
	defer rdb.Close()

	// Create the consumer group once; "BUSYGROUP" means it already exists.
	err = rdb.XGroupCreateMkStream(ctx, stream, group, "0").Err()
	if err != nil && !strings.HasPrefix(err.Error(), "BUSYGROUP") {
		return err
	}

	consumer, _ := os.Hostname()
	log.Info("worker started", "stream", stream, "consumer", consumer)

	for ctx.Err() == nil {
		res, err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    group,
			Consumer: consumer,
			Streams:  []string{stream, ">"},
			Count:    50,
			Block:    5 * time.Second,
		}).Result()
		if errors.Is(err, redis.Nil) || errors.Is(err, context.Canceled) {
			continue
		}
		if err != nil {
			log.Error("read jobs", "err", err)
			time.Sleep(time.Second)
			continue
		}
		for _, s := range res {
			for _, msg := range s.Messages {
				handle(log, msg)
				rdb.XAck(ctx, stream, group, msg.ID)
			}
		}
	}
	log.Info("worker shutting down")
	return nil
}

func handle(log *slog.Logger, msg redis.XMessage) {
	// Job types are added here as features are built.
	log.Info("job", "id", msg.ID, "type", msg.Values["type"])
}
