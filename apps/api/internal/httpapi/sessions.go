package httpapi

// Customer sessions. A session is opened only after an OTP and kept in Redis
// (hash "sess:<sha256 of the token>"), so it can be ended at once: by the
// customer (log out), by customer care, or when the account is blocked.
//
//   - LINE app: the token is kept by the page and sent as a bearer token. It
//     lasts line_max_days, and only for the LINE account it was opened from.
//   - app.sluxpop.com: the token is a cookie the page cannot read
//     (__Host-sid: HttpOnly, Secure, SameSite=Lax). It ends when unused for
//     web_idle_minutes ("remember this device") or web_short_minutes (not
//     remembered; the cookie also goes when the browser closes), and in any
//     case web_max_days after the OTP.
//
// The lengths are set in the console (login_settings).

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/auth"
)

const (
	sessKey     = "sess:"   // + token hash
	sessUserKey = "sess:u:" // + user id: the hashes of their sessions
	sessCookie  = "__Host-sid"
	// The idle clock is pushed back at most this often, not on every request.
	sessTouchEvery = time.Minute
)

// loginRules are the console's login_settings, with the defaults of
// migration 0032 when they cannot be read.
type loginRules struct {
	WebIdle    time.Duration
	WebMax     time.Duration
	WebShort   time.Duration
	LineMax    time.Duration
	MinAge     int
	TermsURL   string
	PrivacyURL string
}

var defaultLoginRules = loginRules{
	WebIdle: 7 * 24 * time.Hour, WebMax: 30 * 24 * time.Hour, WebShort: 30 * time.Minute,
	LineMax: 60 * 24 * time.Hour, MinAge: 10,
}

type rulesCache struct {
	mu    sync.Mutex
	rules loginRules
	at    time.Time
}

// loginRules reads login_settings, at most every 30 seconds.
func (s *Server) loginRules(ctx context.Context) loginRules {
	s.rules.mu.Lock()
	defer s.rules.mu.Unlock()
	if !s.rules.at.IsZero() && time.Since(s.rules.at) < 30*time.Second {
		return s.rules.rules
	}
	var idle, max, short, line int
	r := loginRules{}
	err := s.DB.QueryRow(ctx, `SELECT web_idle_minutes, web_max_days, web_short_minutes, line_max_days, min_age, terms_url, privacy_url
		FROM login_settings`).Scan(&idle, &max, &short, &line, &r.MinAge, &r.TermsURL, &r.PrivacyURL)
	if err != nil {
		s.Log.Warn("login settings", "err", err)
		if s.rules.at.IsZero() {
			return defaultLoginRules
		}
		return s.rules.rules
	}
	r.WebIdle = time.Duration(idle) * time.Minute
	r.WebMax = time.Duration(max) * 24 * time.Hour
	r.WebShort = time.Duration(short) * time.Minute
	r.LineMax = time.Duration(line) * 24 * time.Hour
	s.rules.rules, s.rules.at = r, time.Now()
	return r
}

func (s *Server) forgetLoginRules() {
	s.rules.mu.Lock()
	s.rules.at = time.Time{}
	s.rules.mu.Unlock()
}

// sessionLife: how long a new session lasts in all (max) and unused (idle; 0 = no idle limit).
func sessionLife(r loginRules, web, remember bool) (max, idle time.Duration) {
	if !web {
		return r.LineMax, 0
	}
	if remember {
		return r.WebMax, r.WebIdle
	}
	return r.WebMax, r.WebShort
}

// sessionTTL: how long Redis keeps the session from now.
func sessionTTL(now, ends time.Time, idle time.Duration) time.Duration {
	ttl := ends.Sub(now)
	if idle > 0 && idle < ttl {
		ttl = idle
	}
	return ttl
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type newSession struct {
	UserID   string
	Line     string
	Web      bool
	Remember bool
	Profile  bool
}

// openSession stores a new session and returns its token and when it ends
// if left unused.
func (s *Server) openSession(ctx context.Context, n newSession) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	id := hashToken(token)
	rules := s.loginRules(ctx)
	max, idle := sessionLife(rules, n.Web, n.Remember)
	now := time.Now()
	ends := now.Add(max)
	ttl := sessionTTL(now, ends, idle)

	pipe := s.Redis.TxPipeline()
	pipe.HSet(ctx, sessKey+id,
		"u", n.UserID, "l", n.Line, "w", flag(n.Web), "r", flag(n.Remember), "p", flag(n.Profile),
		"a", ends.Unix(), "i", int64(idle.Seconds()), "t", now.Unix())
	pipe.Expire(ctx, sessKey+id, ttl)
	pipe.SAdd(ctx, sessUserKey+n.UserID, id)
	pipe.Expire(ctx, sessUserKey+n.UserID, max+24*time.Hour)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", time.Time{}, err
	}
	return token, now.Add(ttl), nil
}

func flag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

var errNoSession = errors.New("no session")

// loadSession finds the session of token. errNoSession: none (ended,
// expired or made up); any other error: Redis could not be asked.
func (s *Server) loadSession(ctx context.Context, token string) (auth.Session, error) {
	if token == "" || len(token) > 100 {
		return auth.Session{}, errNoSession
	}
	id := hashToken(token)
	m, err := s.Redis.HGetAll(ctx, sessKey+id).Result()
	if err != nil {
		return auth.Session{}, err
	}
	if len(m) == 0 || m["u"] == "" {
		return auth.Session{}, errNoSession
	}
	now := time.Now()
	ends, _ := strconv.ParseInt(m["a"], 10, 64)
	if now.Unix() >= ends {
		s.Redis.Del(ctx, sessKey+id)
		return auth.Session{}, errNoSession
	}
	idle, _ := strconv.ParseInt(m["i"], 10, 64)
	touched, _ := strconv.ParseInt(m["t"], 10, 64)
	if idle > 0 && now.Sub(time.Unix(touched, 0)) >= sessTouchEvery {
		pipe := s.Redis.Pipeline()
		pipe.HSet(ctx, sessKey+id, "t", now.Unix())
		pipe.Expire(ctx, sessKey+id, sessionTTL(now, time.Unix(ends, 0), time.Duration(idle)*time.Second))
		if _, err := pipe.Exec(ctx); err != nil {
			s.Log.Warn("session touch", "err", err)
		}
	}
	return auth.Session{
		ID: id, UserID: m["u"], Line: m["l"], Web: m["w"] == "1", Profile: m["p"] == "1", PhoneVerified: true,
	}, nil
}

// closeSession ends one session.
func (s *Server) closeSession(ctx context.Context, sess auth.Session) error {
	pipe := s.Redis.TxPipeline()
	pipe.Del(ctx, sessKey+sess.ID)
	pipe.SRem(ctx, sessUserKey+sess.UserID, sess.ID)
	_, err := pipe.Exec(ctx)
	return err
}

// endSessions ends every session of the customer, on every device.
func (s *Server) endSessions(ctx context.Context, userID string) error {
	ids, err := s.Redis.SMembers(ctx, sessUserKey+userID).Result()
	if err != nil {
		return err
	}
	keys := []string{sessUserKey + userID}
	for _, id := range ids {
		keys = append(keys, sessKey+id)
	}
	return s.Redis.Del(ctx, keys...).Err()
}

// countSessions: how many sessions of the customer are still open.
func (s *Server) countSessions(ctx context.Context, userID string) int {
	ids, err := s.Redis.SMembers(ctx, sessUserKey+userID).Result()
	if err != nil {
		return 0
	}
	n := 0
	for _, id := range ids {
		if ok, _ := s.Redis.Exists(ctx, sessKey+id).Result(); ok == 1 {
			n++
		} else {
			s.Redis.SRem(ctx, sessUserKey+userID, id)
		}
	}
	return n
}

// Sets the profile flag only on sessions that still exist (HSET on a gone
// key would make one that never expires).
var markProfile = redis.NewScript(`
for _, k in ipairs(KEYS) do
  if redis.call('EXISTS', k) == 1 then redis.call('HSET', k, 'p', '1') end
end
return 0`)

// profileGiven marks every session of the customer: name and birth date are in.
func (s *Server) profileGiven(ctx context.Context, userID string) error {
	ids, err := s.Redis.SMembers(ctx, sessUserKey+userID).Result()
	if err != nil || len(ids) == 0 {
		return err
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = sessKey + id
	}
	return markProfile.Run(ctx, s.Redis, keys).Err()
}

// The session cookie of app.sluxpop.com. remember=false: gone when the
// browser closes. ttl 0 or less: removed.
func setSessionCookie(w http.ResponseWriter, token string, remember bool, ttl time.Duration) {
	c := &http.Cookie{
		Name: sessCookie, Value: token, Path: "/",
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
	switch {
	case ttl <= 0:
		c.Value, c.MaxAge = "", -1
	case remember:
		c.MaxAge = int(ttl.Seconds())
	}
	http.SetCookie(w, c)
}

// sessionToken: the bearer token (LINE app), else the cookie (web).
func sessionToken(r *http.Request) (token string, cookie bool) {
	if t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return t, false
	}
	if c, err := r.Cookie(sessCookie); err == nil {
		return c.Value, true
	}
	return "", false
}
