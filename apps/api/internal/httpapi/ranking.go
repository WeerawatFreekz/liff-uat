package httpapi

import (
	"context"
	"sort"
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

// hotShown: fewer uses than this in a place are not told to customers.
const hotShown = 10

// placeUses: coupons used at the branches of one place, in the last 7 days.
type placeUses struct {
	people int
	score  float64 // newer days weigh more, as in trendDays
}

// hotFirst orders the coupons of a place for someone choosing where to go:
// those open now, the most used at that place first, then the most popular
// anywhere, then as they were (ending soonest). Cards are copied.
func hotFirst(cards []homeCard, uses map[string]placeUses, trend map[string]float64) []homeCard {
	out := append([]homeCard(nil), cards...)
	for i := range out {
		if n := uses[out[i].ID].people; n >= hotShown {
			out[i].UsedHere = n
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Phase == "open") != (b.Phase == "open") {
			return a.Phase == "open"
		}
		if x, y := uses[a.ID].score, uses[b.ID].score; x != y {
			return x > y
		}
		return trend[a.ID] > trend[b.ID]
	})
	return out
}

// rankPlaces fills the hot list of every place. Counted where the coupon was
// used, so a chain's coupon that is popular elsewhere does not lead here.
// Without the counts the list still shows, by popularity anywhere.
func (s *Server) rankPlaces(ctx context.Context, f *homeFeed, trend map[string]float64) {
	if len(f.places) == 0 {
		return
	}
	y, m, d := f.Now.In(thaiTime).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, thaiTime)
	uses := map[string]map[string]placeUses{}
	rows, err := s.DB.Query(ctx, `
		SELECT b.place_id::text, r.campaign_id::text, $3::date - r.day, sum(r.used)::int
		FROM report_claims($1, $2) r JOIN branches b ON b.id = r.branch_id
		WHERE b.place_id IS NOT NULL AND r.used > 0 GROUP BY 1, 2, 3`,
		today.AddDate(0, 0, -(len(trendDays)-1)), f.Now, today.Format(time.DateOnly))
	if err == nil {
		var place, id string
		var ago, n int
		_, err = pgx.ForEachRow(rows, []any{&place, &id, &ago, &n}, func() error {
			if ago < 0 || ago >= len(trendDays) {
				return nil
			}
			if uses[place] == nil {
				uses[place] = map[string]placeUses{}
			}
			u := uses[place][id]
			uses[place][id] = placeUses{u.people + n, u.score + float64(n)*trendDays[ago]}
			return nil
		})
	}
	if err != nil {
		s.Log.Warn("places: uses", "err", err)
	}
	for i, p := range f.places {
		f.places[i].hot = hotFirst(p.cards, uses[p.ID], trend)
	}
}
