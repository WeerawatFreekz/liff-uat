package httpapi

// The ceilings on the SMS bill: how many codes the platform sends in an hour,
// a day and a month (Thai time), everyone together. Set in Admin (System
// page); until then from .env, where 0 = no limit.
//
// A place is taken before the message is sent, in one step in Redis, so any
// number of requests at once cannot go past a ceiling. Without an answer from
// Redis nothing is sent. The place is given back only when we know nothing was
// sent: after a time-out the message may still have gone out, and been paid.
// Each place has its own id, so it can be given back once and no more, also
// when the Redis client repeats a command.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
)

// budgetAlerts: the shares of a ceiling that are told, once each per period.
// The first is where the status page starts to warn.
var budgetAlerts = []int{70, 90, 100}

// reservationTTL: how long a place can still be given back.
const reservationTTL = 10 * time.Minute

type otpLimits struct {
	Hour  int `json:"hour"`
	Day   int `json:"day"`
	Month int `json:"month"`
}

type otpBudgetSetting struct {
	otpLimits
	ChangedBy string // "" = still the values in .env
	ChangedAt *time.Time
}

// otpBudget reads the ceilings in force. It is asked for every code, so a
// change in Admin works at once.
func (s *Server) otpBudget(ctx context.Context) (otpBudgetSetting, error) {
	var b otpBudgetSetting
	err := s.DB.QueryRow(ctx, `SELECT per_hour, per_day, per_month, changed_by, changed_at FROM otp_budget`).
		Scan(&b.Hour, &b.Day, &b.Month, &b.ChangedBy, &b.ChangedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return otpBudgetSetting{otpLimits: otpLimits{s.OTPPerHour, s.OTPPerDay, s.OTPPerMonth}}, nil
	}
	return b, err
}

type budgetSpan struct {
	name  string // for the log
	thai  string // for the status page
	key   string
	limit int
	keep  time.Duration
}

func budgetSpans(l otpLimits, now time.Time) [3]budgetSpan {
	th := now.In(ict)
	return [3]budgetSpan{
		{"hour", "ชั่วโมงนี้", "rl:otp:all:" + now.UTC().Format("2006010215"), l.Hour, 2 * time.Hour},
		{"day", "วันนี้", "otp:all:d:" + th.Format("20060102"), l.Day, 48 * time.Hour},
		{"month", "เดือนนี้", "otp:all:m:" + th.Format("200601"), l.Month, 33 * 24 * time.Hour},
	}
}

// takeBudget: KEYS = the reservation, then the spans; ARGV = the reservation's
// seconds, then limit and seconds to keep for each span. Returns {the span
// that is full or 0, count, count, count}. Counts all of them or none.
var takeBudget = redis.NewScript(`
local out = {0}
local had = redis.call('EXISTS', KEYS[1]) == 1
for i = 2, #KEYS do
  local n = tonumber(redis.call('GET', KEYS[i]) or '0')
  local limit = tonumber(ARGV[(i - 1) * 2])
  if not had and limit > 0 and n >= limit then out[1] = i - 1 end
  out[i] = n
end
if had or out[1] > 0 then return out end
redis.call('SET', KEYS[1], '1', 'EX', ARGV[1])
for i = 2, #KEYS do
  out[i] = redis.call('INCR', KEYS[i])
  if redis.call('TTL', KEYS[i]) < 0 then redis.call('EXPIRE', KEYS[i], ARGV[(i - 1) * 2 + 1]) end
end
return out`)

// giveBudget returns the place of one reservation, once: KEYS as above.
var giveBudget = redis.NewScript(`
if redis.call('DEL', KEYS[1]) == 0 then return 0 end
for i = 2, #KEYS do
  if tonumber(redis.call('GET', KEYS[i]) or '0') > 0 then redis.call('DECR', KEYS[i]) end
end
return 1`)

// takeOTP takes a place for one code. ok=false: a ceiling is reached. giveBack
// returns the place; calling it again does nothing.
func (s *Server) takeOTP(ctx context.Context, now time.Time, l otpLimits) (ok bool, giveBack func(), err error) {
	spans := budgetSpans(l, now)
	keys := []string{"otp:res:" + rand.Text()}
	args := []any{int(reservationTTL.Seconds())}
	for _, b := range spans {
		keys = append(keys, b.key)
		args = append(args, b.limit, int(b.keep.Seconds()))
	}
	giveBack = func() {
		if err := giveBudget.Run(context.WithoutCancel(ctx), s.Redis, keys).Err(); err != nil {
			s.Log.Warn("otp budget give back", "err", err)
		}
	}
	n, err := takeBudget.Run(ctx, s.Redis, keys, args...).Int64Slice()
	if err != nil {
		giveBack() // the place may be taken with only the answer lost
		return false, giveBack, err
	}
	s.alertBudget(ctx, spans[:], n[1:])
	if full := n[0]; full > 0 {
		b := spans[full-1]
		s.Log.ErrorContext(ctx, "otp budget used up: no more codes for now", "span", b.name, "limit", b.limit)
		return false, giveBack, nil
	}
	return true, giveBack, nil
}

// budgetAt is the count that reaches percent of a ceiling.
func budgetAt(limit, percent int) int { return max((limit*percent+99)/100, 1) }

// budgetLevel is the highest share of budgetAlerts that used has reached; 0 = none.
func budgetLevel(used, limit int) int {
	for _, p := range slices.Backward(budgetAlerts) {
		if limit > 0 && used >= budgetAt(limit, p) {
			return p
		}
	}
	return 0
}

// alertBudget tells each share once per period, in the log and the Activity
// log. A new ceiling is told anew.
func (s *Server) alertBudget(ctx context.Context, spans []budgetSpan, used []int64) {
	ctx = context.WithoutCancel(ctx)
	for i, b := range spans {
		level := budgetLevel(int(used[i]), b.limit)
		if level == 0 {
			continue
		}
		first, err := s.Redis.SetNX(ctx, fmt.Sprintf("otp:alert:%s:%d:%d", b.key, b.limit, level), "1", b.keep).Result()
		if err != nil || !first {
			continue
		}
		log := s.Log.WarnContext
		if level == 100 {
			log = s.Log.ErrorContext
		}
		log(ctx, "otp budget alert", "span", b.name, "percent", level, "sent", used[i], "limit", b.limit)
		if s.DB == nil { // tests
			continue
		}
		if err := activity.Add(ctx, s.DB, activity.Entry{
			RequestID: reqid.From(ctx), ActorType: activity.System, Action: "otp.budget_alert",
			TargetType: "otp_budget", TargetID: b.name, Result: activity.OK,
			Detail: map[string]any{"percent": level, "sent": used[i], "limit": b.limit},
		}); err != nil {
			s.Log.ErrorContext(ctx, "activity log", "err", err)
		}
	}
}

// budgetUsed is how much of each span is used.
func (s *Server) budgetUsed(ctx context.Context, spans []budgetSpan) ([]int, error) {
	used := make([]int, len(spans))
	for i, b := range spans {
		n, err := s.Redis.Get(ctx, b.key).Int()
		if err != nil && !errors.Is(err, redis.Nil) {
			return nil, err
		}
		used[i] = n
	}
	return used, nil
}

// budgetPart adds the ceilings to the SMS line of the status page.
func (s *Server) budgetPart(ctx context.Context, p systemPart, now time.Time) systemPart {
	b, err := s.otpBudget(ctx)
	if err != nil {
		return p
	}
	spans := budgetSpans(b.otpLimits, now)
	used, err := s.budgetUsed(ctx, spans[:])
	if err != nil {
		return p
	}
	return withBudget(p, spans[:], used)
}

func withBudget(p systemPart, spans []budgetSpan, used []int) systemPart {
	for i, b := range spans {
		if b.limit == 0 {
			continue
		}
		if b.name != "hour" { // the hour is told only when it is short
			p.Text += fmt.Sprintf(" · %sใช้ %s จากเพดาน %s", b.thai, commas(used[i]), commas(b.limit))
		}
		switch level := budgetLevel(used[i], b.limit); {
		case level == 100:
			p.State = partDown
			p.Todo = fmt.Sprintf("ถึงเพดาน OTP ของ%sแล้ว หยุดส่งรหัสชั่วคราว ลูกค้าที่ยังไม่เข้าสู่ระบบจะเข้าไม่ได้ ถ้าต้องส่งต่อ เพิ่มเพดานที่การ์ด งบ OTP ด้านบน", b.thai)
		case level > 0 && p.State != partDown:
			p.State = partWarn
			p.Todo = fmt.Sprintf("ใช้ OTP ของ%sเกิน %d%% ของเพดานแล้ว", b.thai, level)
		}
	}
	return p
}

func commas(n int) string {
	t := fmt.Sprint(n)
	for i := len(t) - 3; i > 0; i -= 3 {
		t = t[:i] + "," + t[i:]
	}
	return t
}

// checkUnavailable: whether this may go on could not be checked. Nothing is
// sent or given; the person tries again.
func (s *Server) checkUnavailable(w http.ResponseWriter, what string, err error) {
	s.Log.Error(what, "err", err, "request_id", w.Header().Get("X-Request-Id"))
	writeErr(w, http.StatusServiceUnavailable, "human_check_unavailable", "ตรวจสอบไม่ได้ชั่วคราว ลองใหม่อีกครั้ง")
}
