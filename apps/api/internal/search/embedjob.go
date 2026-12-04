package search

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EmbedJob keeps every campaign's meaning up to date (worker). A campaign
// is embedded again when its text or the model changes: the stored key
// names both.
type EmbedJob struct {
	DB    *pgxpool.Pool
	Embed *Embedder
	Log   *slog.Logger
	Every time.Duration
}

func (j *EmbedJob) Run(ctx context.Context) {
	if j.Every == 0 {
		j.Every = 30 * time.Second
	}
	for ctx.Err() == nil {
		if n, err := j.pass(ctx); err != nil {
			j.Log.Warn("embed campaigns", "err", err)
		} else if n > 0 {
			j.Log.Info("campaigns embedded", "count", n)
		}
		select {
		case <-ctx.Done():
		case <-time.After(j.Every):
		}
	}
}

type pending struct{ id, text, key string }

// pass embeds what changed, one workspace at a time (campaigns sit behind
// row-level security).
func (j *EmbedJob) pass(ctx context.Context) (int, error) {
	rows, err := j.DB.Query(ctx, `SELECT id::text FROM workspaces`)
	if err != nil {
		return 0, err
	}
	wss, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	total := 0
	for _, ws := range wss {
		var todo []pending
		err := inWorkspace(ctx, j.DB, ws, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `
				SELECT c.id::text, c.title, w.name, c.category, c.tags, c.description, c.embedding_key
				FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id
				WHERE c.workspace_id = $1 AND c.status <> 'closed' AND c.closes_at > now()`, ws)
			if err != nil {
				return err
			}
			var id, title, shop, cat, desc, key string
			var tags []string
			_, err = pgx.ForEachRow(rows, []any{&id, &title, &shop, &cat, &tags, &desc, &key}, func() error {
				text := DocText(title, shop, cat, tags, desc)
				if want := EmbedKey(j.Embed.Model, text); want != key {
					todo = append(todo, pending{id, text, want})
				}
				return nil
			})
			return err
		})
		if err != nil {
			return total, err
		}
		for start := 0; start < len(todo); start += 16 {
			batch := todo[start:min(start+16, len(todo))]
			texts := make([]string, len(batch))
			for i, p := range batch {
				texts[i] = p.text
			}
			c, cancel := context.WithTimeout(ctx, 2*time.Minute)
			vecs, err := j.Embed.Embed(c, texts)
			cancel()
			if err != nil {
				return total, err
			}
			err = inWorkspace(ctx, j.DB, ws, func(tx pgx.Tx) error {
				b := &pgx.Batch{}
				for i, p := range batch {
					b.Queue(`UPDATE campaigns SET embedding = $2, embedding_key = $3 WHERE id = $1`, p.id, vecs[i], p.key)
				}
				return tx.SendBatch(ctx, b).Close()
			})
			if err != nil {
				return total, err
			}
			total += len(batch)
		}
	}
	return total, nil
}

func inWorkspace(ctx context.Context, db *pgxpool.Pool, ws string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", ws); err != nil {
			return err
		}
		return fn(tx)
	})
}
