// Package queue implements first-come-first-served claiming for campaigns.
//
// The API only touches Redis when a user presses "รับสิทธิ์": one Lua script
// atomically de-duplicates the user, hands out the next queue number and
// appends the request to the campaign's stream. It answers in milliseconds,
// however many people press at once.
//
// The worker (Processor) then walks each campaign's stream strictly in order,
// one worker per campaign at a time, writes the outcome to Postgres and
// marks the campaign full when capacity is reached; requests after that are
// turned away at the door.
package queue

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Status of one user's request in one campaign.
const (
	StatusQueued   = "queued"
	StatusGranted  = "granted"
	StatusFull     = "full"
	StatusRejected = "rejected"
)

var ErrFull = errors.New("campaign full")

// Keys share the {campaignID} hash tag so they stay on one Redis Cluster slot.
type keys struct{ cid string }

func (k keys) stream() string { return "q:{" + k.cid + "}:stream" }
func (k keys) seq() string    { return "q:{" + k.cid + "}:seq" }  // last queue number handed out
func (k keys) req() string    { return "q:{" + k.cid + "}:req" }  // userID -> queue number
func (k keys) status() string { return "q:{" + k.cid + "}:st" }   // userID -> status
func (k keys) full() string   { return "q:{" + k.cid + "}:full" } // set when no more seats
func (k keys) done() string   { return "q:{" + k.cid + "}:done" } // highest queue number processed
func (k keys) lock() string   { return "q:{" + k.cid + "}:lock" } // one worker per campaign

const activeSet = "q:active" // campaigns that may have unprocessed requests

// UserClaimsKey caches the campaigns a person has won (Homepage "claimed"
// badges). The worker deletes it when the person wins; it also expires.
func UserClaimsKey(userID string) string { return "uc:" + userID }

var enqueueScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[5]) == 1 then
  local q = redis.call('HGET', KEYS[1], ARGV[1])
  if q then return {0, tonumber(q)} end
  return {-1, 0}
end
local q = redis.call('HGET', KEYS[1], ARGV[1])
if q then return {0, tonumber(q)} end
local n = redis.call('INCR', KEYS[2])
if tonumber(ARGV[3]) > 0 and n > tonumber(ARGV[3]) then
  return {-1, 0}
end
redis.call('HSET', KEYS[1], ARGV[1], n)
redis.call('HSET', KEYS[4], ARGV[1], 'queued')
redis.call('XADD', KEYS[3], '*', 'u', ARGV[1], 'q', n, 's', ARGV[4])
redis.call('SADD', KEYS[6], ARGV[2])
return {1, n}
`)

type Queue struct{ R *redis.Client }

// Enqueue puts the user in line. queueLimit caps how many requests are
// accepted (0 = no cap); beyond it the answer is ErrFull straight away.
// Pressing again returns the same queue number (fresh=false). source is where
// the person opened the campaign from, kept with the claim.
func (q *Queue) Enqueue(ctx context.Context, campaignID, userID, source string, queueLimit int) (n int64, fresh bool, err error) {
	k := keys{campaignID}
	res, err := enqueueScript.Run(ctx, q.R,
		[]string{k.req(), k.seq(), k.stream(), k.status(), k.full(), activeSet},
		userID, campaignID, queueLimit, source,
	).Int64Slice()
	if err != nil {
		return 0, false, err
	}
	switch res[0] {
	case -1:
		return 0, false, ErrFull
	case 0:
		return res[1], false, nil
	default:
		return res[1], true, nil
	}
}

type State struct {
	QueueNo   int64  `json:"queueNo"`
	Status    string `json:"status"`    // "" when the user has not queued
	Processed int64  `json:"processed"` // queue numbers handled so far
	Full      bool   `json:"full"`
}

func (q *Queue) State(ctx context.Context, campaignID, userID string) (State, error) {
	k := keys{campaignID}
	pipe := q.R.Pipeline()
	qn := pipe.HGet(ctx, k.req(), userID)
	st := pipe.HGet(ctx, k.status(), userID)
	done := pipe.Get(ctx, k.done())
	full := pipe.Exists(ctx, k.full())
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return State{}, err
	}
	s := State{Status: st.Val(), Full: full.Val() == 1}
	s.QueueNo, _ = strconv.ParseInt(qn.Val(), 10, 64)
	s.Processed, _ = strconv.ParseInt(done.Val(), 10, 64)
	return s, nil
}

func (q *Queue) IsFull(ctx context.Context, campaignID string) (bool, error) {
	n, err := q.R.Exists(ctx, keys{campaignID}.full()).Result()
	return n == 1, err
}

// lock / unlock ------------------------------------------------------------------

var unlockScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) end
return 0`)

func (q *Queue) tryLock(ctx context.Context, cid, owner string, ttl time.Duration) (bool, error) {
	return q.R.SetNX(ctx, keys{cid}.lock(), owner, ttl).Result()
}

func (q *Queue) unlock(ctx context.Context, cid, owner string) {
	unlockScript.Run(ctx, q.R, []string{keys{cid}.lock()}, owner) //nolint:errcheck
}

func (q *Queue) ensureGroup(ctx context.Context, cid string) error {
	err := q.R.XGroupCreateMkStream(ctx, keys{cid}.stream(), group, "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return fmt.Errorf("create group: %w", err)
	}
	return nil
}

const (
	group    = "claim"
	consumer = "w" // one consumer name: a restarted worker picks up its own pending entries
)
