// Package platform opens the shared infrastructure clients (Postgres, Redis).
package platform

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// OpenDB connects through PgBouncer in transaction-pooling mode.
// Named prepared statements do not survive transaction pooling, so queries
// use the "exec" mode (unnamed statements), which PgBouncer handles safely.
// Per-tenant settings must be set with SET LOCAL inside a transaction for
// the same reason (see WithWorkspace).
func OpenDB(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.MaxConns = 20
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open db pool: %w", err)
	}
	return pool, nil
}

func OpenRedis(addr, password string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
	})
}

// WithWorkspace runs fn in a transaction scoped to one workspace.
// Row-Level Security policies read app.workspace_id, so every query inside
// fn only sees that workspace's rows, even if a WHERE clause is forgotten.
func WithWorkspace(ctx context.Context, db *pgxpool.Pool, workspaceID string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", workspaceID); err != nil {
			return fmt.Errorf("set workspace: %w", err)
		}
		return fn(tx)
	})
}

// WithUser runs fn in a transaction where RLS lets the user read their own
// claims across every workspace.
func WithUser(ctx context.Context, db *pgxpool.Pool, userID string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", userID); err != nil {
			return fmt.Errorf("set user: %w", err)
		}
		return fn(tx)
	})
}
