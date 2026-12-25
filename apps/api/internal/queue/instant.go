package queue

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
)

// ClaimNow hands out a seat inside the request, for campaigns that do not
// use the queue (claim_mode 'instant'). The campaign row is locked FOR
// UPDATE as in the worker, so two presses at the same moment can never take
// the same seat or the same code. The result goes to the same Redis keys the
// queue uses, so the campaign page, the admin counts and the "full" check
// work the same way in both modes.
//
// Every press that reaches the database waits for that row lock: fine for a
// campaign without a rush, which is why big drops should use the queue.
func (q *Queue) ClaimNow(ctx context.Context, db *pgxpool.Pool, cid, userID, source, branch string) (State, error) {
	// Pressed before, or no seats left: answer from Redis, no database.
	st, err := q.State(ctx, cid, userID)
	if err != nil {
		return st, err
	}
	if st.Status != "" {
		return st, nil
	}
	if st.Full {
		st.Status = StatusFull
		return st, nil
	}

	var capacity, granted, released int
	var closesAt time.Time
	var seats branchSeats
	fresh := false // a seat handed out by this call
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var workspaceID string
		if err := tx.QueryRow(ctx, `SELECT workspace_id::text FROM campaigns WHERE id = $1`, cid).Scan(&workspaceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", workspaceID); err != nil {
			return err
		}
		var codeMode, sharedCode string
		if err := tx.QueryRow(ctx, `
			SELECT capacity, granted_count, released_count, code_mode, shared_code, closes_at
			FROM campaigns WHERE id = $1 FOR UPDATE`, cid,
		).Scan(&capacity, &granted, &released, &codeMode, &sharedCode, &closesAt); err != nil {
			return err
		}
		// A result stored earlier (a double tap, or Redis lost its copy).
		err := tx.QueryRow(ctx, `SELECT `+StatusSQL+`, queue_no, COALESCE(branch_id::text, '') FROM claims WHERE campaign_id = $1 AND user_id = $2`,
			cid, userID).Scan(&st.Status, &st.QueueNo, &st.Branch)
		if err == nil || !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if granted >= capacity {
			st.Status = StatusFull
			return nil
		}
		// A shop on trial that has handed out all it may: full, and like any
		// "full" here not stored, so a press after the cap is lifted works.
		if room, err := shopRoom(ctx, tx, workspaceID); err != nil {
			return err
		} else if room == 0 {
			st.Status = StatusFull
			return nil
		}
		if seats, err = loadBranchSeats(ctx, tx, cid); err != nil {
			return err
		}
		if !seats.take(branch) {
			st.Status = StatusBranchFull
			return nil
		}
		st.Branch = branch
		granted++
		fresh = true
		st.Status, st.QueueNo = StatusGranted, int64(granted+released) // the next number, never one given before
		batch := &pgx.Batch{}
		batch.Queue(`INSERT INTO claims (campaign_id, workspace_id, user_id, queue_no, status, source, branch_id, expires_at)
			VALUES ($1, $2, $3, $4, 'granted', $5, NULLIF($6, '')::uuid, `+claimExpiresSQL+`)`, cid, workspaceID, userID, st.QueueNo, source, branch)
		seats.save(batch, cid)
		activity.Queue(batch, decided(request{userID: userID, queueNo: st.QueueNo, branch: branch, rid: reqid.From(ctx)}, cid, workspaceID, StatusGranted))
		queueCodes(batch, cid, codeMode, sharedCode, []string{userID})
		batch.Queue(`UPDATE campaigns SET granted_count = $2 WHERE id = $1`, cid, granted)
		countTaken(batch, workspaceID, 1)
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return State{}, err
	}
	st.Full = granted >= capacity
	st.Processed = int64(granted + released)

	// Publish like the worker does. The keys expire a week after the
	// campaign closes (the worker's sweep never sees instant campaigns).
	k := keys{cid}
	expire := closesAt.Add(keepAfterClose)
	pipe := q.R.TxPipeline()
	if st.Status == StatusGranted {
		pipe.HSet(ctx, k.req(), userID, st.QueueNo)
		pipe.HSet(ctx, k.status(), userID, st.Status)
		if st.Branch != "" {
			pipe.HSet(ctx, k.branch(), userID, st.Branch)
		}
		if fresh {
			pipe.Incr(ctx, k.seq()) // admin "pressed" count; also locks seats and timing
		}
		pipe.Set(ctx, k.done(), st.Processed, 0)
	}
	if st.Full {
		pipe.Eval(ctx, markFull, []string{k.full(), k.seats()}, capacity)
	}
	for _, key := range k.all() {
		pipe.ExpireAt(ctx, key, expire)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return st, err // the seat is stored; the page falls back to Postgres
	}
	if fresh {
		q.R.Del(ctx, UserClaimsKey(userID))
		_ = recs.CountClaims(ctx, q.R, cid, 1, time.Now()) // "Most popular" shelf; losing one count is fine
	}
	return st, nil
}
