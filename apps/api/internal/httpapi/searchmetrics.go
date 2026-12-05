package httpapi

import (
	"context"
	"slices"
	"strconv"
	"time"
)

// Search health for the admin console, kept in Redis for a week: counters
// per day (searches, language-model calls, failures, tokens) and the last
// 2,000 timings per day for p50 / p95. No search texts, no people.

const metricDays = 8

func metricDay(t time.Time) string { return t.In(thaiTime).Format("2006-01-02") }

func (s *Server) metric(ctx context.Context, field string, n int64) {
	if n == 0 {
		return
	}
	key := "sm:" + metricDay(time.Now())
	pipe := s.Redis.Pipeline()
	pipe.HIncrBy(ctx, key, field, n)
	pipe.Expire(ctx, key, metricDays*24*time.Hour)
	pipe.Exec(ctx) //nolint:errcheck // statistics only
}

func (s *Server) sample(ctx context.Context, kind string, d time.Duration) {
	key := "sm:t:" + kind + ":" + metricDay(time.Now())
	pipe := s.Redis.Pipeline()
	pipe.LPush(ctx, key, d.Milliseconds())
	pipe.LTrim(ctx, key, 0, 1999)
	pipe.Expire(ctx, key, metricDays*24*time.Hour)
	pipe.Exec(ctx) //nolint:errcheck
}

type searchHealth struct {
	Day        string `json:"day"`
	Searches   int64  `json:"searches"`
	LLMCalls   int64  `json:"llmCalls"`
	LLMCached  int64  `json:"llmCached"`
	LLMFailed  int64  `json:"llmFailed"`
	LLMLimited int64  `json:"llmLimited"`
	LLMBackup  int64  `json:"llmBackup"` // answered by a model behind the first
	LLMTokens  int64  `json:"llmTokens"`
	SearchP50  int64  `json:"searchP50"` // milliseconds
	SearchP95  int64  `json:"searchP95"`
	LLMP50     int64  `json:"llmP50"`
	LLMP95     int64  `json:"llmP95"`
}

// health: today's and yesterday's numbers, newest first.
func (s *Server) searchHealth(ctx context.Context) []searchHealth {
	var out []searchHealth
	for i := range 2 {
		day := metricDay(time.Now().AddDate(0, 0, -i))
		h := searchHealth{Day: day}
		m, _ := s.Redis.HGetAll(ctx, "sm:"+day).Result()
		get := func(f string) int64 { n, _ := strconv.ParseInt(m[f], 10, 64); return n }
		h.Searches, h.LLMCalls, h.LLMCached = get("searches"), get("llm_calls"), get("llm_cached")
		h.LLMFailed, h.LLMLimited, h.LLMTokens = get("llm_failed"), get("llm_limited"), get("llm_tokens")
		h.LLMBackup = get("llm_fallback")
		h.SearchP50, h.SearchP95 = s.percentiles(ctx, "sm:t:search:"+day)
		h.LLMP50, h.LLMP95 = s.percentiles(ctx, "sm:t:llm:"+day)
		out = append(out, h)
	}
	return out
}

func (s *Server) percentiles(ctx context.Context, key string) (p50, p95 int64) {
	raw, err := s.Redis.LRange(ctx, key, 0, -1).Result()
	if err != nil || len(raw) == 0 {
		return 0, 0
	}
	v := make([]int64, 0, len(raw))
	for _, r := range raw {
		if n, err := strconv.ParseInt(r, 10, 64); err == nil {
			v = append(v, n)
		}
	}
	if len(v) == 0 {
		return 0, 0
	}
	slices.Sort(v)
	at := func(p float64) int64 { return v[min(len(v)-1, int(p*float64(len(v))))] }
	return at(0.50), at(0.95)
}
