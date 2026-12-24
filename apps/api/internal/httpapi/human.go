package httpapi

// Bot check with Cloudflare Turnstile.
//
// The LIFF page solves a Turnstile challenge (usually without any click) and
// sends the token to POST /v1/human. We check it once with Cloudflare and keep
// a "human pass" in Redis for humanPassTTL. Sending an OTP and claiming a seat
// require the pass. So when a campaign opens and thousands press at once, the
// claim path only reads Redis: Cloudflare is never called at that moment.
//
// Off when TURNSTILE_SECRET_KEY is empty (local development).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	turnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	humanPassTTL       = 30 * time.Minute
	turnstileAction    = "liff"
)

type Turnstile struct {
	SiteKey  string // public, sent to the LIFF page
	Secret   string // backend .env only
	Hostname string // optional: the token must come from one of these hosts, comma-separated (e.g. liff-uat.sluxpop.com,app-uat.sluxpop.com)
	Client   *http.Client
	URL      string // tests only; default turnstileVerifyURL
}

func (t *Turnstile) Enabled() bool { return t != nil && t.Secret != "" }

type turnstileResult struct {
	Success    bool     `json:"success"`
	Hostname   string   `json:"hostname"`
	Action     string   `json:"action"`
	ErrorCodes []string `json:"error-codes"`
}

// Verify asks Cloudflare whether token is a fresh, valid solve. A false result
// with a nil error means "not human / expired / reused"; an error means
// Cloudflare could not be asked.
func (t *Turnstile) Verify(ctx context.Context, token, ip string) (bool, []string, error) {
	return t.VerifyAction(ctx, turnstileAction, token, ip)
}

// VerifyAction is Verify for a page with its own action (the website's form).
func (t *Turnstile) VerifyAction(ctx context.Context, action, token, ip string) (bool, []string, error) {
	if token == "" || len(token) > 2048 {
		return false, []string{"invalid-input-response"}, nil
	}
	form := url.Values{"secret": {t.Secret}, "response": {token}}
	if ip != "" {
		form.Set("remoteip", ip)
	}
	u := t.URL
	if u == "" {
		u = turnstileVerifyURL
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return false, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.Client.Do(req)
	if err != nil {
		return false, nil, err
	}
	defer resp.Body.Close()
	var res turnstileResult
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return false, nil, fmt.Errorf("siteverify: HTTP %d: %w", resp.StatusCode, err)
	}
	if !res.Success {
		for _, c := range res.ErrorCodes {
			if c == "internal-error" || c == "invalid-input-secret" || c == "missing-input-secret" {
				return false, res.ErrorCodes, fmt.Errorf("siteverify: %v", res.ErrorCodes)
			}
		}
		return false, res.ErrorCodes, nil
	}
	// Cloudflare's test keys report hostname "example.com" and no action, so
	// these checks only apply when a hostname is configured (real keys).
	if t.Hostname != "" && (!turnstileHost(t.Hostname, res.Hostname) || res.Action != action) {
		return false, []string{"wrong-hostname-or-action"}, nil
	}
	return true, nil, nil
}

func turnstileHost(list, host string) bool {
	for _, h := range strings.Split(list, ",") {
		if h = strings.TrimSpace(h); h != "" && strings.EqualFold(h, host) {
			return true
		}
	}
	return false
}

const humanKey = "human:"

// isHuman: an error means Redis could not be asked. The caller then refuses for
// now (checkUnavailable): not knowing is not a pass.
func (s *Server) isHuman(ctx context.Context, userID string) (bool, error) {
	if !s.Turnstile.Enabled() {
		return true, nil
	}
	n, err := s.Redis.Exists(ctx, humanKey+userID).Result()
	return n == 1, err
}

func writeHumanRequired(w http.ResponseWriter) {
	writeErr(w, http.StatusForbidden, "human_required", "กรุณายืนยันว่าไม่ใช่บอท แล้วลองอีกครั้ง")
}

// POST /v1/human {token} — exchange a Turnstile token for a human pass: the
// wallet's, or before a session the sign-in's (X-Login).
func (s *Server) human(w http.ResponseWriter, r *http.Request) {
	who := ""
	if sess, ok := sessionFrom(r); ok {
		who = sess.UserID
	} else if login, ok := loginID(w, r); ok {
		who = "l:" + login
	} else {
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !s.Turnstile.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "validFor": int(humanPassTTL.Seconds())})
		return
	}
	ctx := r.Context()
	// The widget refreshes its token every few minutes while the page is open;
	// this only stops a script from using us to hammer Cloudflare.
	if !s.allow(ctx, "rl:human:"+who, 30, 10*time.Minute) ||
		(s.OTPFixedCode == "" && !s.allow(ctx, "rl:human:ip:"+clientIP(r), 300, 10*time.Minute)) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	ok, codes, err := s.Turnstile.Verify(ctx, in.Token, clientIP(r))
	if err != nil {
		s.Log.Error("turnstile verify", "err", err)
		writeErr(w, http.StatusBadGateway, "human_check_unavailable", "ตรวจสอบไม่ได้ชั่วคราว ลองใหม่อีกครั้ง")
		return
	}
	if !ok {
		s.Log.Info("turnstile rejected", "who", who, "codes", codes)
		writeErr(w, http.StatusForbidden, "human_failed", "ยืนยันไม่สำเร็จ กรุณาลองใหม่")
		return
	}
	if err := s.Redis.Set(ctx, humanKey+who, "1", humanPassTTL).Err(); err != nil {
		s.internal(w, "human pass", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "validFor": int(humanPassTTL.Seconds())})
}
