package httpapi

// The whole way of a request for a code, and the ceilings set in Admin.
// Needs a migrated Postgres, as the app's own role (OTP_TEST_DB) and as its
// owner to read the Activity log (SHOP_TEST_DB), and an empty Redis of its own
// (OTP_TEST_REDIS), which is wiped.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
)

type fakeSMS struct {
	n   int
	err error
}

func (f *fakeSMS) Send(context.Context, string, string) error { f.n++; return f.err }

type busyRemote struct{}

func (busyRemote) Request(context.Context, string) (string, string, error) {
	return "", "", phone.ErrRateLimited
}
func (busyRemote) Verify(context.Context, string, string) error { return phone.ErrWrongCode }

func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("OTP_TEST_REDIS")
	if addr == "" {
		t.Skip("OTP_TEST_REDIS not set")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = rdb.Close() })
	if err := rdb.FlushDB(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
	return rdb
}

func TestCountersAlwaysEnd(t *testing.T) {
	rdb, ctx := testRedis(t), context.Background()
	s := &Server{Redis: rdb, Log: quiet()}
	rdb.Set(ctx, "old", "7", 0) // left without an end by the two commands
	if n, err := s.countIn(ctx, "old", time.Hour); err != nil || n != 8 || rdb.PTTL(ctx, "old").Val() <= 0 {
		t.Errorf("old: %d %v ttl %v", n, err, rdb.PTTL(ctx, "old").Val())
	}
	s.countIn(ctx, "new", time.Hour)
	first := rdb.PTTL(ctx, "new").Val()
	time.Sleep(20 * time.Millisecond)
	s.countIn(ctx, "new", time.Hour)
	if now := rdb.PTTL(ctx, "new").Val(); first <= 0 || now >= first {
		t.Errorf("the window must not start over: %v then %v", first, now)
	}
	for range 3 {
		countDown.Run(ctx, rdb, []string{"gone"})
	}
	if rdb.Exists(ctx, "gone").Val() != 0 {
		t.Error("taking back made a counter")
	}
	if n, _ := countTry.Run(ctx, rdb, []string{"otp:l:none"}).Int64(); n != -1 || rdb.Exists(ctx, "otp:l:none").Val() != 0 {
		t.Error("a try on a code that is gone made a key")
	}
}

func TestGiveBackOnce(t *testing.T) {
	rdb, ctx := testRedis(t), context.Background()
	s, l, now := &Server{Redis: rdb, Log: quiet()}, otpLimits{10, 10, 10}, time.Now()
	used := func() []int {
		spans := budgetSpans(l, now)
		u, err := s.budgetUsed(ctx, spans[:])
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	_, other, _ := s.takeOTP(ctx, now, l)
	_, back, _ := s.takeOTP(ctx, now, l)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(back)
	}
	wg.Wait()
	if u := used(); u[0] != 1 || u[1] != 1 || u[2] != 1 {
		t.Errorf("after one place given back 20 times: %v", u)
	}
	spans := budgetSpans(l, now)
	rdb.Del(ctx, spans[0].key, spans[1].key, spans[2].key) // a new period
	other()
	if u := used(); u[0] != 0 || rdb.Exists(ctx, spans[0].key).Val() != 0 {
		t.Errorf("below zero or made anew: %v", u)
	}
}

type otpRig struct {
	s   *Server
	sms *fakeSMS
}

func newRig(t *testing.T) otpRig {
	t.Helper()
	dsn := os.Getenv("OTP_TEST_DB")
	if dsn == "" || os.Getenv("SHOP_TEST_DB") == "" {
		t.Skip("OTP_TEST_DB and SHOP_TEST_DB not set")
	}
	rdb := testRedis(t)
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	// The app's role may not delete; a test database starts with no row and
	// this puts the ceilings far away.
	if _, err := db.Exec(context.Background(), `UPDATE otp_budget SET per_hour = 1000, per_day = 1000, per_month = 1000`); err != nil {
		t.Fatal(err)
	}
	sealer, err := phone.NewCrypto(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	sms := &fakeSMS{}
	return otpRig{&Server{DB: db, Redis: rdb, Log: quiet(), Phone: sealer, OTP: phone.Provider{SMS: sms},
		OTPPerHour: 1000, OTPPerDay: 1000, OTPPerMonth: 1000}, sms}
}

// ask requests a code for a number; each call is its own browser and address.
func (g otpRig) ask(number string) (int, string) {
	r := httptest.NewRequest("POST", "/v1/auth/otp", strings.NewReader(`{"phone":"`+number+`","terms":true}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Login", "login"+number+"abcdefgh")
	r.Header.Set("X-Forwarded-For", "10.0.0."+number[len(number)-2:])
	w := httptest.NewRecorder()
	g.s.loginOTP(w, r)
	var e apiError
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	return w.Code, e.Error
}

func (g otpRig) keys(number string) (cooldown, day string) {
	e164, _ := phone.Normalize(number)
	hash := g.s.Phone.Hash(e164)
	return otpPhoneKey("cd", hash), otpPhoneKey("day", hash)
}

func (g otpRig) dayUsed() int {
	n, _ := g.s.Redis.Get(context.Background(), budgetSpans(otpLimits{}, time.Now())[1].key).Int()
	return n
}

func TestNoCodeBoxWithoutACode(t *testing.T) {
	ctx := context.Background()

	t.Run("sent", func(t *testing.T) {
		g := newRig(t)
		if code, e := g.ask("0810000001"); code != 200 {
			t.Fatal(code, e)
		}
		if _, e := g.ask("0810000001"); e != "otp_cooldown" {
			t.Error(e)
		}
	})

	t.Run("the budget cannot be asked", func(t *testing.T) {
		g := newRig(t)
		bad := budgetSpans(otpLimits{}, time.Now())[1].key
		g.s.Redis.LPush(ctx, bad, "x") // the script fails on this key
		cd, day := g.keys("0810000002")
		if code, e := g.ask("0810000002"); code != 503 || g.sms.n != 0 {
			t.Fatal(code, e)
		}
		if g.s.Redis.Exists(ctx, cd).Val() != 0 {
			t.Error("the cooldown stayed")
		}
		if n, _ := g.s.Redis.Get(ctx, day).Int(); n != 0 {
			t.Error("the number's count stayed", n)
		}
		g.s.Redis.Del(ctx, bad)
		if code, e := g.ask("0810000002"); code != 200 {
			t.Error("the next request must send", code, e)
		}
	})

	t.Run("still sending, or the clean-up was lost", func(t *testing.T) {
		g := newRig(t)
		cd, _ := g.keys("0810000003")
		g.s.Redis.Set(ctx, cd, "1", otpCooldown)
		if code, e := g.ask("0810000003"); code != 429 || e != "otp_pending" {
			t.Error(code, e)
		}
	})

	t.Run("the provider says too often", func(t *testing.T) {
		g := newRig(t)
		g.s.OTP = phone.Provider{Remote: busyRemote{}}
		cd, _ := g.keys("0810000004")
		if _, e := g.ask("0810000004"); e != "otp_rate_limited" {
			t.Fatal(e)
		}
		if g.s.Redis.Exists(ctx, cd).Val() != 0 || g.dayUsed() != 0 {
			t.Error("cooldown or budget kept", g.dayUsed())
		}
	})

	t.Run("sending failed: may have gone out", func(t *testing.T) {
		g := newRig(t)
		g.sms.err = errors.New("time-out")
		cd, _ := g.keys("0810000005")
		if _, e := g.ask("0810000005"); e != "sms_failed" {
			t.Fatal(e)
		}
		if g.s.Redis.Exists(ctx, cd).Val() != 0 || g.dayUsed() != 1 {
			t.Error("cooldown kept, or the place given back", g.dayUsed())
		}
	})

	t.Run("the number's daily limit", func(t *testing.T) {
		g := newRig(t)
		cd, day := g.keys("0810000006")
		g.s.Redis.Set(ctx, day, otpDailyLimit, time.Hour)
		if _, e := g.ask("0810000006"); e != "otp_daily_limit" {
			t.Fatal(e)
		}
		if g.s.Redis.Exists(ctx, cd).Val() != 0 {
			t.Error("the cooldown stayed")
		}
	})
}

func TestBudgetInAdmin(t *testing.T) {
	g := newRig(t)
	s, ctx := g.s, context.Background()
	sealer, err := adminauth.NewSealer(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	secret, _, err := adminauth.NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := sealer.Seal(secret)
	if err != nil {
		t.Fatal(err)
	}
	s.AdminSealer, s.AdminToken = sealer, "script-token"
	email := fmt.Sprintf("budget%d@example.test", time.Now().UnixNano())
	var id string
	if err := s.DB.QueryRow(ctx, `INSERT INTO admin_users (email, role, status, totp_enc, totp_last_step) VALUES ($1, 'owner', 'active', $2, 0) RETURNING id::text`,
		email, enc).Scan(&id); err != nil {
		t.Fatal(err)
	}

	// The script token may look, not change.
	call := func(p perm.Perm, h http.HandlerFunc, method, body string) int {
		r := httptest.NewRequest(method, "/v1/admin/system/otp-budget", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer script-token")
		w := httptest.NewRecorder()
		s.can(p, h)(w, r)
		return w.Code
	}
	if c := call(perm.SystemView, s.adminOTPBudget, "GET", ""); c != 200 {
		t.Error("look", c)
	}
	if c := call(perm.SystemOTPBudget, s.adminSetOTPBudget, "PUT", `{}`); c != 403 {
		t.Error("change without the permission", c)
	}
	if perm.ForRole("support", []string{string(perm.SystemOTPBudget)}).Has(perm.SystemOTPBudget) {
		t.Error("another role got the budget")
	}

	set := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("PUT", "/v1/admin/system/otp-budget", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(context.WithValue(r.Context(), adminKey, adminIdentity{ID: id, Email: email}))
		w := httptest.NewRecorder()
		s.adminSetOTPBudget(w, r)
		return w
	}
	if w := set(`{"hour":0,"day":1,"month":1,"code":"000000"}`); w.Code != 400 {
		t.Error("zero", w.Code)
	}
	if w := set(`{"hour":1,"day":1,"month":1,"code":"000000x"}`); w.Code != 400 {
		t.Error("wrong code", w.Code, w.Body)
	}
	code := adminauth.TOTPCode(secret, time.Now().Unix()/30)
	w := set(`{"hour":50,"day":10,"month":1000,"reason":"uat","code":"` + code + `"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"day":10`) || !strings.Contains(w.Body.String(), email) {
		t.Fatal(w.Code, w.Body)
	}
	var logged int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM admin_audit WHERE admin_id = $1 AND action = 'otp_budget_set'
		AND detail->'to'->>'day' = '10' AND detail->'from'->>'day' = '1000'`, id).Scan(&logged); err != nil || logged != 1 {
		t.Error("audit", logged, err)
	}

	// In force at once, and told at 70, 90 and 100%.
	mark := time.Now()
	for i := range 11 {
		status, e := g.ask(fmt.Sprintf("08200000%02d", i+10))
		if want := map[bool]int{true: 200, false: 429}[i < 10]; status != want {
			t.Fatal(i, status, e)
		}
	}
	// The app may write the Activity log, not read it.
	owner, err := pgx.Connect(ctx, os.Getenv("SHOP_TEST_DB"))
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(ctx)
	rows, err := owner.Query(ctx, `SELECT target_id, (detail->>'percent')::int FROM activity_outbox
		WHERE action = 'otp.budget_alert' AND at >= $1 ORDER BY id`, mark.Add(-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var span string
		var p int
		if err := rows.Scan(&span, &p); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s %d", span, p))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if want := "day 70,day 90,day 100"; strings.Join(got, ",") != want {
		t.Errorf("alerts %v, want %s", got, want)
	}
	v, err := s.budgetView(ctx)
	if err != nil || v.Rows[1].Used != 10 || v.Rows[1].Left != 0 || v.Rows[0].Left != 40 {
		t.Error("view", v.Rows, err)
	}
}
