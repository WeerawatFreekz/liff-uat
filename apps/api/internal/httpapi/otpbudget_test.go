package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/auth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
)

type countingSender struct{ n atomic.Int32 }

func (c *countingSender) Send(context.Context, string, string) error { c.n.Add(1); return nil }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// noRedis: a server whose Redis does not answer.
func noRedis(t *testing.T) (*Server, *countingSender) {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1, DialTimeout: 200 * time.Millisecond, DialerRetries: 1})
	t.Cleanup(func() { _ = rdb.Close() })
	sms := &countingSender{}
	return &Server{Redis: rdb, Log: quiet(), OTP: phone.Provider{SMS: sms}, OTPPerHour: 10, OTPPerDay: 10, OTPPerMonth: 10}, sms
}

func askOTP(s *Server) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/v1/auth/otp", strings.NewReader(`{"phone":"0812345678","terms":true}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Login", strings.Repeat("a", 20))
	w := httptest.NewRecorder()
	s.loginOTP(w, r)
	return w
}

func TestNoOTPWhenUnchecked(t *testing.T) {
	for name, ts := range map[string]*Turnstile{"bot check on": {SiteKey: "k", Secret: "s"}, "bot check off": nil} {
		s, sms := noRedis(t)
		s.Turnstile = ts
		w := askOTP(s)
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "human_check_unavailable") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
		if sms.n.Load() != 0 {
			t.Errorf("%s: an SMS was sent", name)
		}
	}
}

func TestNoClaimWhenUnchecked(t *testing.T) {
	s, _ := noRedis(t)
	s.Turnstile = &Turnstile{SiteKey: "k", Secret: "s"}
	r := httptest.NewRequest("POST", "/v1/campaigns/x/claim", nil)
	r = r.WithContext(context.WithValue(r.Context(), sessionKey, auth.Session{UserID: "u", PhoneVerified: true}))
	w := httptest.NewRecorder()
	s.claim(w, r) // no database: going past the check would panic
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// Admins can still sign in while Redis is down (their account lock is in the database).
func TestAllowStaysOpen(t *testing.T) {
	s, _ := noRedis(t)
	if !s.allow(context.Background(), "k", 1, time.Minute) {
		t.Error("allow must not lock everyone out")
	}
	if ok, err := s.within(context.Background(), "k", 1, time.Minute); ok || err == nil {
		t.Errorf("within: %v %v", ok, err)
	}
}

func TestBudgetSpans(t *testing.T) {
	s := &Server{}
	// 31 Dec 17:30 UTC is already 1 Jan in Thailand.
	b := s.budgetSpans(time.Date(2026, 12, 31, 17, 30, 0, 0, time.UTC))
	if b[1].key != "otp:all:d:20270101" || b[2].key != "otp:all:m:202701" {
		t.Errorf("%s %s", b[1].key, b[2].key)
	}
}

func TestWithBudget(t *testing.T) {
	s := &Server{OTPPerHour: 100, OTPPerDay: 1000, OTPPerMonth: 20000}
	spans := s.budgetSpans(time.Now())
	for _, c := range []struct {
		used  []int
		was   string
		state string
	}{
		{[]int{0, 799, 100}, partOK, partOK},
		{[]int{0, 800, 100}, partOK, partWarn},
		{[]int{100, 100, 100}, partOK, partDown},
		{[]int{0, 10, 20000}, partOK, partDown},
		{[]int{0, 900, 100}, partDown, partDown}, // the provider's trouble stays
	} {
		if p := withBudget(systemPart{State: c.was}, spans[:], c.used); p.State != c.state || (c.state != partOK && c.was == partOK && p.Todo == "") {
			t.Errorf("%v: %+v", c.used, p)
		}
	}
	if p := withBudget(systemPart{}, spans[:], []int{0, 5, 1234}); !strings.Contains(p.Text, "1,234 จากเพดาน 20,000") {
		t.Error(p.Text)
	}
	if p := withBudget(systemPart{State: partOK}, (&Server{}).unlimited(), []int{9, 9, 9}); p.State != partOK || p.Text != "" {
		t.Errorf("no limit: %+v", p)
	}
}

func (s *Server) unlimited() []budgetSpan { b := s.budgetSpans(time.Now()); return b[:] }

// Needs an empty Redis of its own: OTP_TEST_REDIS=127.0.0.1:6390
func TestBudgetAtOnce(t *testing.T) {
	addr := os.Getenv("OTP_TEST_REDIS")
	if addr == "" {
		t.Skip("OTP_TEST_REDIS not set")
	}
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: addr, PoolSize: 50})
	defer rdb.Close()
	now := time.Now()
	for _, c := range []struct{ hour, day, month, want int }{
		{0, 50, 0, 50}, {30, 50, 40, 30}, {100, 100, 7, 7}, {0, 0, 0, 200},
	} {
		s := &Server{Redis: rdb, Log: quiet(), OTPPerHour: c.hour, OTPPerDay: c.day, OTPPerMonth: c.month}
		keys := []string{}
		for _, b := range s.budgetSpans(now) {
			keys = append(keys, b.key)
		}
		rdb.Del(ctx, keys...)
		var got atomic.Int32
		var back func()
		var mu sync.Mutex
		var wg sync.WaitGroup
		for range 200 {
			wg.Go(func() {
				ok, b, err := s.takeOTP(ctx, now)
				if err != nil {
					t.Error(err)
				}
				if ok {
					got.Add(1)
					mu.Lock()
					back = b
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		if int(got.Load()) != c.want {
			t.Errorf("%+v: %d sent", c, got.Load())
		}
		for _, k := range keys {
			if n, _ := rdb.Get(ctx, k).Int(); n != c.want {
				t.Errorf("%+v: %s = %d", c, k, n)
			}
			if ttl := rdb.TTL(ctx, k).Val(); ttl <= 0 {
				t.Errorf("%s never ends", k)
			}
		}
		if c.want < 200 {
			back()
			if ok, _, _ := s.takeOTP(ctx, now); !ok {
				t.Error("a place given back can be taken again")
			}
			if ok, _, _ := s.takeOTP(ctx, now); ok {
				t.Error("only one place was given back")
			}
		}
		rdb.Del(ctx, keys...)
	}
}
