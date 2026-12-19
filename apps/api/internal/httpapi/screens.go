package httpapi

// Screen links: open the executive dashboard on a TV that stays on all day,
// where an admin sign-in (8 hours, 1 hour idle) would keep ending. The link
// is swapped for an HttpOnly cookie that only the dashboard's read endpoints
// accept, and an admin can switch each screen off at any time.

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
)

const (
	screenCookie = "scr_session"
	screenPath   = "/v1/admin/dashboard"
	screenTTL    = 180 * 24 * time.Hour
	maxScreens   = 50
)

type screenLink struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedBy  string     `json:"createdBy"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
}

const screenLive = `revoked_at IS NULL AND expires_at > now()`

// screenOK: the token belongs to a screen that is still allowed.
func (s *Server) screenOK(r *http.Request, token string) (expires time.Time, ok bool) {
	ctx := r.Context()
	var id string
	var seen *time.Time
	err := s.DB.QueryRow(ctx, `SELECT id::text, expires_at, last_seen_at FROM screen_links WHERE token_hash = $1 AND `+screenLive,
		adminauth.HashToken(token)).Scan(&id, &expires, &seen)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.Log.Error("screen link", "err", err)
		}
		return expires, false
	}
	if seen == nil || time.Since(*seen) > time.Minute {
		if _, err := s.DB.Exec(ctx, `UPDATE screen_links SET last_seen_at = now() WHERE id = $1`, id); err != nil {
			s.Log.Warn("screen last seen", "err", err)
		}
	}
	return expires, true
}

// requireScreen lets in a TV with a live screen cookie, or a signed-in admin.
func (s *Server) requireScreen(next http.HandlerFunc) http.HandlerFunc {
	admin := s.requireAdmin(next)
	return func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(screenCookie); err == nil && c.Value != "" {
			if _, ok := s.screenOK(r, c.Value); ok {
				next(w, r)
				return
			}
		}
		admin(w, r)
	}
}

// POST /v1/admin/dashboard/open {token} — the TV opened its link.
func (s *Server) openScreen(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || !sameOrigin(r) {
		s.logForeignOrigin(r)
		writeErr(w, http.StatusForbidden, "forbidden", "คำขอไม่ถูกต้อง")
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	expires, ok := s.screenOK(r, in.Token)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "bad_link", "ลิงก์จอนี้ถูกปิดหรือหมดอายุแล้ว")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: screenCookie, Value: in.Token, Path: screenPath,
		MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /v1/admin/screens
func (s *Server) adminScreens(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT id::text, name, created_by, created_at, expires_at, last_seen_at
		FROM screen_links WHERE `+screenLive+` ORDER BY created_at DESC`)
	if err != nil {
		s.internal(w, "screens", err)
		return
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (screenLink, error) {
		var x screenLink
		return x, r.Scan(&x.ID, &x.Name, &x.CreatedBy, &x.CreatedAt, &x.ExpiresAt, &x.LastSeenAt)
	})
	if err != nil {
		s.internal(w, "screens", err)
		return
	}
	writeJSON(w, http.StatusOK, append([]screenLink{}, list...))
}

// POST /v1/admin/screens {name} -> {token}. The token is shown this once.
func (s *Server) adminCreateScreen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 60 {
		writeErr(w, http.StatusBadRequest, "bad_request", "ตั้งชื่อจอ ไม่เกิน 60 ตัวอักษร")
		return
	}
	ctx := r.Context()
	var count int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM screen_links WHERE `+screenLive).Scan(&count); err != nil {
		s.internal(w, "count screens", err)
		return
	}
	if count >= maxScreens {
		writeErr(w, http.StatusConflict, "too_many", "มีจอครบ 50 จอแล้ว ปิดจอที่ไม่ใช้ก่อน")
		return
	}
	token, hash, err := adminauth.NewToken()
	if err != nil {
		s.internal(w, "screen token", err)
		return
	}
	var id string
	if err := s.DB.QueryRow(ctx, `
		INSERT INTO screen_links (name, token_hash, created_by, expires_at) VALUES ($1, $2, $3, $4) RETURNING id::text`,
		name, hash, adminFrom(r).Email, time.Now().Add(screenTTL)).Scan(&id); err != nil {
		s.internal(w, "create screen", err)
		return
	}
	s.auditAs(r, "screen_create", id, map[string]any{"name": name})
	writeJSON(w, http.StatusCreated, map[string]string{"token": token})
}

// DELETE /v1/admin/screens/{id} — the screen goes dark at its next refresh.
func (s *Server) adminRevokeScreen(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := s.DB.Exec(r.Context(), `UPDATE screen_links SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if isInvalidInput(err) || err == nil && tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบจอนี้")
		return
	}
	if err != nil {
		s.internal(w, "revoke screen", err)
		return
	}
	s.auditAs(r, "screen_revoke", id, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
