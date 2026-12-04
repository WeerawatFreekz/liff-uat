package main

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/config"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const setupLinkTTL = time.Hour

// adminCLI handles
//
//	docker compose exec api /app/api -admin-invite you@example.com
//	docker compose exec api /app/api -admin-reset  you@example.com
//	docker compose exec api /app/api -admin-disable you@example.com
//
// invite and reset print a one-time setup link (valid for an hour) where the
// person sets a password and pairs an authenticator app. reset also wipes the
// old password, authenticator and recovery codes and signs out every session,
// for a lost phone or a suspected leak. disable blocks the account.
func adminCLI(action, email string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return fmt.Errorf("not an email address: %q", email)
	}
	email = strings.ToLower(addr.Address)

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	token, tokenHash, err := adminauth.NewToken()
	if err != nil {
		return err
	}

	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var id, status string
		err := tx.QueryRow(ctx, `SELECT id::text, status FROM admin_users WHERE email = $1 FOR UPDATE`, email).Scan(&id, &status)
		exists := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		switch action {
		case "invite":
			if exists && status == "active" {
				return fmt.Errorf("%s is already active; use -admin-reset to issue a new setup link", email)
			}
			if !exists {
				if err := tx.QueryRow(ctx, `INSERT INTO admin_users (email) VALUES ($1) RETURNING id::text`, email).Scan(&id); err != nil {
					return err
				}
			}
		case "reset":
			if !exists {
				return fmt.Errorf("no admin %s; use -admin-invite", email)
			}
		case "disable":
			if !exists {
				return fmt.Errorf("no admin %s", email)
			}
		}

		if action == "reset" || action == "disable" {
			status := "pending"
			if action == "disable" {
				status = "disabled"
			}
			if _, err := tx.Exec(ctx, `UPDATE admin_users SET status = $2, password_hash = NULL, totp_enc = NULL,
				totp_last_step = 0, failed_count = 0, locked_until = NULL WHERE id = $1`, id, status); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE admin_sessions SET revoked_at = now() WHERE admin_id = $1 AND revoked_at IS NULL`, id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM admin_recovery_codes WHERE admin_id = $1`, id); err != nil {
				return err
			}
		}
		// Any older unused link stops working.
		if _, err := tx.Exec(ctx, `UPDATE admin_setup_tokens SET used_at = now() WHERE admin_id = $1 AND used_at IS NULL`, id); err != nil {
			return err
		}
		if action != "disable" {
			if _, err := tx.Exec(ctx, `INSERT INTO admin_setup_tokens (token_hash, admin_id, expires_at) VALUES ($1, $2, $3)`,
				tokenHash, id, time.Now().Add(setupLinkTTL)); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO admin_audit (admin_id, actor, action, target) VALUES ($1, 'cli', $2, $3)`,
			id, "admin_"+action, email)
		return err
	})
	if err != nil {
		return err
	}

	if action == "disable" {
		fmt.Printf("%s is disabled and signed out everywhere.\n", email)
		return nil
	}
	fmt.Printf("\nSetup link for %s (works once, expires in %s):\n\n  %s/#/setup/%s\n\n",
		email, setupLinkTTL, cfg.AdminURL, token)
	fmt.Println("Open it, set a password and scan the QR code with an authenticator app.")
	fmt.Println("Send the link only to that person; anyone holding it can claim the account.")
	return nil
}
