package logkeeper

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// entry is how an Activity log line looks in the files and, later, in search.
type entry struct {
	ID          int64           `json:"id"` // the outbox row: the same id twice is one event written twice
	At          time.Time       `json:"at"`
	RequestID   string          `json:"requestId,omitempty"`
	ActorType   string          `json:"actorType"`
	ActorID     string          `json:"actorId,omitempty"`
	ActorRole   string          `json:"actorRole,omitempty"`
	ActAs       string          `json:"actAs,omitempty"`
	Action      string          `json:"action"`
	TargetType  string          `json:"targetType,omitempty"`
	TargetID    string          `json:"targetId,omitempty"`
	WorkspaceID string          `json:"workspaceId,omitempty"`
	Result      string          `json:"result"`
	Reason      string          `json:"reason,omitempty"`
	IP          string          `json:"ip,omitempty"`
	Detail      json.RawMessage `json:"detail,omitempty"`
}

// Outbox moves Activity log rows from the database to the chain.
type Outbox struct {
	DB    *pgxpool.Pool // the owner role: the app's role cannot read or delete these rows
	Chain *Chain
	Batch int
}

// Move takes one batch: written and flushed to the files first, deleted from
// the database after. A crash in between writes those rows again next time
// (same id); it never loses one.
func (o *Outbox) Move(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, o.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, at, request_id, actor_type, actor_id, actor_role, act_as, action, target_type, target_id,
			       workspace_id, result, reason, ip, detail
			FROM activity_outbox ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, o.Batch)
		if err != nil {
			return err
		}
		var ids []int64
		var lines [][]byte
		for rows.Next() {
			var e entry
			var detail []byte
			if err := rows.Scan(&e.ID, &e.At, &e.RequestID, &e.ActorType, &e.ActorID, &e.ActorRole, &e.ActAs, &e.Action,
				&e.TargetType, &e.TargetID, &e.WorkspaceID, &e.Result, &e.Reason, &e.IP, &detail); err != nil {
				rows.Close()
				return err
			}
			e.At = e.At.UTC()
			if string(detail) != "{}" {
				e.Detail = detail
			}
			b, err := json.Marshal(e)
			if err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, e.ID)
			lines = append(lines, b)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		if err := o.Chain.Append(lines); err != nil {
			return err
		}
		n = len(ids)
		_, err = tx.Exec(ctx, `DELETE FROM activity_outbox WHERE id = ANY($1)`, ids)
		return err
	})
	return n, err
}
