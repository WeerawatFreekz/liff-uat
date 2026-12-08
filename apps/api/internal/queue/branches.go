package queue

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// branchSeats: the seats of each branch, for a campaign that has them per
// branch; nil for the others. Read and saved while the campaign row is locked.
type branchSeats map[string]*branchSeat

type branchSeat struct{ quota, granted int }

func loadBranchSeats(ctx context.Context, tx pgx.Tx, cid string) (branchSeats, error) {
	rows, err := tx.Query(ctx, `
		SELECT branch_id::text, quota, granted FROM campaign_branches
		WHERE campaign_id = $1 AND quota IS NOT NULL`, cid)
	if err != nil {
		return nil, err
	}
	var out branchSeats
	var id string
	var s branchSeat
	_, err = pgx.ForEachRow(rows, []any{&id, &s.quota, &s.granted}, func() error {
		if out == nil {
			out = branchSeats{}
		}
		c := s
		out[id] = &c
		return nil
	})
	return out, err
}

// take uses up a seat of the branch; false = none left there.
func (b branchSeats) take(branch string) bool {
	if b == nil {
		return true
	}
	s := b[branch]
	if s == nil || s.granted >= s.quota {
		return false
	}
	s.granted++
	return true
}

func (b branchSeats) save(batch *pgx.Batch, cid string) {
	for id, s := range b {
		batch.Queue(`UPDATE campaign_branches SET granted = $3 WHERE campaign_id = $1 AND branch_id = $2`, cid, id, s.granted)
	}
}

func (b branchSeats) full() (out []any) {
	for id, s := range b {
		if s.granted >= s.quota {
			out = append(out, id)
		}
	}
	return out
}
