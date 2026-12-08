package queue

// What the console's status page needs to know about the queues.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	workersKey = "q:workers" // worker -> when its loop last went round
	beatEvery  = 5 * time.Second
)

// beat says that this worker's loop is running. Called from the loop itself,
// so a worker that hangs goes quiet.
func (p *Processor) beat(ctx context.Context) {
	now := time.Now()
	if now.Sub(p.beaten) < beatEvery {
		return
	}
	p.beaten = now
	pipe := p.Q.R.Pipeline()
	pipe.ZAdd(ctx, workersKey, redis.Z{Score: float64(now.Unix()), Member: p.Owner})
	pipe.ZRemRangeByScore(ctx, workersKey, "-inf", strconv.FormatInt(now.Add(-7*24*time.Hour).Unix(), 10))
	if _, err := pipe.Exec(ctx); err != nil && ctx.Err() == nil {
		p.Log.Warn("worker beat", "err", err)
	}
}

// Workers: how many were heard from since then, and the latest time any was
// (zero = none in a week).
func (q *Queue) Workers(ctx context.Context, since time.Time) (n int, last time.Time, err error) {
	zs, err := q.R.ZRevRangeWithScores(ctx, workersKey, 0, -1).Result()
	for _, z := range zs {
		at := time.Unix(int64(z.Score), 0)
		if at.After(last) {
			last = at
		}
		if at.After(since) {
			n++
		}
	}
	return n, last, err
}

// Waiting: requests not decided yet, over every coupon, and when the oldest
// of them was made (zero = none wait).
func (q *Queue) Waiting(ctx context.Context) (n int64, oldest time.Time, err error) {
	cids, err := q.R.SMembers(ctx, activeSet).Result()
	if err != nil {
		return 0, oldest, err
	}
	for _, cid := range cids {
		stream := keys{cid}.stream()
		groups, err := q.R.XInfoGroups(ctx, stream).Result()
		if err != nil && strings.Contains(err.Error(), "no such key") {
			continue
		}
		if err != nil {
			return 0, oldest, err
		}
		from := "-" // no worker has looked yet: all of it waits
		waiting, pending := int64(0), int64(0)
		for _, g := range groups {
			if g.Name == group {
				from, waiting, pending = "("+g.LastDeliveredID, g.Lag+g.Pending, g.Pending
			}
		}
		if from == "-" {
			if waiting, err = q.R.XLen(ctx, stream).Result(); err != nil {
				return 0, oldest, err
			}
		}
		if waiting <= 0 {
			continue
		}
		n += waiting
		first := ""
		if pending > 0 { // handed to a worker, not decided
			p, err := q.R.XPending(ctx, stream, group).Result()
			if err != nil && !errors.Is(err, redis.Nil) {
				return 0, oldest, err
			}
			if p != nil {
				first = p.Lower
			}
		}
		if first == "" {
			msgs, err := q.R.XRangeN(ctx, stream, from, "+", 1).Result()
			if err != nil {
				return 0, oldest, err
			}
			if len(msgs) > 0 {
				first = msgs[0].ID
			}
		}
		if at := idTime(first); !at.IsZero() && (oldest.IsZero() || at.Before(oldest)) {
			oldest = at
		}
	}
	return n, oldest, nil
}

// idTime: a stream entry's id starts with when it was added.
func idTime(id string) time.Time {
	ms, _, _ := strings.Cut(id, "-")
	n, err := strconv.ParseInt(ms, 10, 64)
	if err != nil || n == 0 {
		return time.Time{}
	}
	return time.UnixMilli(n)
}
