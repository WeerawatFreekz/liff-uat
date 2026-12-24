package httpapi

// Admin console sign-in: email + password, then a 6-digit code from an
// authenticator app (or a one-time recovery code). A successful sign-in sets
// an HttpOnly cookie that JavaScript cannot read; the session lives in
// Postgres so it can be revoked.

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
)

const (
	adminCookie      = "adm_session"
	adminSessionTTL  = 8 * time.Hour
	adminIdleTimeout = time.Hour
	adminMFATTL      = 5 * time.Minute
	adminSetupTTL    = 15 * time.Minute
	adminMaxFailures = 5
	adminLockFor     = 15 * time.Minute
	adminIPLimit     = 30 // sign-in attempts per IP per 15 minutes
)

const adminKey ctxKey = 2

type adminIdentity struct {
	ID       string // empty for the script token
	Email    string
	Role     string // a roles.id; empty for the script token
	RoleName string
	Perms    perm.Set // what this person may do; see can
	ViaToken bool
}

func adminFrom(r *http.Request) adminIdentity {
	a, _ := r.Context().Value(adminKey).(adminIdentity)
	return a
}

// clientIP is the visitor's address. Each proxy of ours adds the address it
// was called from at the end of X-Forwarded-For; whatever comes before that
// was written by the visitor and may be made up. So it is read from the end:
// the last address that is not one of our own (private) ones. Caddy is the
// only way in. With a CDN in front, its addresses would have to be skipped too.
func clientIP(r *http.Request) string {
	list := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	first := ""
	for i := len(list) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(list[i]))
		if err != nil {
			break // not written by our proxies, nor is anything before it
		}
		a = a.Unmap().WithZone("")
		first = a.String()
		if !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() {
			return first
		}
	}
	if first != "" { // the visitor is on our own network too
		return first
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// allow counts one hit against key and reports whether it is within limit.
// Without an answer from Redis it is: a hiccup should not lock everyone out, and
// the account lock still applies. Where that costs money, use within.
func (s *Server) allow(ctx context.Context, key string, limit int64, window time.Duration) bool {
	ok, err := s.within(ctx, key, limit, window)
	return ok || err != nil
}

// within is allow for what must not go on unchecked: the caller gets the error.
func (s *Server) within(ctx context.Context, key string, limit int64, window time.Duration) (bool, error) {
	n, err := s.Redis.Incr(ctx, key).Result()
	if err != nil {
		return false, err
	}
	if n == 1 {
		s.Redis.Expire(ctx, key, window)
	}
	return n <= limit, nil
}

func (s *Server) audit(ctx context.Context, r *http.Request, adminID, actor, action, target string, detail map[string]any) {
	if detail == nil {
		detail = map[string]any{}
	}
	raw, _ := json.Marshal(detail)
	var id any
	if adminID != "" {
		id = adminID
	}
	// One statement: the admin's own log and the Activity log get the line
	// together or not at all.
	e := adminActivity(ctx, adminID, actor, action, target, clientIP(r), detail)
	e.ActorRole = adminFrom(r).Role
	if _, err := s.DB.Exec(context.WithoutCancel(ctx),
		`WITH a AS (INSERT INTO admin_audit (admin_id, actor, action, target, ip, detail) VALUES ($1, $2, $3, $4, $5, $6))
		 `+activity.InsertSQL(7),
		append([]any{id, actor, action, target, clientIP(r), string(raw)}, e.Args()...)...); err != nil {
		s.Log.ErrorContext(ctx, "admin audit", "err", err, "action", action)
	}
}

// adminActivity turns an admin_audit line into an Activity log entry.
func adminActivity(ctx context.Context, adminID, actor, action, target, ip string, detail map[string]any) activity.Entry {
	e := activity.Entry{
		RequestID: reqid.From(ctx), ActorType: activity.Admin, ActorID: adminID,
		Action: "admin." + strings.TrimSuffix(action, "_"), TargetID: target, IP: ip, Detail: detail,
	}
	switch actor {
	case "token":
		e.ActorType, e.ActorID = activity.Token, "token"
	case "customer": // a customer's own sign-in moved their LINE account
		e.ActorType, e.ActorID, e.Action = activity.Customer, target, "customer."+strings.TrimPrefix(action, "customer_")
	}
	if strings.HasSuffix(action, "_failed") {
		e.Result = activity.Denied
	}
	return e
}

// can lets a signed-in Admin (or the script token) through only with
// permission p. A refusal is written to the Activity log.
func (s *Server) can(p perm.Perm, next http.HandlerFunc) http.HandlerFunc {
	return s.canAny([]perm.Perm{p}, next)
}

// canAny: one of these permissions is enough.
func (s *Server) canAny(ps []perm.Perm, next http.HandlerFunc) http.HandlerFunc {
	return s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		a := adminFrom(r)
		if !slices.ContainsFunc(ps, a.Perms.Has) {
			actor := a.Email
			if a.ViaToken {
				actor = "token"
			}
			e := adminActivity(r.Context(), a.ID, actor, "permission_denied", r.Pattern, clientIP(r), nil)
			e.TargetType, e.Result, e.Reason, e.ActorRole = "route", activity.Denied, permNames(ps), a.Role
			if err := activity.Add(context.WithoutCancel(r.Context()), s.DB, e); err != nil {
				s.Log.ErrorContext(r.Context(), "activity log", "err", err)
			}
			writeErr(w, http.StatusForbidden, "no_permission", "บัญชีนี้ไม่มีสิทธิ์ทำรายการนี้ ติดต่อ Super Admin")
			return
		}
		next(w, r)
	})
}

func permNames(ps []perm.Perm) string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = string(p)
	}
	return strings.Join(names, " | ")
}

// auditAs records an action by whoever is signed in.
func (s *Server) auditAs(r *http.Request, action, target string, detail map[string]any) {
	a := adminFrom(r)
	actor := a.Email
	if a.ViaToken {
		actor = "token"
	}
	s.audit(r.Context(), r, a.ID, actor, action, target, detail)
}

// requireAdmin accepts a signed-in admin (cookie) or, for scripts only, the
// ADMIN_TOKEN bearer token when it is configured.
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			if s.AdminToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.AdminToken)) == 1 {
				next(w, r.WithContext(context.WithValue(r.Context(), adminKey, adminIdentity{Email: "token", ViaToken: true, Perms: perm.ForToken()})))
				return
			}
			s.Log.WarnContext(r.Context(), "wrong admin token", "ip", clientIP(r), "path", r.URL.Path)
			writeErr(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบ")
			return
		}
		c, err := r.Cookie(adminCookie)
		if err != nil || c.Value == "" {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบ")
			return
		}
		// Cross-site request forgery: the cookie is SameSite=Strict, and
		// changes must also come as JSON from our own origin.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || !sameOrigin(r) {
				s.logForeignOrigin(r)
				writeErr(w, http.StatusForbidden, "forbidden", "คำขอไม่ถูกต้อง")
				return
			}
		}
		ctx := r.Context()
		idHash := adminauth.HashToken(c.Value)
		var a adminIdentity
		var lastSeen time.Time
		var stored []string
		err = s.DB.QueryRow(ctx, `
			SELECT u.id::text, u.email, u.role, r.name, r.permissions, s.last_seen_at
			FROM admin_sessions s JOIN admin_users u ON u.id = s.admin_id JOIN roles r ON r.id = u.role
			WHERE s.id_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND u.status = 'active'`,
			idHash).Scan(&a.ID, &a.Email, &a.Role, &a.RoleName, &stored, &lastSeen)
		a.Perms = perm.ForRole(a.Role, stored)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				s.Log.Error("admin session", "err", err)
			}
			clearAdminCookie(w)
			writeErr(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบ")
			return
		}
		if time.Since(lastSeen) > adminIdleTimeout {
			s.DB.Exec(ctx, `UPDATE admin_sessions SET revoked_at = now() WHERE id_hash = $1`, idHash) //nolint:errcheck
			clearAdminCookie(w)
			writeErr(w, http.StatusUnauthorized, "session_idle", "ไม่ได้ใช้งานนานเกินไป กรุณาเข้าสู่ระบบใหม่")
			return
		}
		if time.Since(lastSeen) > time.Minute {
			s.DB.Exec(ctx, `UPDATE admin_sessions SET last_seen_at = now() WHERE id_hash = $1`, idHash) //nolint:errcheck
		}
		next(w, r.WithContext(context.WithValue(ctx, adminKey, a)))
	}
}

// sameOrigin: the change was asked for by a page of this same host. Browsers
// say so in Origin; the few old ones that leave it out send Referer. A request
// with neither did not come from our pages, so a cookie alone is not enough.
func sameOrigin(r *http.Request) bool {
	from := r.Header.Get("Origin")
	if from == "" {
		from = r.Header.Get("Referer")
	}
	u, err := url.Parse(from)
	return err == nil && u.Host != "" && u.Host == r.Host
}

// logForeignOrigin: a change turned away because no page of ours asked for it.
func (s *Server) logForeignOrigin(r *http.Request) {
	host := "none"
	for _, h := range []string{"Origin", "Referer"} {
		if v := r.Header.Get(h); v != "" {
			host = "unreadable"
			if u, err := url.Parse(v); err == nil && u.Host != "" {
				host = u.Host // not the path: it may carry someone else's data
			}
			break
		}
	}
	s.Log.WarnContext(r.Context(), "cookie write refused", "from", host, "host", r.Host, "ip", clientIP(r), "path", r.URL.Path)
}

func setAdminCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{
		Name: adminCookie, Value: value, Path: "/v1/admin",
		MaxAge: int(adminSessionTTL.Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

func clearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: adminCookie, Value: "", Path: "/v1/admin",
		MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

// errBadLogin is the one answer to every sign-in that fails, a locked account
// too: anything else would tell a stranger which emails are Admins.
const errBadLogin = "อีเมลหรือรหัสผ่านไม่ถูกต้อง หากกรอกผิดหลายครั้ง บัญชีจะถูกล็อก 15 นาที"

// maskEmail keeps enough to spot a typing mistake: what was typed for an
// account that does not exist may be a customer's address, or a password.
func maskEmail(v string) string {
	name, host, ok := strings.Cut(v, "@")
	if !ok || name == "" || len(host) > 100 {
		return "***"
	}
	first, _ := utf8.DecodeRuneInString(name)
	return string(first) + "***@" + host
}

func (s *Server) tooManyFromIP(w http.ResponseWriter, r *http.Request) bool {
	if s.allow(r.Context(), "adm:rl:"+clientIP(r), adminIPLimit, 15*time.Minute) {
		return false
	}
	// Once per address and quarter of an hour: the log is not theirs to fill.
	if s.allow(r.Context(), "adm:rl:said:"+clientIP(r), 1, 15*time.Minute) {
		s.audit(r.Context(), r, "", "-", "login_failed", "-", map[string]any{"reason": "too_many_from_ip"})
	}
	writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองหลายครั้งเกินไป กรุณารอ 15 นาที")
	return true
}

// recordFailure counts a wrong password or code and locks the account after
// adminMaxFailures in a row.
func (s *Server) recordFailure(ctx context.Context, r *http.Request, adminID, email string) {
	var locked bool
	err := s.DB.QueryRow(ctx, `
		UPDATE admin_users SET
		  failed_count = CASE WHEN failed_count + 1 >= $2 THEN 0 ELSE failed_count + 1 END,
		  locked_until = CASE WHEN failed_count + 1 >= $2 THEN now() + $3::interval ELSE locked_until END
		WHERE id = $1
		RETURNING failed_count = 0`, adminID, adminMaxFailures, fmt.Sprintf("%d seconds", int(adminLockFor.Seconds()))).Scan(&locked)
	if err != nil {
		s.Log.Error("admin failure count", "err", err)
		return
	}
	if locked {
		s.audit(ctx, r, adminID, email, "account_locked", email, map[string]any{"minutes": int(adminLockFor.Minutes())})
	}
}

func lockedMessage(until time.Time) string {
	return fmt.Sprintf("บัญชีถูกล็อกชั่วคราว ลองใหม่ใน %d นาที", int(time.Until(until).Minutes())+1)
}

// POST /v1/admin/auth/login {email, password} -> {mfaToken}
func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) || s.tooManyFromIP(w, r) {
		return
	}
	ctx := r.Context()
	email := strings.ToLower(strings.TrimSpace(in.Email))

	var id string
	var pwHash *string
	var status string
	var lockedUntil *time.Time
	err := s.DB.QueryRow(ctx,
		`SELECT id::text, password_hash, status, locked_until FROM admin_users WHERE email = $1`, email,
	).Scan(&id, &pwHash, &status, &lockedUntil)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.internal(w, "admin login", err)
		return
	}
	if err != nil || pwHash == nil || status != "active" {
		adminauth.BurnTime(in.Password) // same cost as a real check: does not reveal which emails exist
		who := email
		if err != nil { // no such account
			who = maskEmail(email)
		}
		s.audit(ctx, r, "", "-", "login_failed", who, map[string]any{"reason": "unknown_or_inactive"})
		writeErr(w, http.StatusUnauthorized, "bad_login", errBadLogin)
		return
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		adminauth.BurnTime(in.Password) // a right password is not told apart either
		s.audit(ctx, r, id, email, "login_failed", email, map[string]any{"reason": "locked"})
		writeErr(w, http.StatusUnauthorized, "bad_login", errBadLogin)
		return
	}
	if !adminauth.VerifyPassword(in.Password, *pwHash) {
		s.recordFailure(ctx, r, id, email)
		s.audit(ctx, r, id, email, "login_failed", email, map[string]any{"reason": "password"})
		writeErr(w, http.StatusUnauthorized, "bad_login", errBadLogin)
		return
	}

	token, hash, err := adminauth.NewToken()
	if err != nil {
		s.internal(w, "mfa token", err)
		return
	}
	if err := s.Redis.Set(ctx, "adm:mfa:"+hex.EncodeToString(hash), id, adminMFATTL).Err(); err != nil {
		s.internal(w, "mfa store", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mfaToken": token, "expiresIn": int(adminMFATTL.Seconds())})
}

// POST /v1/admin/auth/mfa {mfaToken, code} -> sets the session cookie
func (s *Server) adminMFA(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MFAToken string `json:"mfaToken"`
		Code     string `json:"code"`
	}
	if !readJSON(w, r, &in) || s.tooManyFromIP(w, r) {
		return
	}
	ctx := r.Context()
	key := "adm:mfa:" + hex.EncodeToString(adminauth.HashToken(in.MFAToken))
	id, err := s.Redis.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		writeErr(w, http.StatusUnauthorized, "mfa_expired", "หมดเวลา กรุณาเข้าสู่ระบบใหม่")
		return
	}
	if err != nil {
		s.internal(w, "mfa load", err)
		return
	}
	if !s.allow(ctx, key+":tries", 5, adminMFATTL) {
		s.Redis.Del(ctx, key)
		writeErr(w, http.StatusUnauthorized, "mfa_expired", "กรอกผิดหลายครั้ง กรุณาเข้าสู่ระบบใหม่")
		return
	}

	var email, status string
	var lockedUntil *time.Time
	if err := s.DB.QueryRow(ctx,
		`SELECT email, status, locked_until FROM admin_users WHERE id = $1`, id,
	).Scan(&email, &status, &lockedUntil); err != nil {
		s.internal(w, "mfa user", err)
		return
	}
	if status != "active" {
		writeErr(w, http.StatusUnauthorized, "bad_login", errBadLogin)
		return
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "locked", lockedMessage(*lockedUntil))
		return
	}

	method := "totp"
	ok := false
	if adminauth.LooksLikeRecovery(in.Code) {
		method = "recovery"
		tag, err := s.DB.Exec(ctx, `UPDATE admin_recovery_codes SET used_at = now()
			WHERE admin_id = $1 AND code_hash = $2 AND used_at IS NULL`, id, adminauth.HashRecovery(in.Code))
		ok = err == nil && tag.RowsAffected() == 1
	} else {
		ok = s.useTOTP(ctx, id, in.Code)
	}
	if !ok {
		s.recordFailure(ctx, r, id, email)
		s.audit(ctx, r, id, email, "mfa_failed", email, map[string]any{"method": method})
		writeErr(w, http.StatusUnauthorized, "bad_code", "รหัสไม่ถูกต้อง")
		return
	}

	s.Redis.Del(ctx, key, key+":tries")
	sessToken, sessHash, err := adminauth.NewToken()
	if err != nil {
		s.internal(w, "session token", err)
		return
	}
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO admin_sessions (id_hash, admin_id, expires_at, ip, user_agent)
		VALUES ($1, $2, now() + $3::interval, $4, $5)`,
		sessHash, id, fmt.Sprintf("%d seconds", int(adminSessionTTL.Seconds())), clientIP(r), ua); err != nil {
		s.internal(w, "session create", err)
		return
	}
	s.DB.Exec(ctx, `UPDATE admin_users SET failed_count = 0, locked_until = NULL, last_login_at = now() WHERE id = $1`, id) //nolint:errcheck

	var left int
	s.DB.QueryRow(ctx, `SELECT count(*) FROM admin_recovery_codes WHERE admin_id = $1 AND used_at IS NULL`, id).Scan(&left) //nolint:errcheck
	s.audit(ctx, r, id, email, "login", email, map[string]any{"method": method})
	setAdminCookie(w, sessToken)
	writeJSON(w, http.StatusOK, map[string]any{"email": email, "recoveryCodesLeft": left})
}

// GET /v1/admin/auth/me
func (s *Server) adminMe(w http.ResponseWriter, r *http.Request) {
	a := adminFrom(r)
	out := map[string]any{"email": a.Email, "role": a.Role, "roleName": a.RoleName, "permissions": a.Perms.List(),
		"viaToken": a.ViaToken, "imageUploads": s.Images != nil}
	if a.ID != "" {
		var left int
		s.DB.QueryRow(r.Context(), `SELECT count(*) FROM admin_recovery_codes WHERE admin_id = $1 AND used_at IS NULL`, a.ID).Scan(&left) //nolint:errcheck
		out["recoveryCodesLeft"] = left
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /v1/admin/auth/logout
func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(adminCookie); err == nil {
		// A session that is not revoked stays usable by anyone holding the
		// cookie, so a failure here must not look like a successful logout.
		if _, err := s.DB.Exec(r.Context(), `UPDATE admin_sessions SET revoked_at = now() WHERE id_hash = $1`, adminauth.HashToken(c.Value)); err != nil {
			s.internal(w, "logout", err)
			return
		}
	}
	s.auditAs(r, "logout", "", nil)
	clearAdminCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Setup: set a password and pair the authenticator app, from an invite or
// reset link (made by an owner in the console, or with `api -admin-invite
// <email>`). An "mfa" link asks for the password the person already has and
// replaces only the authenticator.

type setupPending struct {
	PasswordHash string `json:"p"`
	SecretEnc    []byte `json:"e"` // TOTP secret sealed with DATA_KEY, like the stored one
}

type setupAccount struct {
	id, email, kind string
	pwHash          *string
	lockedUntil     *time.Time
}

// setupAdmin returns the admin the setup token belongs to, if it is unused and unexpired.
func (s *Server) setupAdmin(ctx context.Context, token string) (a setupAccount, err error) {
	err = s.DB.QueryRow(ctx, `
		SELECT u.id::text, u.email, t.kind, u.password_hash, u.locked_until FROM admin_setup_tokens t JOIN admin_users u ON u.id = t.admin_id
		WHERE t.token_hash = $1 AND t.used_at IS NULL AND t.expires_at > now() AND u.status <> 'disabled'`,
		adminauth.HashToken(token)).Scan(&a.id, &a.email, &a.kind, &a.pwHash, &a.lockedUntil)
	return
}

func (s *Server) setupTokenOK(w http.ResponseWriter, r *http.Request, token string) (setupAccount, bool) {
	a, err := s.setupAdmin(r.Context(), token)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusBadRequest, "setup_invalid", "ลิงก์ตั้งค่าหมดอายุหรือถูกใช้ไปแล้ว ขอลิงก์ใหม่จากผู้ดูแลระบบ")
		return a, false
	}
	if err != nil {
		s.internal(w, "setup token", err)
		return a, false
	}
	return a, true
}

// POST /v1/admin/auth/setup/check {token} -> {email, kind}
func (s *Server) adminSetupCheck(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) || s.tooManyFromIP(w, r) {
		return
	}
	if a, ok := s.setupTokenOK(w, r, in.Token); ok {
		writeJSON(w, http.StatusOK, map[string]any{"email": a.email, "kind": a.kind, "minPassword": adminauth.MinPassword})
	}
}

// POST /v1/admin/auth/setup/start {token, password} -> {otpauthUri, secret}
func (s *Server) adminSetupStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) || s.tooManyFromIP(w, r) {
		return
	}
	a, ok := s.setupTokenOK(w, r, in.Token)
	if !ok {
		return
	}
	var pwHash string
	if a.kind == adminauth.LinkMFA {
		if a.lockedUntil != nil && a.lockedUntil.After(time.Now()) {
			writeErr(w, http.StatusTooManyRequests, "locked", lockedMessage(*a.lockedUntil))
			return
		}
		if a.pwHash == nil || !adminauth.VerifyPassword(in.Password, *a.pwHash) {
			s.recordFailure(r.Context(), r, a.id, a.email)
			s.audit(r.Context(), r, a.id, a.email, "setup_failed", a.email, map[string]any{"reason": "password"})
			writeErr(w, http.StatusBadRequest, "bad_password", "รหัสผ่านไม่ถูกต้อง ถ้าจำไม่ได้ ให้ผู้ดูแลระบบ Reset ทั้งรหัสผ่านและ MFA")
			return
		}
		pwHash = *a.pwHash
	} else {
		if adminauth.CheckPasswordPolicy(in.Password) != nil {
			writeErr(w, http.StatusBadRequest, "weak_password", fmt.Sprintf("รหัสผ่านต้องยาวอย่างน้อย %d ตัวอักษร", adminauth.MinPassword))
			return
		}
		var err error
		if pwHash, err = adminauth.HashPassword(in.Password); err != nil {
			s.internal(w, "hash password", err)
			return
		}
	}
	secretRaw, secretB32, err := adminauth.NewTOTPSecret()
	if err != nil {
		s.internal(w, "totp secret", err)
		return
	}
	sealed, err := s.AdminSealer.Seal(secretRaw)
	if err != nil {
		s.internal(w, "seal totp", err)
		return
	}
	raw, _ := json.Marshal(setupPending{PasswordHash: pwHash, SecretEnc: sealed})
	key := "adm:setup:" + hex.EncodeToString(adminauth.HashToken(in.Token))
	if err := s.Redis.Set(r.Context(), key, raw, adminSetupTTL).Err(); err != nil {
		s.internal(w, "setup store", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email":      a.email,
		"secret":     secretB32,
		"otpauthUri": adminauth.TOTPURI(s.AdminIssuer, a.email, secretB32),
	})
}

// POST /v1/admin/auth/setup/finish {token, code} -> {recoveryCodes}
func (s *Server) adminSetupFinish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
		Code  string `json:"code"`
	}
	if !readJSON(w, r, &in) || s.tooManyFromIP(w, r) {
		return
	}
	ctx := r.Context()
	a, ok := s.setupTokenOK(w, r, in.Token)
	if !ok {
		return
	}
	id, email := a.id, a.email
	key := "adm:setup:" + hex.EncodeToString(adminauth.HashToken(in.Token))
	raw, err := s.Redis.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		writeErr(w, http.StatusBadRequest, "setup_expired", "หมดเวลา กรุณาเริ่มตั้งรหัสผ่านใหม่")
		return
	}
	if err != nil {
		s.internal(w, "setup load", err)
		return
	}
	var p setupPending
	if err := json.Unmarshal(raw, &p); err != nil {
		s.internal(w, "setup decode", err)
		return
	}
	secret, err := s.AdminSealer.Open(p.SecretEnc)
	if err != nil {
		// Also a setup started before this change (old format): start again.
		writeErr(w, http.StatusBadRequest, "setup_expired", "หมดเวลา กรุณาเริ่มตั้งรหัสผ่านใหม่")
		return
	}
	step, valid := adminauth.VerifyTOTP(secret, in.Code, time.Now(), 0)
	if !valid {
		writeErr(w, http.StatusBadRequest, "bad_code", "รหัสไม่ถูกต้อง ตรวจว่าเวลาในมือถือตรง แล้วลองรหัสล่าสุด")
		return
	}
	enc, err := s.AdminSealer.Seal(secret)
	if err != nil {
		s.internal(w, "seal totp", err)
		return
	}
	var codes []string
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE admin_setup_tokens SET used_at = now()
			WHERE token_hash = $1 AND used_at IS NULL`, adminauth.HashToken(in.Token))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return pgx.ErrNoRows // used by a parallel request
		}
		if _, err := tx.Exec(ctx, `UPDATE admin_users SET password_hash = $2, totp_enc = $3, totp_last_step = $4,
			status = 'active', failed_count = 0, locked_until = NULL WHERE id = $1`, id, p.PasswordHash, enc, step); err != nil {
			return err
		}
		// A reset signs out every existing session and replaces the recovery codes.
		if _, err := tx.Exec(ctx, `UPDATE admin_sessions SET revoked_at = now() WHERE admin_id = $1 AND revoked_at IS NULL`, id); err != nil {
			return err
		}
		codes, err = adminauth.ReplaceRecoveryCodes(ctx, tx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusBadRequest, "setup_invalid", "ลิงก์ตั้งค่าถูกใช้ไปแล้ว")
		return
	}
	if err != nil {
		s.internal(w, "setup finish", err)
		return
	}
	s.Redis.Del(ctx, key)
	s.audit(ctx, r, id, email, "setup_completed", email, nil)
	writeJSON(w, http.StatusOK, map[string]any{"email": email, "recoveryCodes": codes})
}
