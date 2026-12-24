package httpapi

// Counters with a window (rate limits). The count and its end are set in one
// step in Redis: with two commands, a Redis that stops answering in between
// leaves a counter that never ends and locks its owner out for good.

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// countUp adds one. A counter without an end (new, or left by the old two
// commands) gets one.
var countUp = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if redis.call('PTTL', KEYS[1]) < 0 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return n`)

// countDown takes one back, only from a counter that is there and above zero.
var countDown = redis.NewScript(`
if tonumber(redis.call('GET', KEYS[1]) or '0') > 0 then return redis.call('DECR', KEYS[1]) end
return 0`)

// countTry adds one to the wrong-code count of a code that is still there; -1
// = it is gone, so a new hash without an end is not made.
var countTry = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then return -1 end
return redis.call('HINCRBY', KEYS[1], 'tries', 1)`)

func (s *Server) countIn(ctx context.Context, key string, window time.Duration) (int64, error) {
	return countUp.Run(ctx, s.Redis, []string{key}, window.Milliseconds()).Int64()
}
