package search

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RetentionJob deletes old search and app statistics (worker, once a day). None of
// them name a person; they are still not kept longer than they are useful.
// It also empties who to contact on the website's refused applications.
type RetentionJob struct {
	DB  *pgxpool.Pool
	Log *slog.Logger
}

// What is kept, and for how long.
var retention = []struct{ table, cond string }{
	{"search_events", "at < now() - interval '90 days'"},
	{"search_refines", "last_at < now() - interval '180 days'"},
	{"search_clicks", "last_at < now() - interval '180 days'"},
	{"search_interpretations", "last_at < now() - interval '180 days'"},
	{"search_stats", "day < current_date - 400"}, // a year, plus room to compare with last year
	{"app_stats", "hour < now() - interval '400 days'"},
}

const forgetRefused = `UPDATE site_applications SET contact_name_enc = NULL, phone_enc = NULL, phone_hash = NULL, email_enc = NULL, line_id_enc = NULL
	WHERE status = 'rejected' AND reviewed_at < now() - interval '90 days' AND phone_enc IS NOT NULL`

func (j *RetentionJob) Run(ctx context.Context) {
	t := time.NewTimer(time.Minute) // not at the same moment as everything else starting
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for _, r := range retention {
			tag, err := j.DB.Exec(ctx, `DELETE FROM `+r.table+` WHERE `+r.cond)
			if err != nil {
				j.Log.Warn("search retention", "table", r.table, "err", err)
			} else if n := tag.RowsAffected(); n > 0 {
				j.Log.Info("search retention", "table", r.table, "deleted", n)
			}
		}
		if tag, err := j.DB.Exec(ctx, forgetRefused); err != nil {
			j.Log.Warn("refused applications", "err", err)
		} else if n := tag.RowsAffected(); n > 0 {
			j.Log.Info("refused applications", "contacts_removed", n)
		}
		t.Reset(24 * time.Hour)
	}
}
