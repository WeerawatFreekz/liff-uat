package httpapi

// One sign-in for the shop's two websites (account. and vendor.). A session
// cookie belongs to one host, so the page the person leaves asks for a pass
// and puts it in the link's #part, which browsers never send; the page they
// arrive at trades it for a cookie of its own. A pass works once, for a
// minute, in the same browser. The new session ends when the first one would
// have, and signing out of either ends both.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	passKey = "sess:pass:" // + pass hash: the session it came from
	passTTL = time.Minute
)

// POST /v1/auth/pass -> {"pass": "..."}
func (s *Server) sessionPass(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	if !sess.Web {
		writeErr(w, http.StatusForbidden, "web_only", "ใช้ได้เฉพาะบนเว็บ")
		return
	}
	ctx := r.Context()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		s.internal(w, "session pass", err)
		return
	}
	pass := base64.RawURLEncoding.EncodeToString(raw)
	key := passKey + hashToken(pass)
	pipe := s.Redis.TxPipeline()
	pipe.HSet(ctx, key, "s", sess.ID, "b", hashToken(r.UserAgent()))
	pipe.Expire(ctx, key, passTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		s.internal(w, "session pass", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"pass": pass})
}

// takePass reads a pass and deletes it in one step, so it can be used once.
var takePass = redis.NewScript(`
local v = redis.call('HMGET', KEYS[1], 's', 'b')
redis.call('DEL', KEYS[1])
return {v[1] or '', v[2] or ''}`)

// POST /v1/auth/pass/use {"pass": "..."} -> a session cookie for this host.
func (s *Server) useSessionPass(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Pass string `json:"pass"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	refuse := func() {
		writeErr(w, http.StatusUnauthorized, "pass_expired", "ลิงก์เข้าระบบหมดอายุแล้ว กรุณาเข้าระบบใหม่")
	}
	if len(in.Pass) < 40 || len(in.Pass) > 64 || !s.allow(ctx, "rl:pass:"+clientIP(r), 60, time.Minute) {
		refuse()
		return
	}
	got, err := takePass.Run(ctx, s.Redis, []string{passKey + hashToken(in.Pass)}).StringSlice()
	if err != nil {
		s.internal(w, "use session pass", err)
		return
	}
	if len(got) != 2 || got[0] == "" || got[1] != hashToken(r.UserAgent()) {
		refuse()
		return
	}
	token, user, remember, ends, err := s.copySession(ctx, got[0])
	if err != nil {
		s.internal(w, "copy session", err)
		return
	}
	if token == "" { // signed out or blocked in the meantime
		refuse()
		return
	}
	noteActor(w, user)
	setSessionCookie(w, token, remember, time.Until(ends))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// copySession opens a second session like the one with hash from, with the
// same end and in the same group (see closeGroup). No token: from is gone.
func (s *Server) copySession(ctx context.Context, from string) (token, user string, remember bool, ends time.Time, err error) {
	m, err := s.Redis.HGetAll(ctx, sessKey+from).Result()
	if err != nil || m["u"] == "" || m["w"] != "1" {
		return "", "", false, ends, err
	}
	end, _ := strconv.ParseInt(m["a"], 10, 64)
	idle, _ := strconv.ParseInt(m["i"], 10, 64)
	ends, now := time.Unix(end, 0), time.Now()
	if !now.Before(ends) {
		return "", "", false, ends, nil
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", "", false, ends, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	id, group := hashToken(token), m["g"]
	if group == "" {
		group = from
	}
	pipe := s.Redis.TxPipeline()
	pipe.HSet(ctx, sessKey+id, "u", m["u"], "l", m["l"], "w", "1", "r", m["r"], "p", m["p"], "a", end, "i", idle, "t", now.Unix(), "g", group)
	pipe.Expire(ctx, sessKey+id, sessionTTL(now, ends, time.Duration(idle)*time.Second))
	pipe.SAdd(ctx, sessUserKey+m["u"], id)
	if _, err = pipe.Exec(ctx); err != nil {
		return "", "", false, ends, err
	}
	return token, m["u"], m["r"] == "1", ends, nil
}

// closeGroup ends a session and those opened from it or beside it by a pass.
func (s *Server) closeGroup(ctx context.Context, userID, id string) error {
	group, err := s.Redis.HGet(ctx, sessKey+id, "g").Result()
	if err != nil && err != redis.Nil {
		return err
	}
	if group == "" {
		group = id
	}
	ids, err := s.Redis.SMembers(ctx, sessUserKey+userID).Result()
	if err != nil {
		return err
	}
	gone := []string{id}
	for _, x := range ids {
		if x == id {
			continue
		}
		g, err := s.Redis.HGet(ctx, sessKey+x, "g").Result()
		if err != nil && err != redis.Nil {
			return err
		}
		if x == group || g == group {
			gone = append(gone, x)
		}
	}
	pipe := s.Redis.TxPipeline()
	for _, x := range gone {
		pipe.Del(ctx, sessKey+x)
		pipe.SRem(ctx, sessUserKey+userID, x)
	}
	_, err = pipe.Exec(ctx)
	return err
}
