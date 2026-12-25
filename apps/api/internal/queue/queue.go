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

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
)

// Status of one user's request in one campaign.
const (
	StatusQueued   = "queued"
	StatusGranted  = "granted"
	StatusFull     = "full"
	StatusRejected = "rejected"
	// The chosen branch has no seats left but another has: not final, the
	// person may press again for another branch. Never stored in Postgres.
	StatusBranchFull = "branch_full"
)

var (
	ErrFull       = errors.New("campaign full")
	ErrBranchFull = errors.New("branch full")
)

// Keys share the {campaignID} hash tag so they stay on one Redis Cluster slot.
type keys struct{ cid string }

func (k keys) stream() string { return "q:{" + k.cid + "}:stream" }
func (k keys) seq() string    { return "q:{" + k.cid + "}:seq" }   // last queue number handed out
func (k keys) req() string    { return "q:{" + k.cid + "}:req" }   // userID -> queue number
func (k keys) status() string { return "q:{" + k.cid + "}:st" }    // userID -> status
func (k keys) full() string   { return "q:{" + k.cid + "}:full" }  // set when no more seats
func (k keys) seats() string  { return "q:{" + k.cid + "}:seats" } // seats after some were added; see Reopen
func (k keys) done() string   { return "q:{" + k.cid + "}:done" }  // highest queue number processed
func (k keys) lock() string   { return "q:{" + k.cid + "}:lock" }  // one worker per campaign

// Campaigns with seats per branch only.
func (k keys) branch() string     { return "q:{" + k.cid + "}:br" }     // userID -> branch chosen
func (k keys) branchFull() string { return "q:{" + k.cid + "}:brfull" } // branches with no seats left
func (k keys) branchSeq() string  { return "q:{" + k.cid + "}:brseq" }  // branch -> requests accepted

// Seats that came back because the coupon was not used in time (release.go).
// seq and brseq never go down: the seats taken are seq - back.
func (k keys) back() string       { return "q:{" + k.cid + "}:back" }
func (k keys) branchBack() string { return "q:{" + k.cid + "}:brback" } // branch -> seats

// all: what a finished campaign leaves behind.
func (k keys) all() []string {
	return []string{k.stream(), k.seq(), k.req(), k.status(), k.full(), k.done(), k.branch(), k.branchFull(), k.branchSeq(), k.back(), k.branchBack(), k.seats()}
}

const activeSet = "q:active" // campaigns that may have unprocessed requests

// UserClaimsKey caches the campaigns a person has won (Homepage "claimed"
// badges). The worker deletes it when the person wins; it also expires.
func UserClaimsKey(userID string) string { return "uc:" + userID }

var enqueueScript = redis.NewScript(`
local q = redis.call('HGET', KEYS[1], ARGV[1])
if q and redis.call('HGET', KEYS[4], ARGV[1]) ~= 'branch_full' then return {0, tonumber(q)} end
if redis.call('EXISTS', KEYS[5]) == 1 then return {-1, 0} end
if redis.call('EXISTS', KEYS[2]) == 0 then return {-3, 0} end
local b = ARGV[5]
if b ~= '' then
  if redis.call('SISMEMBER', KEYS[8], b) == 1 then return {-2, 0} end
  local taken = tonumber(redis.call('HGET', KEYS[9], b) or '0') - tonumber(redis.call('HGET', KEYS[11], b) or '0')
  if taken >= tonumber(ARGV[6]) then return {-2, 0} end
  redis.call('HINCRBY', KEYS[9], b, 1)
  redis.call('HSET', KEYS[7], ARGV[1], b)
end
if tonumber(ARGV[3]) > 0 and tonumber(redis.call('GET', KEYS[2])) - tonumber(redis.call('GET', KEYS[10]) or '0') >= tonumber(ARGV[3]) then
  return {-1, 0}
end
local n = redis.call('INCR', KEYS[2])
redis.call('HSET', KEYS[1], ARGV[1], n)
redis.call('HSET', KEYS[4], ARGV[1], 'queued')
redis.call('XADD', KEYS[3], '*', 'u', ARGV[1], 'q', n, 's', ARGV[4], 'b', b, 'r', ARGV[7])
redis.call('SADD', KEYS[6], ARGV[2])
return {1, n}
`)

type Queue struct{ R *redis.Client }

// Enqueue puts the user in line. queueLimit caps how many requests are
// accepted (0 = no cap); beyond it the answer is ErrFull straight away.
// The worker turns no one away while seats are left, so with queueLimit set
// to the seats, a queue number means a coupon. The counters start from the
// seats already given (seed), so a Redis reset cannot hand out a number that
// has no seat behind it.
// Pressing again returns the same queue number (fresh=false). source is where
// the person opened the campaign from, kept with the claim. branch: the one
// chosen when seats are per branch; then queueLimit is that branch's, so a
// rush on one branch does not close the others, and the answer ErrBranchFull.
func (q *Queue) Enqueue(ctx context.Context, campaignID, userID, source, branch string, queueLimit int, seed func() (Seed, error)) (n int64, fresh bool, err error) {
	k := keys{campaignID}
	branchLimit := 0
	if branch != "" {
		queueLimit, branchLimit = 0, queueLimit
	}
	run := func() ([]int64, error) {
		return enqueueScript.Run(ctx, q.R,
			[]string{k.req(), k.seq(), k.stream(), k.status(), k.full(), activeSet,
				k.branch(), k.branchFull(), k.branchSeq(), k.back(), k.branchBack()},
			userID, campaignID, queueLimit, source, branch, branchLimit, reqid.From(ctx),
		).Int64Slice()
	}
	res, err := run()
	if err == nil && res[0] == -3 { // first request, or Redis lost the counters
		var sd Seed
		if sd, err = seed(); err != nil {
			return 0, false, err
		}
		args := []any{sd.Granted + sd.Released, sd.Released}
		for b, g := range sd.Branches {
			args = append(args, b, g+sd.BranchReleased[b], sd.BranchReleased[b])
		}
		if err = seedScript.Run(ctx, q.R, []string{k.seq(), k.back(), k.branchSeq(), k.branchBack()}, args...).Err(); err != nil {
			return 0, false, err
		}
		res, err = run()
	}
	if err != nil {
		return 0, false, err
	}
	switch res[0] {
	case -2:
		return 0, false, ErrBranchFull
	case -1:
		return 0, false, ErrFull
	case 0:
		return res[1], false, nil
	default:
		return res[1], true, nil
	}
}

// Seed: seats taken now, and given back before, overall and per branch.
type Seed struct {
	Granted, Released        int64
	Branches, BranchReleased map[string]int64
}

// All or nothing: the counts belong together.
var seedScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then return 0 end
redis.call('SET', KEYS[1], ARGV[1])
redis.call('SET', KEYS[2], ARGV[2])
redis.call('DEL', KEYS[3], KEYS[4])
for i = 3, #ARGV, 3 do
  redis.call('HSET', KEYS[3], ARGV[i], ARGV[i+1])
  redis.call('HSET', KEYS[4], ARGV[i], ARGV[i+2])
end
return 1`)

type State struct {
	QueueNo   int64  `json:"queueNo"`
	Status    string `json:"status"`    // "" when the user has not queued
	Processed int64  `json:"processed"` // queue numbers handled so far
	Full      bool   `json:"full"`
	Branch    string `json:"branch,omitempty"` // id of the branch chosen, when seats are per branch
}

func (q *Queue) State(ctx context.Context, campaignID, userID string) (State, error) {
	k := keys{campaignID}
	pipe := q.R.Pipeline()
	qn := pipe.HGet(ctx, k.req(), userID)
	st := pipe.HGet(ctx, k.status(), userID)
	br := pipe.HGet(ctx, k.branch(), userID)
	done := pipe.Get(ctx, k.done())
	full := pipe.Exists(ctx, k.full())
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return State{}, err
	}
	s := State{Status: st.Val(), Full: full.Val() == 1, Branch: br.Val()}
	s.QueueNo, _ = strconv.ParseInt(qn.Val(), 10, 64)
	s.Processed, _ = strconv.ParseInt(done.Val(), 10, 64)
	return s, nil
}

func (q *Queue) IsFull(ctx context.Context, campaignID string) (bool, error) {
	n, err := q.R.Exists(ctx, keys{campaignID}.full()).Result()
	return n == 1, err
}

// markFull closes the door, unless seats were added since this result was
// worked out: whoever counted against fewer seats than Reopen says must not
// close it again.
// KEYS: full, seats. ARGV: the seats counted against.
const markFull = `
if tonumber(ARGV[1]) >= tonumber(redis.call('GET', KEYS[2]) or '0') then redis.call('SET', KEYS[1], '1') end
return 1`

// MarkFull: every one of these seats is taken.
func (q *Queue) MarkFull(ctx context.Context, campaignID string, seats int) error {
	k := keys{campaignID}
	return q.R.Eval(ctx, markFull, []string{k.full(), k.seats()}, seats).Err()
}

// Reopen: seats were added to a campaign, or it closes later. Call it once
// Postgres has them. Its queue is kept until keepAfterClose after the new end.
func (q *Queue) Reopen(ctx context.Context, campaignID string, seats int, closes time.Time) error {
	k := keys{campaignID}
	pipe := q.R.TxPipeline()
	pipe.Eval(ctx, `
if redis.call('EXISTS', KEYS[1]) == 1 then redis.call('SET', KEYS[2], ARGV[1]) end
return 1`, []string{k.seq(), k.seats()}, seats)
	pipe.Del(ctx, k.full())
	for _, key := range k.all() {
		pipe.ExpireAt(ctx, key, closes.Add(keepAfterClose))
	}
	_, err := pipe.Exec(ctx)
	return err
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
