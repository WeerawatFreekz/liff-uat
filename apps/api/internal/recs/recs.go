// Package recs feeds the Homepage's "Most popular" and "For you" shelves.
//
// Everything lives in Redis, so neither shelf costs a Postgres query:
//
//   - uv:{user}   list of the campaigns a person opened, newest first (30, 90 days)
//   - rv:stream   "first time this person opened this campaign" events
//   - co:{c}      campaigns opened by the same people as c, scored by how many
//     ("people who looked at this also looked at"); built by the worker
//     from rv:stream (Covisit), top 200 kept, 90 days
//   - pop:{day}   people who pressed "รับสิทธิ์" per campaign that day (Thai
//     time), counted by the worker per batch (CountClaims), 8 days
//   - popv:{day}  people who opened the campaign page that day, each once
//     (vd:{day}:{user} remembers whom), 8 days
//
// Only internal user ids are stored; nothing here leaves the platform.
package recs

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	keepViews  = 30
	keepFor    = 90 * 24 * time.Hour
	viewStream = "rv:stream"
	streamCap  = 100_000
	keepCo     = 200
	popDays    = 3
	keepDays   = 8 // pop: and popv: days kept, for Viewers and the 7 days of "Most popular"
)

// Thailand has no daylight saving.
var thaiTime = time.FixedZone("ICT", 7*3600)

func viewsKey(userID string) string  { return "uv:" + userID }
func coKey(campaignID string) string { return "co:" + campaignID }
func popKey(t time.Time) string      { return "pop:" + t.In(thaiTime).Format("2006-01-02") }
func dayOf(t time.Time) string       { return t.In(thaiTime).Format("2006-01-02") }

// A person's first look at a campaign today adds one to its viewers.
var viewDayScript = redis.NewScript(`
if redis.call('SADD', KEYS[1], ARGV[1]) == 1 then
  redis.call('EXPIRE', KEYS[1], 90000)
  redis.call('ZINCRBY', KEYS[2], 1, ARGV[1])
  redis.call('EXPIRE', KEYS[2], tonumber(ARGV[2]))
end
return 0
`)

// Moves the campaign to the front of the person's list. Returns 1 when it
// was not in the list before (a new view worth counting), 0 otherwise.
var recordScript = redis.NewScript(`
if redis.call('LINDEX', KEYS[1], 0) == ARGV[1] then return 0 end
local removed = redis.call('LREM', KEYS[1], 0, ARGV[1])
redis.call('LPUSH', KEYS[1], ARGV[1])
redis.call('LTRIM', KEYS[1], 0, tonumber(ARGV[2]) - 1)
redis.call('EXPIRE', KEYS[1], tonumber(ARGV[3]))
if removed == 0 then return 1 end
return 0
`)

// RecordView notes that the person opened the campaign page.
func RecordView(ctx context.Context, r *redis.Client, userID, campaignID string) error {
	day := dayOf(time.Now())
	if err := viewDayScript.Run(ctx, r, []string{"vd:" + day + ":" + userID, "popv:" + day},
		campaignID, keepDays*24*3600).Err(); err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	fresh, err := recordScript.Run(ctx, r, []string{viewsKey(userID)},
		campaignID, keepViews, int(keepFor.Seconds())).Int()
	if err != nil || fresh == 0 {
		return err
	}
	return r.XAdd(ctx, &redis.XAddArgs{
		Stream: viewStream, MaxLen: streamCap, Approx: true,
		Values: map[string]any{"u": userID, "c": campaignID},
	}).Err()
}

// RecentViews: the campaigns the person opened, newest first (at most n).
func RecentViews(ctx context.Context, r *redis.Client, userID string, n int) ([]string, error) {
	return r.LRange(ctx, viewsKey(userID), 0, int64(n-1)).Result()
}

// CountClaims adds n people who pressed "รับสิทธิ์" today (worker, per batch).
func CountClaims(ctx context.Context, r *redis.Client, campaignID string, n int, now time.Time) error {
	key := popKey(now)
	pipe := r.Pipeline()
	pipe.ZIncrBy(ctx, key, float64(n), campaignID)
	pipe.Expire(ctx, key, keepDays*24*time.Hour)
	_, err := pipe.Exec(ctx)
	return err
}

// Popularity: claims of the last 3 days, today counting most.
func Popularity(ctx context.Context, r *redis.Client, now time.Time) (map[string]float64, error) {
	weights := []float64{1, 0.6, 0.3}
	pipe := r.Pipeline()
	cmds := make([]*redis.ZSliceCmd, popDays)
	for d := range popDays {
		cmds[d] = pipe.ZRangeWithScores(ctx, popKey(now.AddDate(0, 0, -d)), 0, -1)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	out := map[string]float64{}
	for d, c := range cmds {
		for _, z := range c.Val() {
			out[z.Member.(string)] += z.Score * weights[d]
		}
	}
	return out, nil
}

// Viewers: people who opened each campaign page, per day: [0] today, [1]
// yesterday and so on, days in all.
func Viewers(ctx context.Context, r *redis.Client, now time.Time, days int) ([]map[string]float64, error) {
	pipe := r.Pipeline()
	cmds := make([]*redis.ZSliceCmd, days)
	for d := range days {
		cmds[d] = pipe.ZRangeWithScores(ctx, "popv:"+dayOf(now.AddDate(0, 0, -d)), 0, -1)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	out := make([]map[string]float64, days)
	for d, c := range cmds {
		out[d] = map[string]float64{}
		for _, z := range c.Val() {
			out[d][z.Member.(string)] = z.Score
		}
	}
	return out, nil
}

// Candidate is a campaign that may be recommended (open, on the Homepage).
type Candidate struct {
	ID       string
	Category string
	ShopID   string
	Pop      float64 // from Popularity
}

// ForYou picks up to limit campaigns for this person, best first. Empty
// when they have opened nothing yet (the shelf is then hidden).
func ForYou(ctx context.Context, r *redis.Client, userID string, cands []Candidate, claimed map[string]bool, limit int) ([]string, error) {
	recent, err := r.LRange(ctx, viewsKey(userID), 0, 19).Result()
	if err != nil || len(recent) == 0 {
		return nil, err
	}
	src := recent[:min(len(recent), 5)] // related to the last few opened
	pipe := r.Pipeline()
	cmds := make([]*redis.ZSliceCmd, len(src))
	for i, c := range src {
		cmds[i] = pipe.ZRevRangeWithScores(ctx, coKey(c), 0, 49)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	co := make([][]redis.Z, len(src))
	for i, c := range cmds {
		co[i] = c.Val()
	}
	return rank(recent, co, cands, claimed, limit), nil
}

// rank scores the candidates (pure, for tests):
//
//	related   Σ over the last opened campaigns (newer weigh more) of how
//	          strongly each candidate was opened together with it
//	category  share of the person's recent views in the candidate's category
//	shop      a shop they looked at before
//	popular   small tie-breaker
//
// A candidate needs some personal signal (related, category or shop).
// Campaigns they already claimed or opened are left out: the shelf is for
// finding new ones.
func rank(recent []string, co [][]redis.Z, cands []Candidate, claimed map[string]bool, limit int) []string {
	byID := make(map[string]Candidate, len(cands))
	maxPop := 0.0
	for _, c := range cands {
		byID[c.ID] = c
		maxPop = max(maxPop, c.Pop)
	}

	related := map[string]float64{}
	for i, zs := range co {
		if len(zs) == 0 {
			continue
		}
		top := zs[0].Score
		w := 1 / float64(i+1)
		for _, z := range zs {
			related[z.Member.(string)] += w * z.Score / top
		}
	}

	seen := map[string]bool{}
	cats := map[string]float64{}
	shops := map[string]bool{}
	known := 0.0
	for _, id := range recent {
		seen[id] = true
		if c, ok := byID[id]; ok {
			known++
			if c.Category != "" {
				cats[c.Category]++
			}
			shops[c.ShopID] = true
		}
	}

	type scored struct {
		id    string
		score float64
	}
	var out []scored
	for _, c := range cands {
		if claimed[c.ID] || seen[c.ID] {
			continue
		}
		personal := related[c.ID]
		if c.Category != "" && known > 0 {
			personal += 0.6 * cats[c.Category] / known
		}
		if shops[c.ShopID] {
			personal += 0.3
		}
		if personal == 0 {
			continue
		}
		s := personal
		if maxPop > 0 {
			s += 0.2 * c.Pop / maxPop
		}
		out = append(out, scored{c.ID, s})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	ids := make([]string, 0, min(len(out), limit))
	for _, s := range out[:min(len(out), limit)] {
		ids = append(ids, s.id)
	}
	return ids
}

// Covisit (worker) turns new views into co:{c} scores: each new view of c
// pairs it with the other campaigns in that person's recent list. Batches
// are added up first, so a crowd opening the same campaign costs one
// ZINCRBY per distinct pair, not per person.
type Covisit struct {
	R        *redis.Client
	Consumer string // unique per worker process
	OnError  func(error)
}

const covisitGroup = "co"

func (c *Covisit) Run(ctx context.Context) {
	err := c.R.XGroupCreateMkStream(ctx, viewStream, covisitGroup, "$").Err()
	if err != nil && !strings.HasPrefix(err.Error(), "BUSYGROUP") {
		c.fail(err)
	}
	for ctx.Err() == nil {
		// Re-read anything this consumer left unacked, then new events.
		msgs, err := c.read(ctx, "0", -1)
		if err == nil && len(msgs) == 0 {
			msgs, err = c.read(ctx, ">", 2*time.Second)
		}
		if err != nil {
			c.fail(err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
			continue
		}
		if len(msgs) == 0 {
			continue
		}
		if err := c.apply(ctx, msgs); err != nil {
			c.fail(err)
			continue
		}
		ids := make([]string, len(msgs))
		for i, m := range msgs {
			ids[i] = m.ID
		}
		c.R.XAck(ctx, viewStream, covisitGroup, ids...)
	}
}

func (c *Covisit) fail(err error) {
	if c.OnError != nil && !errors.Is(err, context.Canceled) {
		c.OnError(err)
	}
}

func (c *Covisit) read(ctx context.Context, from string, block time.Duration) ([]redis.XMessage, error) {
	res, err := c.R.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: covisitGroup, Consumer: c.Consumer,
		Streams: []string{viewStream, from}, Count: 500, Block: block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil || len(res) == 0 {
		return nil, err
	}
	return res[0].Messages, nil
}

func (c *Covisit) apply(ctx context.Context, msgs []redis.XMessage) error {
	type view struct{ user, campaign string }
	views := make([]view, 0, len(msgs))
	pipe := c.R.Pipeline()
	lists := make([]*redis.StringSliceCmd, 0, len(msgs))
	for _, m := range msgs {
		u, _ := m.Values["u"].(string)
		cid, _ := m.Values["c"].(string)
		if u == "" || cid == "" {
			continue
		}
		views = append(views, view{u, cid})
		lists = append(lists, pipe.LRange(ctx, viewsKey(u), 0, 10))
	}
	if len(views) == 0 {
		return nil
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	pairs := Pairs(func(yield func(string, []string)) {
		for i, v := range views {
			yield(v.campaign, lists[i].Val())
		}
	})
	if len(pairs) == 0 {
		return nil
	}
	pipe = c.R.Pipeline()
	touched := map[string]bool{}
	for p, n := range pairs {
		pipe.ZIncrBy(ctx, coKey(p[0]), float64(n), p[1])
		touched[p[0]] = true
	}
	for k := range touched {
		pipe.ZRemRangeByRank(ctx, coKey(k), 0, -keepCo-1)
		pipe.Expire(ctx, coKey(k), keepFor)
	}
	_, err := pipe.Exec(ctx)
	return err
}

// Pairs counts (a, b) both ways for each new view of a against the other
// campaigns in the person's recent list (pure, for tests).
func Pairs(each func(yield func(campaign string, recent []string))) map[[2]string]int {
	out := map[[2]string]int{}
	each(func(c string, recent []string) {
		for _, o := range recent {
			if o != c {
				out[[2]string{c, o}]++
				out[[2]string{o, c}]++
			}
		}
	})
	return out
}
