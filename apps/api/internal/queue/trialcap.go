package queue

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// shopRoom is how many more coupons the shop may hand out: -1 when it has no
// cap, 0 when its free time is over. A shop with a cap has its row locked until the transaction ends, so
// two of its campaigns deciding at the same moment can never go past the cap
// together. Call it after the campaign row is locked (always in that order).
func shopRoom(ctx context.Context, tx pgx.Tx, workspaceID string) (int, error) {
	var limit *int
	var over bool
	if err := tx.QueryRow(ctx, `SELECT claim_cap, COALESCE(trial_ends_at <= now(), false) FROM workspaces WHERE id = $1`, workspaceID).Scan(&limit, &over); err != nil {
		return -1, err
	}
	if over {
		return 0, nil
	}
	if limit == nil {
		return -1, nil
	}
	var taken int
	if err := tx.QueryRow(ctx, `SELECT claim_cap, claims_taken FROM workspaces WHERE id = $1 FOR UPDATE`, workspaceID).Scan(&limit, &taken); err != nil || limit == nil {
		return -1, err
	}
	return max(*limit-taken, 0), nil
}

// countTaken adds the coupons handed out to the shop's running total.
func countTaken(batch *pgx.Batch, workspaceID string, n int) {
	if n > 0 {
		batch.Queue(`UPDATE workspaces SET claims_taken = claims_taken + $2 WHERE id = $1`, workspaceID, n)
	}
}
