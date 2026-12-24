package httpapi

// The ceilings on the SMS bill: how many codes the platform sends in an hour,
// a day and a month (Thai time), everyone together. Set in .env, 0 = no limit.
//
// A place is taken before the message is sent, in one step in Redis, so any
// number of requests at once cannot go past a ceiling. Without an answer from
// Redis nothing is sent. The place is given back only when we know nothing was
// sent: after a time-out the message may still have gone out, and been paid.

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

// budgetWarnPercent: from here the status page and the log warn.
const budgetWarnPercent = 80

type budgetSpan struct {
	name  string // for the log
	thai  string // for the status page
	key   string
	limit int
	keep  time.Duration
}

func (s *Server) budgetSpans(now time.Time) [3]budgetSpan {
	th := now.In(ict)
	return [3]budgetSpan{
		{"hour", "ชั่วโมงนี้", "rl:otp:all:" + now.UTC().Format("2006010215"), s.OTPPerHour, 2 * time.Hour},
		{"day", "วันนี้", "otp:all:d:" + th.Format("20060102"), s.OTPPerDay, 48 * time.Hour},
		{"month", "เดือนนี้", "otp:all:m:" + th.Format("200601"), s.OTPPerMonth, 33 * 24 * time.Hour},
	}
}

// takeBudget: KEYS = the spans, ARGV = limit, seconds to keep, for each.
// Returns {the span that is full or 0, count, count, count}. Counts all of
// them or none.
var takeBudget = redis.NewScript(`
local out = {0}
for i, k in ipairs(KEYS) do
  local n = tonumber(redis.call('GET', k) or '0')
  local limit = tonumber(ARGV[i * 2 - 1])
  if limit > 0 and n >= limit then out[1] = i end
  out[i + 1] = n
end
if out[1] > 0 then return out end
for i, k in ipairs(KEYS) do
  out[i + 1] = redis.call('INCR', k)
  if out[i + 1] == 1 then redis.call('EXPIRE', k, ARGV[i * 2]) end
end
return out`)

// takeOTP takes a place for one code. ok=false: a ceiling is reached. giveBack
// returns the place.
func (s *Server) takeOTP(ctx context.Context, now time.Time) (ok bool, giveBack func(), err error) {
	spans := s.budgetSpans(now)
	keys, args := make([]string, len(spans)), make([]any, 0, 2*len(spans))
	for i, b := range spans {
		keys[i] = b.key
		args = append(args, b.limit, int(b.keep.Seconds()))
	}
	n, err := takeBudget.Run(ctx, s.Redis, keys, args...).Int64Slice()
	if err != nil {
		return false, nil, err
	}
	if full := n[0]; full > 0 {
		b := spans[full-1]
		s.Log.ErrorContext(ctx, "otp budget used up: no more codes for now", "span", b.name, "limit", b.limit)
		return false, nil, nil
	}
	for i, b := range spans {
		// Exactly one request sees this count, so it is said once.
		if b.limit > 0 && n[i+1] == int64(budgetWarnAt(b.limit)) {
			s.Log.WarnContext(ctx, "otp budget nearly used up", "span", b.name, "sent", n[i+1], "limit", b.limit)
		}
	}
	return true, func() {
		pipe := s.Redis.Pipeline()
		for _, k := range keys {
			pipe.Decr(context.WithoutCancel(ctx), k)
		}
		if _, err := pipe.Exec(context.WithoutCancel(ctx)); err != nil {
			s.Log.Warn("otp budget give back", "err", err)
		}
	}, nil
}

func budgetWarnAt(limit int) int { return max((limit*budgetWarnPercent+99)/100, 1) }

// budgetPart adds the ceilings to the SMS line of the status page.
func (s *Server) budgetPart(ctx context.Context, p systemPart, now time.Time) systemPart {
	spans := s.budgetSpans(now)
	used := make([]int, len(spans))
	for i, b := range spans {
		n, err := s.Redis.Get(ctx, b.key).Int()
		if err != nil && err != redis.Nil {
			return p
		}
		used[i] = n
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
		switch {
		case used[i] >= b.limit:
			p.State = partDown
			p.Todo = fmt.Sprintf("ถึงเพดาน OTP ของ%sแล้ว หยุดส่งรหัสชั่วคราว ลูกค้าที่ยังไม่เข้าสู่ระบบจะเข้าไม่ได้ ถ้าต้องส่งต่อ เพิ่ม %s ใน .env", b.thai, budgetSetting[b.name])
		case used[i] >= budgetWarnAt(b.limit) && p.State == partOK:
			p.State = partWarn
			p.Todo = fmt.Sprintf("ใช้ OTP ของ%sเกิน %d%% ของเพดานแล้ว", b.thai, budgetWarnPercent)
		}
	}
	return p
}

var budgetSetting = map[string]string{"hour": "OTP_PER_HOUR", "day": "OTP_PER_DAY", "month": "OTP_PER_MONTH"}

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
