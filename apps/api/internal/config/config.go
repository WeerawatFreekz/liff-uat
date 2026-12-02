// Package config reads all runtime settings from environment variables,
// so the same image runs unchanged on a laptop, a single VPS or a cluster.
package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Env         string // development | production
	HTTPAddr    string
	DatabaseURL string
	RedisAddr   string
	RedisPass   string

	ShutdownTimeout time.Duration
}

func Load() (Config, error) {
	c := Config{
		Env:             getenv("APP_ENV", "development"),
		HTTPAddr:        getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		RedisAddr:       getenv("REDIS_ADDR", "redis:6379"),
		RedisPass:       os.Getenv("REDIS_PASSWORD"),
		ShutdownTimeout: 15 * time.Second,
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	return c, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
