package queue

// Claims that were not used in time: their seats go back to the coupon
// (migration 0041).

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// StatusTimeout: claimed, but not used in time. Final, like granted: the
// person cannot claim this coupon again.
const StatusTimeout = "timeout"

// StatusSQL: a claim's status as State gives it.
const StatusSQL = `CASE WHEN released_at IS NOT NULL THEN 'timeout' ELSE status END`

const (
	releaseEvery = 10 * time.Second
	releaseBatch = 500 // claims of one coupon per transaction
)

// claimExpiresSQL: the last moment a claim made now can be used, for an INSERT
// with the campaign as $1. Never after the coupon closes; NULL = no limit of
// its own.
const claimExpiresSQL = `(SELECT LEAST(now() + make_interval(mins => x.use_minutes), x.closes_at)
	FROM campaigns x WHERE x.id = $1 AND x.use_minutes IS NOT NULL)`

// Releaser gives back the seats of claims whose time ran out. Any number of
// workers may run it: the campaign row is locked as when seats are handed out,
// and a claim is released once.
type Releaser struct {
	Q   *Queue
	DB  *pgxpool.Pool
	Log *slog.Logger
}

func (r *Releaser) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := r.Once(ctx); err != nil && ctx.Err() == nil {
			r.Log.Error("release seats", "err", err)
		}
		if err := r.stampUsed(ctx); err != nil && ctx.Err() == nil {
			r.Log.Error("stamp coupons used", "err", err)
		}
		sleep(ctx, releaseEvery)
	}
}

// stampUsed stamps the coupons whose time after "use this coupon" has ended
// and that are set to count as used then (migration 0051).
func (r *Releaser) stampUsed(ctx context.Context) error {
	for ctx.Err() == nil {
		var n int
		if err := r.DB.QueryRow(ctx, `SELECT stamp_auto_used()`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			r.Log.Info("coupons stamped used", "coupons", n)
		}
		if n < releaseBatch {
			break
		}
	}
	return nil
}

// Once releases everything that is due now.
func (r *Releaser) Once(ctx context.Context) error {
	rows, err := r.DB.Query(ctx, `SELECT campaign_id::text, workspace_id::text FROM campaigns_due()`)
	if err != nil {
		return err
	}
	type due struct{ cid, wsID string }
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (due, error) {
		var d due
		return d, row.Scan(&d.cid, &d.wsID)
	})
	if err != nil {
		return err
	}
	for _, d := range list {
		for ctx.Err() == nil {
			n, err := r.release(ctx, d.cid, d.wsID)
			if err != nil {
				r.Log.Error("release seats", "campaign", d.cid, "err", err)
				break // the other coupons still get their turn
			}
			if n < releaseBatch {
				break
			}
		}
	}
	return r.sync(ctx)
}

func (r *Releaser) release(ctx context.Context, cid, wsID string) (int, error) {
	var users []string
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", wsID); err != nil {
			return err
		}
		// The same lock, taken first, as when a seat is handed out.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM campaigns WHERE id = $1 FOR UPDATE`, cid); err != nil {
			return err
		}
		// A coupon being used at this moment holds its row: that one is skipped,
		// and looked at again next time.
		rows, err := tx.Query(ctx, `
			UPDATE claims SET released_at = now() WHERE id IN (
			    SELECT id FROM claims WHERE campaign_id = $1 AND status = 'granted' AND redeemed_at IS NULL
			      AND released_at IS NULL AND auto_used_at IS NULL AND NOT seat_kept AND expires_at <= now()
			    ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED)
			RETURNING id::text, user_id::text, COALESCE(branch_id::text, '')`, cid, releaseBatch)
		if err != nil {
			return err
		}
		var ids, branches []string
		var id, user, branch string
		if _, err := pgx.ForEachRow(rows, []any{&id, &user, &branch}, func() error {
			ids, users = append(ids, id), append(users, user)
			if branch != "" {
				branches = append(branches, branch)
			}
			return nil
		}); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		batch := &pgx.Batch{}
		batch.Queue(`UPDATE campaigns SET granted_count = GREATEST(granted_count - $2, 0), released_count = released_count + $2 WHERE id = $1`, cid, len(ids))
		batch.Queue(`
			UPDATE campaign_branches b SET granted = GREATEST(b.granted - x.n, 0), released = b.released + x.n
			FROM (SELECT u AS id, count(*)::int AS n FROM unnest($2::uuid[]) u GROUP BY u) x
			WHERE b.campaign_id = $1 AND b.branch_id = x.id AND b.quota IS NOT NULL`, cid, branches)
		// The codes go to the end of the pool: handed out again last.
		batch.Queue(`UPDATE coupon_codes SET claim_id = NULL, id = nextval('coupon_codes_id_seq')
			WHERE campaign_id = $1 AND claim_id = ANY($2::uuid[])`, cid, ids)
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil || len(users) == 0 {
		return 0, err
	}
	r.Log.Info("seats released", "campaign", cid, "seats", len(users))

	// The seats themselves are published by sync.
	k := keys{cid}
	for _, u := range users {
		// Only where there is an answer already: a lone key would never expire.
		if err := timeoutScript.Run(ctx, r.Q.R, []string{k.status()}, u, StatusTimeout).Err(); err != nil {
			r.Log.Warn("publish timeout", "campaign", cid, "err", err)
			break // the page falls back on what the wallet says
		}
	}
	return len(users), nil
}

var timeoutScript = redis.NewScript(`
if redis.call('HEXISTS', KEYS[1], ARGV[1]) == 1 then redis.call('HSET', KEYS[1], ARGV[1], ARGV[2]) end
return 1`)

// sync tells Redis how many seats have come back. Totals, not steps: doing it
// twice, or after a crash between the database and Redis, changes nothing.
func (r *Releaser) sync(ctx context.Context) error {
	rows, err := r.DB.Query(ctx, `
		SELECT c.id::text, c.released_count, c.granted_count < c.capacity,
		       COALESCE((SELECT array_agg(b.branch_id::text ORDER BY b.branch_id) FROM campaign_branches b WHERE b.campaign_id = c.id AND b.released > 0), '{}'),
		       COALESCE((SELECT array_agg(b.released ORDER BY b.branch_id) FROM campaign_branches b WHERE b.campaign_id = c.id AND b.released > 0), '{}'),
		       COALESCE((SELECT array_agg(b.granted < b.quota ORDER BY b.branch_id) FROM campaign_branches b WHERE b.campaign_id = c.id AND b.released > 0), '{}')
		FROM campaigns c WHERE c.released_count > 0 AND c.status = 'open' AND c.closes_at > now()`)
	if err != nil {
		return err
	}
	type back struct {
		cid      string
		released int
		free     bool
		ids      []string
		counts   []int
		frees    []bool
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (back, error) {
		var b back
		return b, row.Scan(&b.cid, &b.released, &b.free, &b.ids, &b.counts, &b.frees)
	})
	if err != nil {
		return err
	}
	for _, b := range list {
		args := []any{b.released, flag(b.free)}
		for i, id := range b.ids {
			args = append(args, id, b.counts[i], flag(b.frees[i]))
		}
		k := keys{b.cid}
		if err := backScript.Run(ctx, r.Q.R, []string{k.seq(), k.back(), k.full(), k.branchBack(), k.branchFull()}, args...).Err(); err != nil {
			return err
		}
	}
	return nil
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Without the counter there is nothing to correct: the next request starts it
// from the database (see Seed). The keys live as long as the counter does.
var backScript = redis.NewScript(`
if ARGV[2] == '1' then redis.call('DEL', KEYS[3]) end
for i = 3, #ARGV, 3 do
  if ARGV[i+2] == '1' then redis.call('SREM', KEYS[5], ARGV[i]) end
end
if redis.call('EXISTS', KEYS[1]) == 0 then return 0 end
redis.call('SET', KEYS[2], ARGV[1])
for i = 3, #ARGV, 3 do redis.call('HSET', KEYS[4], ARGV[i], ARGV[i+1]) end
local ttl = redis.call('PTTL', KEYS[1])
if ttl > 0 then
  redis.call('PEXPIRE', KEYS[2], ttl)
  redis.call('PEXPIRE', KEYS[4], ttl)
end
return 1`)
