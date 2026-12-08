package httpapi

// Admin accounts, from the console. Only an owner may change them, with a
// fresh code from their own authenticator each time: a session left open or
// stolen is not enough. The script token cannot, it has no second factor.
//
// No email is sent: the owner gets a one-time link and passes it on.

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
)

const (
	inviteLinkTTL = 24 * time.Hour
	resetLinkTTL  = time.Hour // a full reset's link opens the account by itself
)

func (s *Server) requireOwner(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if a := adminFrom(r); a.ViaToken || a.Role != adminauth.RoleOwner {
			writeErr(w, http.StatusForbidden, "owner_only", "เฉพาะผู้ดูแลระบบเท่านั้น")
			return
		}
		next(w, r)
	})
}

// useTOTP takes a code from the account's authenticator; a code works once.
func (s *Server) useTOTP(ctx context.Context, id, code string) bool {
	var enc []byte
	var last int64
	if err := s.DB.QueryRow(ctx, `SELECT totp_enc, totp_last_step FROM admin_users WHERE id = $1 AND status = 'active'`, id).Scan(&enc, &last); err != nil {
		return false
	}
	secret, err := s.AdminSealer.Open(enc)
	if err != nil {
		s.Log.Error("open totp secret", "err", err) // DATA_KEY changed? the admin needs a reset
		return false
	}
	step, ok := adminauth.VerifyTOTP(secret, code, time.Now(), last)
	if !ok {
		return false
	}
	// Only one request can move the step forward.
	tag, err := s.DB.Exec(ctx, `UPDATE admin_users SET totp_last_step = $2 WHERE id = $1 AND totp_last_step < $2`, id, step)
	return err == nil && tag.RowsAffected() == 1
}

// confirmCode: the signed-in admin proves it is them, with their own code.
func (s *Server) confirmCode(w http.ResponseWriter, r *http.Request, code string) bool {
	a := adminFrom(r)
	if a.ID == "" {
		writeErr(w, http.StatusForbidden, "forbidden", "ต้องเข้าสู่ระบบด้วยบัญชีของตัวเอง")
		return false
	}
	if !s.allow(r.Context(), "adm:confirm:"+a.ID, 10, 15*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองหลายครั้งเกินไป กรุณารอ 15 นาที")
		return false
	}
	if !s.useTOTP(r.Context(), a.ID, strings.TrimSpace(code)) {
		s.auditAs(r, "confirm_failed", a.Email, nil)
		writeErr(w, http.StatusBadRequest, "bad_code", "รหัส 6 หลักของคุณไม่ถูกต้อง หรือเคยใช้ไปแล้ว รอรหัสถัดไปแล้วลองใหม่")
		return false
	}
	s.Redis.Del(r.Context(), "adm:confirm:"+a.ID)
	return true
}

type adminUser struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	Status        string     `json:"status"` // pending (has not finished setup) | active | disabled
	HasPassword   bool       `json:"hasPassword"`
	LastLoginAt   *time.Time `json:"lastLoginAt"`
	RecoveryLeft  int        `json:"recoveryLeft"`
	LinkExpiresAt *time.Time `json:"linkExpiresAt"` // an unused setup link that still works
}

// GET /v1/admin/users
func (s *Server) adminUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT u.id::text, u.email, u.role, u.status, u.password_hash IS NOT NULL, u.last_login_at,
		       (SELECT count(*) FROM admin_recovery_codes c WHERE c.admin_id = u.id AND c.used_at IS NULL)::int,
		       (SELECT max(t.expires_at) FROM admin_setup_tokens t WHERE t.admin_id = u.id AND t.used_at IS NULL AND t.expires_at > now())
		FROM admin_users u ORDER BY u.status = 'disabled', u.email`)
	var list []adminUser
	if err == nil {
		list, err = pgx.CollectRows(rows, pgx.RowToStructByPos[adminUser])
	}
	if err != nil {
		s.internal(w, "list admins", err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func validRole(r string) bool { return r == adminauth.RoleOwner || r == adminauth.RoleOperator }

type setupLink struct {
	Email     string    `json:"email"`
	Token     string    `json:"token"` // shown once; only its hash is stored
	ExpiresAt time.Time `json:"expiresAt"`
}

// changeUser runs a change in a transaction that holds every owner's row, so
// two owners cannot remove each other at the same moment and leave none.
func (s *Server) changeUser(ctx context.Context, actor string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text FROM admin_users WHERE role = 'owner' AND status = 'active' ORDER BY id FOR UPDATE`)
		if err != nil {
			return err
		}
		owners, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, o := range owners {
			if o == actor {
				return fn(tx)
			}
		}
		return badInput{"บัญชีของคุณไม่ใช่ผู้ดูแลระบบแล้ว"}
	})
}

func (s *Server) userChanged(w http.ResponseWriter, what string, err error) bool {
	msg, bad := asBadInput(err)
	switch {
	case err == nil:
		return true
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีบัญชีอีเมลนี้แล้ว")
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบบัญชีนี้")
	default:
		s.internal(w, what, err)
	}
	return false
}

// POST /v1/admin/users {email, role, code} -> the link to pass on
func (s *Server) adminInviteUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
		Code  string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 200 {
		writeErr(w, http.StatusBadRequest, "bad_request", "อีเมลไม่ถูกต้อง")
		return
	}
	if !validRole(in.Role) {
		writeErr(w, http.StatusBadRequest, "bad_request", "กรุณาเลือกสิทธิ์")
		return
	}
	if !s.confirmCode(w, r, in.Code) {
		return
	}
	ctx := r.Context()
	out := setupLink{Email: email}
	err := s.changeUser(ctx, adminFrom(r).ID, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO admin_users (email, role) VALUES ($1, $2) RETURNING id::text`, email, in.Role).Scan(&id)
		if err == nil {
			out.Token, out.ExpiresAt, err = adminauth.IssueLink(ctx, tx, id, adminauth.LinkFull, inviteLinkTTL)
		}
		return err
	})
	if !s.userChanged(w, "invite admin", err) {
		return
	}
	s.auditAs(r, "admin_invite", email, map[string]any{"role": in.Role})
	writeJSON(w, http.StatusCreated, out)
}

// POST /v1/admin/users/{id}/reset {kind, code} -> the link to pass on.
// mfa: phone and recovery codes lost, the password stays. full: everything.
// Either way the account is signed out and cannot sign in until the link is used.
func (s *Server) adminResetUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind string `json:"kind"`
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Kind != adminauth.LinkMFA && in.Kind != adminauth.LinkFull {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	id, me := r.PathValue("id"), adminFrom(r).ID
	if id == me {
		writeErr(w, http.StatusBadRequest, "self", "Reset บัญชีของตัวเองที่นี่ไม่ได้ ให้ผู้ดูแลระบบคนอื่นทำให้")
		return
	}
	if !s.confirmCode(w, r, in.Code) {
		return
	}
	ctx := r.Context()
	var out setupLink
	err := s.changeUser(ctx, me, func(tx pgx.Tx) error {
		var has bool
		if err := tx.QueryRow(ctx, `SELECT email, password_hash IS NOT NULL FROM admin_users WHERE id = $1 FOR UPDATE`, id).Scan(&out.Email, &has); err != nil {
			return err
		}
		mfa, ttl := in.Kind == adminauth.LinkMFA, resetLinkTTL
		if mfa && !has {
			return badInput{"บัญชีนี้ยังไม่มีรหัสผ่าน ใช้ \"ออกลิงก์ตั้งค่าใหม่\" แทน"}
		}
		if mfa {
			ttl = inviteLinkTTL
		}
		if err := adminauth.Wipe(ctx, tx, id, "pending", mfa); err != nil {
			return err
		}
		var err error
		out.Token, out.ExpiresAt, err = adminauth.IssueLink(ctx, tx, id, in.Kind, ttl)
		return err
	})
	if !s.userChanged(w, "reset admin", err) {
		return
	}
	s.auditAs(r, "admin_reset", out.Email, map[string]any{"kind": in.Kind})
	writeJSON(w, http.StatusOK, out)
}

// PATCH /v1/admin/users/{id} {role, disabled, code}. A disabled account comes
// back with a full reset.
func (s *Server) adminUpdateUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Role     *string `json:"role"`
		Disabled bool    `json:"disabled"`
		Code     string  `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Role == nil && !in.Disabled || in.Role != nil && !validRole(*in.Role) {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	id, me := r.PathValue("id"), adminFrom(r).ID
	if id == me {
		writeErr(w, http.StatusBadRequest, "self", "เปลี่ยนสิทธิ์หรือปิดบัญชีของตัวเองไม่ได้ ให้ผู้ดูแลระบบคนอื่นทำให้")
		return
	}
	if !s.confirmCode(w, r, in.Code) {
		return
	}
	ctx := r.Context()
	var email string
	err := s.changeUser(ctx, me, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `UPDATE admin_users SET role = COALESCE($2, role) WHERE id = $1 RETURNING email`, id, in.Role).Scan(&email); err != nil {
			return err
		}
		if in.Disabled {
			return adminauth.Wipe(ctx, tx, id, "disabled", false)
		}
		return nil
	})
	if !s.userChanged(w, "update admin", err) {
		return
	}
	if in.Disabled {
		s.auditAs(r, "admin_disable", email, nil)
	}
	if in.Role != nil {
		s.auditAs(r, "admin_role", email, map[string]any{"role": *in.Role})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /v1/admin/auth/recovery {code} — the signed-in admin's own recovery
// codes were lost: ten new ones, while they still have the authenticator.
func (s *Server) adminNewRecovery(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) || !s.confirmCode(w, r, in.Code) {
		return
	}
	a := adminFrom(r)
	var codes []string
	err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) (err error) {
		codes, err = adminauth.ReplaceRecoveryCodes(r.Context(), tx, a.ID)
		return err
	})
	if err != nil {
		s.internal(w, "new recovery codes", err)
		return
	}
	s.auditAs(r, "recovery_codes_new", a.Email, nil)
	writeJSON(w, http.StatusOK, map[string]any{"email": a.Email, "recoveryCodes": codes})
}
