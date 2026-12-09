package httpapi

import (
	"context"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
	"github.com/jackc/pgx/v5"
)

// "Most popular" is counted, never set: over the last 7 days (Thai days),
// people who opened the coupon page (each once a day), pressed "รับสิทธิ์" and
// used it at the shop. A use says most, a look least; newer days weigh more.
const (
	trendView  = 1.0
	trendClaim = 3.0
	trendUsed  = 5.0
)

var trendDays = []float64{1, 0.85, 0.7, 0.55, 0.4, 0.3, 0.2}

// listMax: coupons behind a shelf's "ดูทั้งหมด".
const listMax = 50

// trendScore adds up the days (pure, for tests). Each list: [0] today.
func trendScore(views, claims, used []map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for d, w := range trendDays {
		for _, part := range []struct {
			days []map[string]float64
			by   float64
		}{{views, trendView}, {claims, trendClaim}, {used, trendUsed}} {
			if d < len(part.days) {
				for id, n := range part.days[d] {
					out[id] += n * part.by * w
				}
			}
		}
	}
	return out
}

// trending: the scores of "Most popular". Viewers come from Redis, coupons
// taken and used from Postgres (counts only, as on the dashboard). A part
// that fails is left out: the shelf still shows, ranked by the rest.
func (s *Server) trending(ctx context.Context, now time.Time) map[string]float64 {
	days := len(trendDays)
	views, err := recs.Viewers(ctx, s.Redis, now, days)
	if err != nil {
		s.Log.Warn("popular: viewers", "err", err)
	}
	claims, used := make([]map[string]float64, days), make([]map[string]float64, days)
	for d := range days {
		claims[d], used[d] = map[string]float64{}, map[string]float64{}
	}
	y, m, dd := now.In(thaiTime).Date()
	today := time.Date(y, m, dd, 0, 0, 0, 0, thaiTime)
	rows, err := s.DB.Query(ctx, `SELECT campaign_id::text, bucket, granted, used FROM dash_claims($1, $2, 'day')`,
		today.AddDate(0, 0, -(days-1)), now)
	if err == nil {
		var id string
		var bucket time.Time
		var g, u int
		_, err = pgx.ForEachRow(rows, []any{&id, &bucket, &g, &u}, func() error {
			if d := int(today.Sub(bucket).Hours()/24 + 0.5); d >= 0 && d < days {
				claims[d][id] += float64(g)
				used[d][id] += float64(u)
			}
			return nil
		})
	}
	if err != nil {
		s.Log.Warn("popular: claims", "err", err)
	}
	return trendScore(views, claims, used)
}
