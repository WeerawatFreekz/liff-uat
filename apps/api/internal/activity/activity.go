// Package activity writes the Activity log: who did what, to what, with what
// result. Rows go to the activity_outbox table, in the same transaction as
// the change they describe when there is one; the logs container moves them
// to append-only storage. See docs/roles-and-logs.md.
package activity

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Who did it.
const (
	Customer = "customer"
	Admin    = "admin"
	Token    = "token" // a script with ADMIN_TOKEN
	Shop     = "shop"
	System   = "system"
)

// How it ended.
const (
	OK     = "ok"
	Denied = "denied" // refused by a rule or a permission
	Failed = "failed" // the system could not do it
)

// Entry is one line of the Activity log. IDs are our own (uuid or email of an
// Admin), never a LINE ID or a phone number.
type Entry struct {
	RequestID   string
	ActorType   string
	ActorID     string
	ActorRole   string
	ActAs       string
	Action      string // dotted, e.g. "coupon.claim"
	TargetType  string
	TargetID    string
	WorkspaceID string
	Result      string
	Reason      string
	IP          string
	Detail      map[string]any
}

var insertSQL = InsertSQL(1)

// InsertSQL is the INSERT with its placeholders starting at $first, for a
// statement that does something else first; the values are e.Args().
func InsertSQL(first int) string {
	ph := make([]string, 13)
	for i := range ph {
		ph[i] = "$" + strconv.Itoa(first+i)
	}
	return `INSERT INTO activity_outbox
	(request_id, actor_type, actor_id, actor_role, act_as, action, target_type, target_id, workspace_id, result, reason, ip, detail)
	VALUES (` + strings.Join(ph, ", ") + `)`
}

// Execer is a pool, a connection or a transaction.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Add writes e now (or with the transaction db is).
func Add(ctx context.Context, db Execer, e Entry) error {
	_, err := db.Exec(ctx, insertSQL, e.Args()...)
	return err
}

// Queue adds e to a batch, so it commits with the rest of it.
func Queue(b *pgx.Batch, e Entry) {
	b.Queue(insertSQL, e.Args()...)
}

// Args are the values for InsertSQL.
func (e Entry) Args() []any {
	if e.Result == "" {
		e.Result = OK
	}
	e.Action = action(e.Action)
	raw, _ := json.Marshal(Clean(e.Detail))
	return []any{cut(e.RequestID, 16), e.ActorType, cut(e.ActorID, 64), cut(e.ActorRole, 32), cut(e.ActAs, 64),
		e.Action, cut(e.TargetType, 32), cut(e.TargetID, 128), cut(e.WorkspaceID, 64), e.Result,
		cut(e.Reason, 300), cut(e.IP, 64), string(raw)}
}

// Keys whose values must never reach a log, whoever passes them in.
var secretWords = []string{"phone", "code", "otp", "token", "password", "secret", "key", "lineid", "line_id", "lineuser", "line_user", "cookie", "session"}

// Removed is written in place of a value that must not be logged.
const Removed = "[removed]"

// Clean replaces the values of secret-looking keys, at any depth.
func Clean(d map[string]any) map[string]any {
	if d == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(d))
	for k, v := range d {
		if secretKey(k) {
			out[k] = Removed
			continue
		}
		if m, ok := v.(map[string]any); ok {
			v = Clean(m)
		}
		out[k] = v
	}
	return out
}

func secretKey(k string) bool {
	k = strings.ToLower(k)
	// Counts and names about codes are fine ("codes", "method").
	if k == "codes" || k == "code_mode" || k == "codemode" {
		return false
	}
	for _, w := range secretWords {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

// action makes a name the table accepts (lower case words joined by dots),
// so an odd name can never make the change it describes fail.
func action(a string) string {
	b := []byte(strings.ToLower(a))
	for i, c := range b {
		if (c < 'a' || c > 'z') && c != '_' && c != '.' {
			b[i] = '_'
		}
	}
	parts := strings.FieldsFunc(string(b), func(r rune) bool { return r == '.' })
	if len(parts) == 0 {
		parts = []string{"unknown"}
	}
	if len(parts) == 1 {
		parts = append([]string{"other"}, parts...)
	}
	return cut(strings.Join(parts, "."), 64)
}

// cut keeps at most n bytes, on a character boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}
