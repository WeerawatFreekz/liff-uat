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
//	docker compose exec api /app/api -admin-reset-mfa you@example.com
//	docker compose exec api /app/api -admin-disable you@example.com
//
// invite and reset print a one-time setup link (valid for an hour) where the
// person sets a password and pairs an authenticator app. reset also wipes the
// old password, authenticator and recovery codes and signs out every session,
// for a suspected leak or a forgotten password. reset-mfa keeps the password,
// for a lost phone without recovery codes. disable blocks the account.
// Owners can do all of this in the console; this is for the first account and
// for when no owner can sign in, so invite and the resets here make an owner
// only of a new account and never change the role of an existing one.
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

	var token string
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var id, status string
		var hasPassword bool
		err := tx.QueryRow(ctx, `SELECT id::text, status, password_hash IS NOT NULL FROM admin_users WHERE email = $1 FOR UPDATE`, email).Scan(&id, &status, &hasPassword)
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
				if err := tx.QueryRow(ctx, `INSERT INTO admin_users (email, role) VALUES ($1, 'owner') RETURNING id::text`, email).Scan(&id); err != nil {
					return err
				}
			}
		case "reset", "reset-mfa":
			if !exists {
				return fmt.Errorf("no admin %s; use -admin-invite", email)
			}
			if action == "reset-mfa" && !hasPassword {
				return fmt.Errorf("%s has no password to keep; use -admin-reset", email)
			}
		case "disable":
			if !exists {
				return fmt.Errorf("no admin %s", email)
			}
		}

		kind := adminauth.LinkFull
		if action == "reset-mfa" {
			kind = adminauth.LinkMFA
		}
		if action != "invite" {
			next := "pending"
			if action == "disable" {
				next = "disabled"
			}
			if err := adminauth.Wipe(ctx, tx, id, next, kind == adminauth.LinkMFA); err != nil {
				return err
			}
		}
		if action != "disable" {
			if token, _, err = adminauth.IssueLink(ctx, tx, id, kind, setupLinkTTL); err != nil {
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
	if action == "reset-mfa" {
		fmt.Println("Open it, enter the current password and scan the QR code with an authenticator app.")
		return nil
	}
	fmt.Println("Open it, set a password and scan the QR code with an authenticator app.")
	fmt.Println("Send the link only to that person; anyone holding it can claim the account.")
	return nil
}
