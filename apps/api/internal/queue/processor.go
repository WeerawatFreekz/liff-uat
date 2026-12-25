package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
)

// Processor turns queued requests into results, in queue order.
type Processor struct {
	Q     *Queue
	DB    *pgxpool.Pool
	Log   *slog.Logger
	Owner string // unique per worker process, for the per-campaign lock

	BatchSize int

	beaten time.Time // see beat
}

// Run loops until ctx is cancelled. Several worker containers may run it:
// a per-campaign lock keeps exactly one of them working on each campaign,
// so order is kept while different campaigns proceed in parallel.
func (p *Processor) Run(ctx context.Context) {
	if p.BatchSize == 0 {
		p.BatchSize = 200
	}
	var swept time.Time
	for ctx.Err() == nil {
		p.beat(ctx)
		if time.Since(swept) > sweepEvery {
			p.sweep(ctx)
			swept = time.Now()
		}
		cids, err := p.Q.R.SMembers(ctx, activeSet).Result()
		if err != nil {
			p.Log.Error("list active campaigns", "err", err)
			sleep(ctx, time.Second)
			continue
		}
		worked := false
		for _, cid := range cids {
			n, err := p.processCampaign(ctx, cid)
			if err != nil {
				p.Log.Error("process campaign", "campaign", cid, "err", err)
			}
			worked = worked || n > 0
		}
		if !worked {
			sleep(ctx, 200*time.Millisecond)
		}
	}
}

// processCampaign handles everything currently waiting for one campaign.
func (p *Processor) processCampaign(ctx context.Context, cid string) (int, error) {
	ok, err := p.Q.tryLock(ctx, cid, p.Owner, 30*time.Second)
	if err != nil || !ok {
		return 0, err
	}
	defer p.Q.unlock(ctx, cid, p.Owner)

	if err := p.Q.ensureGroup(ctx, cid); err != nil {
		return 0, err
	}

	total := 0
	for ctx.Err() == nil {
		// First re-deliver anything a crashed run left un-acked ("0"),
		// then new entries (">").
		msgs, err := p.read(ctx, cid, "0")
		if err == nil && len(msgs) == 0 {
			msgs, err = p.read(ctx, cid, ">")
		}
		if err != nil {
			return total, err
		}
		if len(msgs) == 0 {
			return total, p.maybeDeactivate(ctx, cid)
		}
		if err := p.decide(ctx, cid, msgs); err != nil {
			return total, err // not acked: retried on the next pass
		}
		total += len(msgs)
		p.beat(ctx)
		// Renew the lock between batches on long queues.
		p.Q.R.PExpire(ctx, keys{cid}.lock(), 30*time.Second)
	}
	return total, nil
}

func (p *Processor) read(ctx context.Context, cid, from string) ([]redis.XMessage, error) {
	res, err := p.Q.R.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    group,
		Consumer: consumer,
		Streams:  []string{keys{cid}.stream(), from},
		Count:    int64(p.BatchSize),
		Block:    -1, // don't block: the outer loop polls
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil || len(res) == 0 {
		return nil, err
	}
	return res[0].Messages, nil
}

type request struct {
	id      string
	userID  string
	queueNo int64
	branch  string // chosen, when seats are per branch
	source  string // where the campaign was opened from; empty for requests queued before it was kept
	rid     string // reference code of the press, "" for requests queued before it was kept
}

// decide grants seats in queue order inside one transaction that locks the
// campaign row, then publishes the results to Redis and acks the batch.
func (p *Processor) decide(ctx context.Context, cid string, msgs []redis.XMessage) error {
	reqs := make([]request, 0, len(msgs))
	for _, m := range msgs {
		u, _ := m.Values["u"].(string)
		qs, _ := m.Values["q"].(string)
		n, _ := strconv.ParseInt(qs, 10, 64)
		src, _ := m.Values["s"].(string)
		br, _ := m.Values["b"].(string)
		rid, _ := m.Values["r"].(string)
		if !reqid.Valid(rid) {
			rid = ""
		}
		reqs = append(reqs, request{id: m.ID, userID: u, queueNo: n, source: src, branch: br, rid: rid})
	}

	results := make(map[string]string, len(reqs)) // userID -> status
	var granted, capacity int
	var maxQ int64
	var seats branchSeats

	err := pgx.BeginFunc(ctx, p.DB, func(tx pgx.Tx) error {
		var workspaceID string
		if err := tx.QueryRow(ctx,
			`SELECT workspace_id::text FROM campaigns WHERE id = $1`, cid,
		).Scan(&workspaceID); err != nil {
			return fmt.Errorf("load campaign: %w", err)
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", workspaceID); err != nil {
			return err
		}
		// FOR UPDATE: even a second worker could never double-grant a seat
		// (or hand out one pool code twice).
		var codeMode, sharedCode string
		if err := tx.QueryRow(ctx,
			`SELECT capacity, granted_count, code_mode, shared_code FROM campaigns WHERE id = $1 FOR UPDATE`, cid,
		).Scan(&capacity, &granted, &codeMode, &sharedCode); err != nil {
			return err
		}

		var err error
		if seats, err = loadBranchSeats(ctx, tx, cid); err != nil {
			return err
		}
		room, err := shopRoom(ctx, tx, workspaceID) // -1: the shop has no cap
		if err != nil {
			return err
		}

		// Results already stored by an earlier, interrupted run are reused.
		userIDs := make([]string, 0, len(reqs))
		for _, r := range reqs {
			userIDs = append(userIDs, r.userID)
		}
		rows, err := tx.Query(ctx,
			`SELECT user_id::text, `+StatusSQL+` FROM claims WHERE campaign_id = $1 AND user_id = ANY($2::uuid[])`,
			cid, userIDs)
		if err != nil {
			return err
		}
		for rows.Next() {
			var u, st string
			if err := rows.Scan(&u, &st); err != nil {
				rows.Close()
				return err
			}
			results[u] = st
		}
		rows.Close()

		batch := &pgx.Batch{}
		var winners []string // granted in this run
		for _, r := range reqs {
			if r.queueNo > maxQ {
				maxQ = r.queueNo
			}
			if _, seen := results[r.userID]; seen {
				continue
			}
			st := StatusFull // also when a shop on trial has handed out all it may (room 0)
			if granted < capacity && room != 0 {
				if !seats.take(r.branch) { // another branch still has seats: nothing to store
					results[r.userID] = StatusBranchFull
					activity.Queue(batch, decided(r, cid, workspaceID, StatusBranchFull))
					continue
				}
				st = StatusGranted
				granted++
				if room > 0 {
					room--
				}
				winners = append(winners, r.userID)
			}
			results[r.userID] = st
			activity.Queue(batch, decided(r, cid, workspaceID, st))
			batch.Queue(
				`INSERT INTO claims (campaign_id, workspace_id, user_id, queue_no, status, source, branch_id, expires_at)
				 VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::uuid, CASE WHEN $5 = 'granted' THEN `+claimExpiresSQL+` END) ON CONFLICT (campaign_id, user_id) DO NOTHING`,
				cid, workspaceID, r.userID, r.queueNo, st, r.source, r.branch)
		}
		if len(winners) > 0 {
			queueCodes(batch, cid, codeMode, sharedCode, winners)
		}
		seats.save(batch, cid)
		batch.Queue(`UPDATE campaigns SET granted_count = $2 WHERE id = $1`, cid, granted)
		countTaken(batch, workspaceID, len(winners))
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return err
	}

	// Publish results, then ack. If we crash between commit and ack, the
	// re-run finds the stored rows above and republishes the same results.
	k := keys{cid}
	pipe := p.Q.R.TxPipeline()
	for u, st := range results {
		pipe.HSet(ctx, k.status(), u, st)
	}
	if f := seats.full(); len(f) > 0 {
		pipe.SAdd(ctx, k.branchFull(), f...)
	}
	if granted >= capacity {
		pipe.Eval(ctx, markFull, []string{k.full(), k.seats()}, capacity)
	}
	pipe.Eval(ctx, `local c = tonumber(redis.call('GET', KEYS[1]) or '0')
		if tonumber(ARGV[1]) > c then redis.call('SET', KEYS[1], ARGV[1]) end
		return 1`, // a script with no return value replies nil, which fails Exec
		[]string{k.done()}, maxQ)
	ids := make([]string, len(reqs))
	for i, r := range reqs {
		ids[i] = r.id
	}
	pipe.XAck(ctx, k.stream(), group, ids...)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("publish results: %w", err)
	}
	// "Most popular" shelf: people who pressed today, one call per batch.
	if err := recs.CountClaims(ctx, p.Q.R, cid, len(reqs), time.Now()); err != nil {
		p.Log.Warn("count claims", "campaign", cid, "err", err)
	}
	// The Homepage caches each person's won campaigns: drop it for winners.
	// Separate from the transaction above: these keys live in other slots.
	var ukeys []string
	for u, st := range results {
		if st == StatusGranted {
			ukeys = append(ukeys, UserClaimsKey(u))
		}
	}
	if len(ukeys) > 0 {
		p.Q.R.Del(ctx, ukeys...)
	}
	p.Log.Info("batch decided", "campaign", cid, "requests", len(reqs), "granted_total", granted, "capacity", capacity)
	return nil
}

// decided is the Activity log line for the outcome of one press in the queue.
func decided(r request, cid, workspaceID, status string) activity.Entry {
	d := map[string]any{"status": status, "queueNo": r.queueNo}
	if r.branch != "" {
		d["branch"] = r.branch
	}
	// Filed under the customer who pressed, so their timeline shows it.
	d["decidedBy"] = "system"
	return activity.Entry{
		RequestID: r.rid, ActorType: activity.Customer, ActorID: r.userID,
		Action: "coupon.claim_decided", TargetType: "campaign", TargetID: cid, WorkspaceID: workspaceID,
		Detail: d,
	}
}

// maybeDeactivate drops a campaign from the active set once it is full and
// fully processed, so idle campaigns cost nothing.
func (p *Processor) maybeDeactivate(ctx context.Context, cid string) error {
	k := keys{cid}
	full, err := p.Q.R.Exists(ctx, k.full()).Result()
	if err != nil || full == 0 {
		return err
	}
	pending, err := p.Q.R.XPending(ctx, k.stream(), group).Result()
	if err != nil {
		return err
	}
	if pending.Count == 0 {
		p.retire(ctx, cid)
		return p.Q.R.SRem(ctx, activeSet, cid).Err()
	}
	return nil
}

const (
	sweepEvery = 5 * time.Minute
	// Queue data is kept this long after a campaign closes, then Redis drops
	// it; the queue screen falls back to the result stored in Postgres.
	keepAfterClose = 7 * 24 * time.Hour
)

// sweep drops campaigns that closed without filling up from the active set
// (so the worker stops polling them) and lets their queue data expire.
func (p *Processor) sweep(ctx context.Context) {
	cids, err := p.Q.R.SMembers(ctx, activeSet).Result()
	if err != nil || len(cids) == 0 {
		return
	}
	rows, err := p.DB.Query(ctx, `
		SELECT id::text FROM campaigns
		WHERE id = ANY($1::uuid[]) AND (status = 'closed' OR closes_at <= now())`, cids)
	if err != nil {
		p.Log.Warn("sweep queues", "err", err)
		return
	}
	closed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		p.Log.Warn("sweep queues", "err", err)
		return
	}
	for _, cid := range closed {
		pending, err := p.Q.R.XPending(ctx, keys{cid}.stream(), group).Result()
		if err != nil && !errors.Is(err, redis.Nil) || pending != nil && pending.Count > 0 {
			continue // still being decided: next sweep
		}
		if n, _ := p.Q.R.XLen(ctx, keys{cid}.stream()).Result(); n > 0 {
			if info, err := p.Q.R.XInfoGroups(ctx, keys{cid}.stream()).Result(); err == nil && len(info) > 0 && info[0].Lag > 0 {
				continue // requests not read yet
			}
		}
		p.retire(ctx, cid)
		p.Q.R.SRem(ctx, activeSet, cid)
		p.Log.Info("queue retired", "campaign", cid)
	}
}

// retire sets the campaign's queue keys to expire keepAfterClose after it
// closes. A campaign that no longer exists expires in a day.
func (p *Processor) retire(ctx context.Context, cid string) {
	ttl := 24 * time.Hour
	var closes time.Time
	if err := p.DB.QueryRow(ctx, `SELECT closes_at FROM campaigns WHERE id = $1`, cid).Scan(&closes); err == nil {
		ttl = max(time.Until(closes), 0) + keepAfterClose
	}
	k := keys{cid}
	pipe := p.Q.R.Pipeline()
	for _, key := range k.all() {
		pipe.Expire(ctx, key, ttl)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		p.Log.Warn("retire queue", "campaign", cid, "err", err)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// queueCodes gives this run's winners their coupon codes, in the same
// transaction as their seats. Shared: everyone gets the shop's code. Random
// and import: the next free codes of the pool, in queue order. A campaign
// made before code pools existed has no pool: its winners keep the random
// code the claims table gives every row.
func queueCodes(batch *pgx.Batch, cid, mode, shared string, winners []string) {
	if mode == "shared" {
		batch.Queue(`UPDATE claims SET code = $3
			WHERE campaign_id = $1 AND status = 'granted' AND user_id = ANY($2::uuid[])`, cid, winners, shared)
		return
	}
	batch.Queue(`
		WITH need AS (
		    SELECT id, row_number() OVER (ORDER BY queue_no) AS rn FROM claims
		    WHERE campaign_id = $1 AND status = 'granted' AND user_id = ANY($2::uuid[])
		      AND NOT EXISTS (SELECT 1 FROM coupon_codes p WHERE p.claim_id = claims.id)
		), free AS (
		    SELECT id, code, row_number() OVER (ORDER BY id) AS rn FROM coupon_codes
		    WHERE campaign_id = $1 AND claim_id IS NULL
		    ORDER BY id LIMIT (SELECT count(*) FROM need)
		), take AS (
		    UPDATE coupon_codes p SET claim_id = n.id
		    FROM need n JOIN free f ON f.rn = n.rn
		    WHERE p.id = f.id
		    RETURNING p.claim_id, p.code
		)
		UPDATE claims c SET code = take.code FROM take WHERE c.id = take.claim_id`, cid, winners)
}
