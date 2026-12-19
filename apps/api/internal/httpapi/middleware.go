package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/auth"
)

type ctxKey int

const sessionKey ctxKey = 1

func sessionFrom(r *http.Request) (auth.Session, bool) {
	s, ok := r.Context().Value(sessionKey).(auth.Session)
	return s, ok
}

// userSession finds the request's session. ok=false with failed=true: Redis
// could not be asked (the reply is written); otherwise there is none.
func (s *Server) userSession(w http.ResponseWriter, r *http.Request) (sess auth.Session, ok, failed bool) {
	token, cookie := sessionToken(r)
	if token == "" {
		return sess, false, false
	}
	if cookie && r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
		s.logForeignOrigin(r)
		writeErr(w, http.StatusForbidden, "bad_origin", "ข้อมูลไม่ถูกต้อง")
		return sess, false, true
	}
	sess, err := s.loadSession(r.Context(), token)
	if errors.Is(err, errNoSession) {
		return sess, false, false
	}
	if err != nil {
		s.Log.Error("load session", "err", err)
		writeErr(w, http.StatusServiceUnavailable, "internal", "ระบบขัดข้อง ลองใหม่อีกครั้ง")
		return sess, false, true
	}
	return sess, true, false
}

func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok, failed := s.userSession(w, r)
		if failed {
			return
		}
		if !ok {
			writeErr(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบใหม่")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), sessionKey, sess)))
	}
}

func (s *Server) optionalUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok, failed := s.userSession(w, r)
		if failed {
			return
		}
		if ok {
			r = r.WithContext(context.WithValue(r.Context(), sessionKey, sess))
		}
		next(w, r)
	}
}

// readJSON decodes a small JSON body (64 KB cap) into v.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return false
	}
	return true
}

type apiError struct {
	Error   string `json:"error"`   // stable code for the client
	Message string `json:"message"` // Thai text to show the user
	Extra   any    `json:"extra,omitempty"`
	Ref     string `json:"ref,omitempty"` // the request's reference code, for Support
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	noteError(w, code)
	writeJSON(w, status, apiError{Error: code, Message: msg, Ref: w.Header().Get("X-Request-Id")})
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// isInvalidInput reports Postgres rejecting a value, e.g. a malformed UUID in the URL.
func isInvalidInput(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "22P02" || pg.Code == "22023")
}
