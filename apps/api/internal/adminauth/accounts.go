package adminauth

// Changes to admin accounts, shared by the console and the command line.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	RoleOwner    = "owner"    // also manages the accounts
	RoleOperator = "operator" // everything else

	LinkFull = "full" // set a password and an authenticator
	LinkMFA  = "mfa"  // keep the password, replace the authenticator
)

// Wipe ends an account's sign-in: its authenticator, recovery codes, sessions
// and unused links, and its password unless keepPassword. status: what the
// account becomes, "pending" (a new link follows) or "disabled".
func Wipe(ctx context.Context, tx pgx.Tx, id, status string, keepPassword bool) error {
	if _, err := tx.Exec(ctx, `UPDATE admin_users SET status = $2,
		password_hash = CASE WHEN $3 THEN password_hash END, totp_enc = NULL,
		totp_last_step = 0, failed_count = 0, locked_until = NULL WHERE id = $1`, id, status, keepPassword); err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE admin_sessions SET revoked_at = now() WHERE admin_id = $1 AND revoked_at IS NULL`,
		`DELETE FROM admin_recovery_codes WHERE admin_id = $1`,
		`UPDATE admin_setup_tokens SET used_at = now() WHERE admin_id = $1 AND used_at IS NULL`,
	} {
		if _, err := tx.Exec(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// IssueLink makes a one-time setup link's token; older unused ones stop working.
func IssueLink(ctx context.Context, tx pgx.Tx, id, kind string, ttl time.Duration) (token string, expires time.Time, err error) {
	token, hash, err := NewToken()
	if err != nil {
		return "", expires, err
	}
	if _, err := tx.Exec(ctx, `UPDATE admin_setup_tokens SET used_at = now() WHERE admin_id = $1 AND used_at IS NULL`, id); err != nil {
		return "", expires, err
	}
	expires = time.Now().Add(ttl)
	_, err = tx.Exec(ctx, `INSERT INTO admin_setup_tokens (token_hash, admin_id, kind, expires_at) VALUES ($1, $2, $3, $4)`,
		hash, id, kind, expires)
	return token, expires, err
}

// ReplaceRecoveryCodes: new codes; the old ones stop working.
func ReplaceRecoveryCodes(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	codes, err := NewRecoveryCodes(10)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM admin_recovery_codes WHERE admin_id = $1`, id); err != nil {
		return nil, err
	}
	for _, c := range codes {
		if _, err := tx.Exec(ctx, `INSERT INTO admin_recovery_codes (admin_id, code_hash) VALUES ($1, $2)`, id, HashRecovery(c)); err != nil {
			return nil, err
		}
	}
	return codes, nil
}
