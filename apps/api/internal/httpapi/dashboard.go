package httpapi

// Executive dashboard: what is happening now, which coupons are used most in
// a period, and the app as a whole. Counts only: no names, phone numbers or
// coupon codes leave these endpoints, because a TV on a wall shows them.
//
// Every answer is cached for a few seconds and shared, so ten screens cost
// the database as much as one.

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	dashLiveTTL   = 3 * time.Second
	dashPeriodTTL = 20 * time.Second
	dashMaxDays   = 400
)

// A search text is shown on the screen only once it was searched this many
// times in two weeks: a one-off text could be about one person.
const dashKnownWords = `known AS (
	SELECT query FROM search_stats WHERE day > current_date - 14 GROUP BY query HAVING sum(searches) >= 3)`

type dashCache struct {
	mu     sync.Mutex
	m      map[string]dashEntry
	flight flight
}

type dashEntry struct {
	at  time.Time
	val any
}

type dashResult struct {
	val any
	err error
}

func (c *dashCache) get(key string, ttl time.Duration, load func(context.Context) (any, error)) (any, error) {
	c.mu.Lock()
	e, ok := c.m[key]
	c.mu.Unlock()
	if ok && time.Since(e.at) < ttl {
		return e.val, nil
	}
	r, _ := c.flight.do(key, func() any {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		v, err := load(ctx)
		if err == nil {
			c.mu.Lock()
			if c.m == nil || len(c.m) > 200 {
				c.m = map[string]dashEntry{}
			}
			c.m[key] = dashEntry{time.Now(), v}
			c.mu.Unlock()
		}
		return dashResult{v, err}
	}).(dashResult)
	if r.val == nil && r.err == nil {
		r.err = errors.New("dashboard: the shared load did not finish")
	}
	return r.val, r.err
}

func (c *dashCache) forget(key string) {
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

func (s *Server) serveDash(w http.ResponseWriter, key string, ttl time.Duration, load func(context.Context) (any, error)) {
	v, err := s.dash.get(key, ttl, load)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบข้อมูลนี้")
		return
	}
	if err != nil {
		s.internal(w, "dashboard "+key, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, v)
}

func thaiDay(t time.Time) time.Time {
	y, m, d := t.In(thaiTime).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, thaiTime)
}

type claimBucket struct {
	campaign, source string
	at               time.Time
	granted, used    int
}

func (s *Server) claimBuckets(ctx context.Context, from, to time.Time, unit string) ([]claimBucket, error) {
	rows, err := s.DB.Query(ctx, `SELECT campaign_id::text, source, bucket, granted, used FROM dash_claims($1, $2, $3)`, from, to, unit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (claimBucket, error) {
		var b claimBucket
		return b, r.Scan(&b.campaign, &b.source, &b.at, &b.granted, &b.used)
	})
}

// ---------------------------------------------------------------------------
// now

type dashCoupon struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Shop     string         `json:"shop"`
	ImageURL string         `json:"imageUrl"`
	Claims   int            `json:"claims"`   // taken today
	Used     int            `json:"used"`     // used today
	Views    int            `json:"views"`    // page opened today
	Left     int            `json:"left"`     // coupons not taken yet
	Capacity int            `json:"capacity"` // all coupons of the campaign
	Hour     int            `json:"hour"`     // taken in the last 60 minutes
	AllUsed  int            `json:"allUsed"`  // used since the campaign began
	By       map[string]int `json:"by"`       // taken today per source
	ClosesAt time.Time      `json:"closesAt"`
	State    string         `json:"state"` // ending | full | few_claims | few_used | ok

	opensAt time.Time
}

// couponNeeds says what a running campaign needs. "ending" is the one to act
// on now: at the pace of the last hour the coupons run out within two hours,
// and before the campaign closes. The others are worth a look. Small numbers
// prove nothing, so each has a floor.
func couponNeeds(c dashCoupon, now time.Time) string {
	if c.Left == 0 {
		return "full"
	}
	if c.Hour > 0 && c.Left < c.Hour*2 {
		out := time.Duration(float64(c.Left) / float64(c.Hour) * float64(time.Hour))
		if now.Add(out).Before(c.ClosesAt) {
			return "ending"
		}
	}
	if c.Views >= 50 && c.Claims*10 < c.Views {
		return "few_claims"
	}
	// People need time to come to the shop.
	if taken := c.Capacity - c.Left; taken >= 20 && c.AllUsed*4 < taken && now.Sub(c.opensAt) > 48*time.Hour {
		return "few_used"
	}
	return "ok"
}

type dashWordRow struct {
	Word string `json:"word"`
	N    int    `json:"n"`
	Was  int    `json:"was"` // the hour before; only for span "hour"
}

type dashEvent struct {
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"` // claim | used | search | miss
	Title string    `json:"title,omitempty"`
	Shop  string    `json:"shop,omitempty"`
	Word  string    `json:"word,omitempty"`
}

type dashNowOut struct {
	Now     time.Time     `json:"now"`
	Coupons []dashCoupon  `json:"coupons"` // running campaigns, most taken today first
	Span    string        `json:"span"`    // of the words: hour, or day when the last hour was quiet
	Words   []dashWordRow `json:"words"`
	Missing []dashWordRow `json:"missing"` // searched, nothing found
	Feed    []dashEvent   `json:"feed"`
}

// GET /v1/admin/dashboard/now
func (s *Server) dashNow(w http.ResponseWriter, _ *http.Request) {
	s.serveDash(w, "now", dashLiveTTL, func(ctx context.Context) (any, error) { return s.loadDashNow(ctx, time.Now()) })
}

func (s *Server) loadDashNow(ctx context.Context, now time.Time) (*dashNowOut, error) {
	out := &dashNowOut{Now: now, Coupons: []dashCoupon{}, Feed: []dashEvent{}}
	today := thaiDay(now)

	rows, err := s.DB.Query(ctx, `
		SELECT c.id::text, c.title, w.name, c.image_url, c.capacity, GREATEST(c.capacity - c.granted_count, 0), c.opens_at, c.closes_at
		FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id
		WHERE c.status = 'open' AND c.opens_at <= $1 AND c.closes_at > $1`, now)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dashCoupon, error) {
		c := dashCoupon{By: map[string]int{}}
		return c, r.Scan(&c.ID, &c.Title, &c.Shop, &c.ImageURL, &c.Capacity, &c.Left, &c.opensAt, &c.ClosesAt)
	})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*dashCoupon, len(list))
	ids := make([]string, 0, len(list))
	for i := range list {
		byID[list[i].ID] = &list[i]
		ids = append(ids, list[i].ID)
	}

	day, err := s.claimBuckets(ctx, today, now, "day")
	if err != nil {
		return nil, err
	}
	for _, b := range day {
		if c := byID[b.campaign]; c != nil {
			c.Claims += b.granted
			c.Used += b.used
			if b.granted > 0 {
				c.By[b.source] += b.granted
			}
		}
	}
	hour, err := s.claimBuckets(ctx, now.Add(-time.Hour), now, "day")
	if err != nil {
		return nil, err
	}
	for _, b := range hour {
		if c := byID[b.campaign]; c != nil {
			c.Hour += b.granted
		}
	}
	counts := func(sql string, set func(*dashCoupon, int), args ...any) error {
		rows, err := s.DB.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		var id string
		var n int
		_, err = pgx.ForEachRow(rows, []any{&id, &n}, func() error {
			if c := byID[id]; c != nil {
				set(c, n)
			}
			return nil
		})
		return err
	}
	if err := counts(`SELECT campaign_id::text, sum(n)::int FROM app_stats WHERE kind = 'view' AND hour >= $1 GROUP BY 1`,
		func(c *dashCoupon, n int) { c.Views = n }, today); err != nil {
		return nil, err
	}
	if err := counts(`SELECT campaign_id::text, used FROM dash_used($1::uuid[])`,
		func(c *dashCoupon, n int) { c.AllUsed = n }, ids); err != nil {
		return nil, err
	}
	for _, c := range list {
		c.State = couponNeeds(c, now)
		if c.State == "full" && c.Claims == 0 && c.Used == 0 {
			continue // ran out on an earlier day: nothing to see today
		}
		out.Coupons = append(out.Coupons, c)
	}
	sort.SliceStable(out.Coupons, func(i, j int) bool {
		a, b := out.Coupons[i], out.Coupons[j]
		if a.Claims != b.Claims {
			return a.Claims > b.Claims
		}
		if a.Views != b.Views {
			return a.Views > b.Views
		}
		return a.Title < b.Title
	})

	out.Span = "hour"
	if err := s.dashWords(ctx, out, now.Add(-time.Hour), now.Add(-2*time.Hour)); err != nil {
		return nil, err
	}
	if len(out.Words)+len(out.Missing) == 0 {
		out.Span = "day"
		if err := s.dashWords(ctx, out, today, today); err != nil {
			return nil, err
		}
	}
	return out, s.dashFeed(ctx, out, now)
}

// dashWords: searches since t0, and how many of the same in [before, t0).
func (s *Server) dashWords(ctx context.Context, out *dashNowOut, t0, before time.Time) error {
	for _, l := range []struct {
		into *[]dashWordRow
		cond string
	}{{&out.Words, "found > 0"}, {&out.Missing, "found = 0"}} {
		rows, err := s.DB.Query(ctx, `
			WITH `+dashKnownWords+`
			SELECT e.query, count(*) FILTER (WHERE e.at >= $1)::int AS n, count(*) FILTER (WHERE e.at < $1)::int
			FROM search_events e JOIN known k ON k.query = e.query
			WHERE e.kind = 'search' AND e.at >= $2 AND e.`+l.cond+`
			GROUP BY 1 HAVING count(*) FILTER (WHERE e.at >= $1) > 0 ORDER BY n DESC, 1 LIMIT 4`, t0, before)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dashWordRow, error) {
			var x dashWordRow
			return x, r.Scan(&x.Word, &x.N, &x.Was)
		})
		if err != nil {
			return err
		}
		*l.into = append([]dashWordRow{}, list...)
	}
	return nil
}

func (s *Server) dashFeed(ctx context.Context, out *dashNowOut, now time.Time) error {
	rows, err := s.DB.Query(ctx, `
		WITH `+dashKnownWords+`
		SELECT * FROM (
			SELECT f.at, f.kind, c.title, w.name, '' AS word
			FROM dash_feed($1, 8) f JOIN campaigns c ON c.id = f.campaign_id JOIN workspaces w ON w.id = c.workspace_id
			UNION ALL
			(SELECT e.at, CASE WHEN e.found > 0 THEN 'search' ELSE 'miss' END, '', '', e.query
			 FROM search_events e JOIN known k ON k.query = e.query
			 WHERE e.kind = 'search' AND e.at >= $1 ORDER BY e.at DESC LIMIT 8)
		) x ORDER BY at DESC LIMIT 8`, now.Add(-12*time.Hour))
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dashEvent, error) {
		var e dashEvent
		return e, r.Scan(&e.At, &e.Kind, &e.Title, &e.Shop, &e.Word)
	})
	out.Feed = append(out.Feed, list...)
	return err
}

// ---------------------------------------------------------------------------
// the app

type dashSeries struct {
	Today [24]int `json:"today"`
	Past  [24]int `json:"past"` // the same weekday last week
	// Past up to the same time of day as now. Exact for claim and used. open
	// and view are kept per hour, so the running hour counts in proportion.
	SoFar float64 `json:"soFar"`
	// "" when last week can be compared; else the first day it can be.
	From string `json:"from"`
}

// compareFrom: counting began at first, perhaps in the middle of a day. A day
// counted in part must not be compared with a whole one, so this gives the
// first day whose weekday last week was counted in full, or "" if past was.
func compareFrom(first, past time.Time) string {
	if !first.After(past) {
		return ""
	}
	day := thaiDay(first)
	if day.Before(first) {
		day = day.AddDate(0, 0, 1)
	}
	return day.AddDate(0, 0, 7).Format("2006-01-02")
}

type dashPlaceCoupon struct {
	Title string `json:"title"`
	N     int    `json:"n"`
}

type dashPlace struct {
	Source  string            `json:"source"` // banner | shelf | search | link | '' (not known)
	N       int               `json:"n"`
	Coupons []dashPlaceCoupon `json:"coupons"`
}

type dashAppOut struct {
	Now    time.Time             `json:"now"`
	Series map[string]dashSeries `json:"series"` // open | view | claim | used
	Places []dashPlace           `json:"places"` // where today's claims came from
}

// GET /v1/admin/dashboard/app
func (s *Server) dashApp(w http.ResponseWriter, _ *http.Request) {
	s.serveDash(w, "app", dashLiveTTL, func(ctx context.Context) (any, error) {
		now := time.Now()
		today := thaiDay(now)
		past := today.AddDate(0, 0, -7)
		out := &dashAppOut{Now: now, Places: []dashPlace{}}
		series := map[string]*dashSeries{"open": {}, "view": {}, "claim": {}, "used": {}}

		places := map[string]map[string]int{} // source -> campaign -> claims
		cut := past.Add(now.Sub(today))       // this time of day, last week
		for i, span := range [][2]time.Time{{today, today.AddDate(0, 0, 1)}, {past, cut}, {cut, past.AddDate(0, 0, 1)}} {
			list, err := s.claimBuckets(ctx, span[0], span[1], "hour")
			if err != nil {
				return nil, err
			}
			for _, b := range list {
				h := b.at.In(thaiTime).Hour()
				if i > 0 {
					series["claim"].Past[h] += b.granted
					series["used"].Past[h] += b.used
					if i == 1 {
						series["claim"].SoFar += float64(b.granted)
						series["used"].SoFar += float64(b.used)
					}
					continue
				}
				series["claim"].Today[h] += b.granted
				series["used"].Today[h] += b.used
				if b.granted > 0 {
					if places[b.source] == nil {
						places[b.source] = map[string]int{}
					}
					places[b.source][b.campaign] += b.granted
				}
			}
		}
		for _, from := range []time.Time{today, past} {
			rows, err := s.DB.Query(ctx, `SELECT hour, kind, sum(n)::int FROM app_stats WHERE hour >= $1 AND hour < $2 GROUP BY 1, 2`,
				from, from.AddDate(0, 0, 1))
			if err != nil {
				return nil, err
			}
			var at time.Time
			var kind string
			var n int
			if _, err := pgx.ForEachRow(rows, []any{&at, &kind, &n}, func() error {
				if sr := series[kind]; sr != nil {
					if h := at.In(thaiTime).Hour(); from.Equal(past) {
						sr.Past[h] += n
					} else {
						sr.Today[h] += n
					}
				}
				return nil
			}); err != nil {
				return nil, err
			}
		}
		first := now // nothing counted yet
		if err := s.DB.QueryRow(ctx, `SELECT coalesce(min(hour), $1) FROM app_stats`, now).Scan(&first); err != nil {
			return nil, err
		}
		hour := now.In(thaiTime).Hour()
		part := now.Sub(today.Add(time.Duration(hour) * time.Hour)).Hours()
		for _, k := range []string{"open", "view"} {
			sr := series[k]
			for _, n := range sr.Past[:hour] {
				sr.SoFar += float64(n)
			}
			sr.SoFar += float64(sr.Past[hour]) * part
			sr.From = compareFrom(first, past)
		}
		out.Series = make(map[string]dashSeries, len(series))
		for k, v := range series {
			out.Series[k] = *v
		}

		var ids []string
		for _, m := range places {
			for id := range m {
				ids = append(ids, id)
			}
		}
		names, err := s.dashNames(ctx, ids)
		if err != nil {
			return nil, err
		}
		for src, m := range places {
			p := dashPlace{Source: src, Coupons: []dashPlaceCoupon{}}
			for id, n := range m {
				p.N += n
				if c, ok := names[id]; ok {
					p.Coupons = append(p.Coupons, dashPlaceCoupon{c.Title, n})
				}
			}
			sort.Slice(p.Coupons, func(i, j int) bool {
				a, b := p.Coupons[i], p.Coupons[j]
				return a.N > b.N || a.N == b.N && a.Title < b.Title
			})
			p.Coupons = p.Coupons[:min(len(p.Coupons), 10)]
			out.Places = append(out.Places, p)
		}
		sort.Slice(out.Places, func(i, j int) bool {
			a, b := out.Places[i], out.Places[j]
			return a.N > b.N || a.N == b.N && a.Source < b.Source
		})
		return out, nil
	})
}

type dashName struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Shop     string    `json:"shop"`
	ImageURL string    `json:"imageUrl"`
	Category string    `json:"category"`
	ClosesAt time.Time `json:"closesAt"`
	Ended    bool      `json:"ended"`
}

func (s *Server) dashNames(ctx context.Context, ids []string) (map[string]dashName, error) {
	out := map[string]dashName{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(ctx, `
		SELECT c.id::text, c.title, w.name, c.image_url, c.category, c.closes_at, c.status = 'closed' OR c.closes_at <= now()
		FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id WHERE c.id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	var n dashName
	_, err = pgx.ForEachRow(rows, []any{&n.ID, &n.Title, &n.Shop, &n.ImageURL, &n.Category, &n.ClosesAt, &n.Ended}, func() error {
		out[n.ID] = n
		return nil
	})
	return out, err
}

// ---------------------------------------------------------------------------
// most redeemed

type dashRank struct {
	dashName
	Days map[string][2]int `json:"days"` // "2026-12-07": [taken, used]; days with nothing are left out
	Old  int               `json:"old"`  // used in the period compared with
}

type dashRedeemedOut struct {
	Now     time.Time   `json:"now"`
	Coupons []*dashRank `json:"coupons"`
}

// GET /v1/admin/dashboard/redeemed?from=&to=&pfrom=&pto= (dates, both ends
// included; pfrom–pto is the period compared with). When the period includes
// today, the last day compared with counts only up to the same time of day.
// Days go back at least a week before "to", for the chart of a single day.
func (s *Server) dashRedeemed(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var d [4]time.Time
	for i, k := range []string{"from", "to", "pfrom", "pto"} {
		t, err := time.ParseInLocation("2006-01-02", q.Get(k), thaiTime)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", "วันที่ไม่ถูกต้อง")
			return
		}
		d[i] = t
	}
	from, to, pfrom, pto := d[0], d[1], d[2], d[3]
	if to.Before(from) || pto.Before(pfrom) || to.Sub(from) > dashMaxDays*24*time.Hour || pto.Sub(pfrom) > dashMaxDays*24*time.Hour {
		writeErr(w, http.StatusBadRequest, "bad_request", "เลือกได้ไม่เกิน 400 วัน")
		return
	}
	key := "redeemed " + q.Get("from") + q.Get("to") + q.Get("pfrom") + q.Get("pto")
	s.serveDash(w, key, dashPeriodTTL, func(ctx context.Context) (any, error) {
		now := time.Now()
		start := from
		if week := to.AddDate(0, 0, -6); week.Before(start) {
			start = week
		}
		list, err := s.claimBuckets(ctx, start, to.AddDate(0, 0, 1), "day")
		if err != nil {
			return nil, err
		}
		pend := pto.AddDate(0, 0, 1)
		if today := thaiDay(now); !to.Before(today) {
			pend = pto.Add(now.Sub(today))
		}
		old, err := s.claimBuckets(ctx, pfrom, pend, "day")
		if err != nil {
			return nil, err
		}
		m := map[string]*dashRank{}
		at := func(id string) *dashRank {
			if m[id] == nil {
				m[id] = &dashRank{Days: map[string][2]int{}}
			}
			return m[id]
		}
		for _, b := range list {
			c, day := at(b.campaign), b.at.In(thaiTime).Format("2006-01-02")
			v := c.Days[day]
			c.Days[day] = [2]int{v[0] + b.granted, v[1] + b.used}
		}
		for _, b := range old {
			at(b.campaign).Old += b.used
		}
		ids := make([]string, 0, len(m))
		for id := range m {
			ids = append(ids, id)
		}
		names, err := s.dashNames(ctx, ids)
		if err != nil {
			return nil, err
		}
		out := &dashRedeemedOut{Now: now, Coupons: []*dashRank{}}
		for id, c := range m {
			if n, ok := names[id]; ok {
				c.dashName = n
				out.Coupons = append(out.Coupons, c)
			}
		}
		sort.Slice(out.Coupons, func(i, j int) bool { return out.Coupons[i].ID < out.Coupons[j].ID })
		return out, nil
	})
}

// ---------------------------------------------------------------------------
// details

type dashCampaignOut struct {
	Now   time.Time         `json:"now"`
	Days  map[string][2]int `json:"days"`  // last 14 days: [taken, used]
	Words []dashWordRow     `json:"words"` // searches it was opened from, 30 days
}

// GET /v1/admin/dashboard/campaigns/{id}
func (s *Server) dashCampaign(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidRe.MatchString(id) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแคมเปญนี้")
		return
	}
	s.serveDash(w, "campaign "+id, dashPeriodTTL, func(ctx context.Context) (any, error) {
		now := time.Now()
		out := &dashCampaignOut{Now: now, Days: map[string][2]int{}, Words: []dashWordRow{}}
		// Every campaign's two weeks, shared: opening coupon after coupon reads them once.
		v, err := s.dash.get("two weeks", dashPeriodTTL, func(ctx context.Context) (any, error) {
			return s.claimBuckets(ctx, thaiDay(now).AddDate(0, 0, -13), now, "day")
		})
		if err != nil {
			return nil, err
		}
		for _, b := range v.([]claimBucket) {
			if b.campaign == id {
				day := b.at.In(thaiTime).Format("2006-01-02")
				x := out.Days[day]
				out.Days[day] = [2]int{x[0] + b.granted, x[1] + b.used}
			}
		}
		rows, err := s.DB.Query(ctx, `
			WITH `+dashKnownWords+`
			SELECT e.query, count(*)::int FROM search_events e JOIN known k ON k.query = e.query
			WHERE e.kind = 'click' AND e.campaign_id = $1 AND e.at > now() - interval '30 days'
			GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 5`, id)
		if err != nil {
			return nil, err
		}
		words, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dashWordRow, error) {
			var x dashWordRow
			return x, r.Scan(&x.Word, &x.N)
		})
		out.Words = append(out.Words, words...)
		return out, err
	})
}

type dashWordOut struct {
	Today   int               `json:"today"`   // searches today
	Opened  int               `json:"opened"`  // of those, how many opened a result
	Claimed int               `json:"claimed"` // and took a coupon
	Coupons []dashPlaceCoupon `json:"coupons"` // opened from this word today
	Next    []dashPlaceCoupon `json:"next"`    // found nothing, then searched (30 days)
}

// GET /v1/admin/dashboard/word?q=
func (s *Server) dashWord(w http.ResponseWriter, r *http.Request) {
	q := cleanQuery(r.URL.Query().Get("q"))
	if !storableQuery(q) {
		writeErr(w, http.StatusBadRequest, "bad_request", "คำค้นไม่ถูกต้อง")
		return
	}
	s.serveDash(w, "word "+q, dashPeriodTTL, func(ctx context.Context) (any, error) {
		out := &dashWordOut{Coupons: []dashPlaceCoupon{}, Next: []dashPlaceCoupon{}}
		today := thaiDay(time.Now())
		if err := s.DB.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE kind = 'search'), count(DISTINCT search_id) FILTER (WHERE kind = 'click'),
			       count(DISTINCT search_id) FILTER (WHERE kind = 'claim')
			FROM search_events WHERE at >= $1 AND query = $2`, today, q).Scan(&out.Today, &out.Opened, &out.Claimed); err != nil {
			return nil, err
		}
		for _, l := range []struct {
			into *[]dashPlaceCoupon
			sql  string
			args []any
		}{
			{&out.Coupons, `SELECT c.title, count(*)::int FROM search_events e JOIN campaigns c ON c.id = e.campaign_id
				WHERE e.kind = 'click' AND e.at >= $1 AND e.query = $2 GROUP BY c.id, c.title ORDER BY 2 DESC, 1 LIMIT 6`, []any{today, q}},
			{&out.Next, `WITH ` + dashKnownWords + ` SELECT r.next, r.times FROM search_refines r JOIN known k ON k.query = r.next
				WHERE r.prev = $1 AND r.last_at > now() - interval '30 days' ORDER BY 2 DESC, 1 LIMIT 4`, []any{q}},
		} {
			rows, err := s.DB.Query(ctx, l.sql, l.args...)
			if err != nil {
				return nil, err
			}
			list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dashPlaceCoupon, error) {
				var x dashPlaceCoupon
				return x, r.Scan(&x.Title, &x.N)
			})
			if err != nil {
				return nil, err
			}
			*l.into = append(*l.into, list...)
		}
		return out, nil
	})
}
