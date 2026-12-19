package httpapi

// A new shop's free time: how long and how many claims it gets when approved,
// how far it is, and which package fits what it used.

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// The opening offer: shops that apply before freeMonthUntil get a month.
// After it the usual trial. The website says the same (apps/site/src/plans.ts).
var freeMonthUntil = time.Date(2027, 2, 1, 0, 0, 0, 0, shopClock)

type trialGrant struct {
	Days int `json:"days"`
	Cap  int `json:"cap"` // claims in all
}

func trialFor(applied time.Time) trialGrant {
	if applied.Before(freeMonthUntil) {
		return trialGrant{30, 300}
	}
	return trialGrant{14, 100}
}

// trialEnd: midnight after the last day. The day it starts is extra.
func trialEnd(start time.Time, days int) time.Time {
	y, m, d := start.In(shopClock).Date()
	return time.Date(y, m, d+days+1, 0, 0, 0, 0, shopClock)
}

// appliedSQL: when the shop of application a first asked: the website's form, else the full one.
const appliedSQL = `SELECT LEAST(a.created_at, (SELECT min(sa.created_at) FROM site_applications sa WHERE sa.shop_application_id = a.id))
	FROM shop_applications a WHERE a.id = $1`

func trialOf(ctx context.Context, db querier, application string) (trialGrant, error) {
	rows, err := db.Query(ctx, appliedSQL, application)
	if err != nil {
		return trialGrant{}, err
	}
	at, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[time.Time])
	return trialFor(at), err
}

// shopFullSQL: shop w takes no new claims: its free time or its claims are used up.
const shopFullSQL = `(COALESCE(w.claims_taken >= w.claim_cap, false) OR COALESCE(w.trial_ends_at <= now(), false))`

const (
	trialWarnDays = 7  // the package is suggested from here
	trialWarnPct  = 80 // or once this much of the claims is used
)

// shopTrial: a shop that has a cap or an end of its free time.
type shopTrial struct {
	StartedAt *time.Time `json:"startedAt"`
	LastDay   *string    `json:"lastDay"`  // 2027-02-04; null = no time limit
	DaysLeft  *int       `json:"daysLeft"` // after today; 0 = today is the last, -1 = over
	Cap       *int       `json:"cap"`      // null = no cap
	Taken     int        `json:"taken"`
	State     string     `json:"state"` // running | soon (say which package fits) | ended
	OfferedAt *time.Time `json:"offeredAt"`
	// What the use so far says. Days 0: no claims yet, so nothing to say.
	Days    int        `json:"days"` // days with the shop's coupons out that this rests on
	Claimed int        `json:"claimed"`
	Used    int        `json:"used"`
	Monthly int        `json:"monthly"` // claims a month at this pace
	Plan    *planOffer `json:"plan"`    // the cheapest that fits; null = nothing to say, or bigger than any
}

// trialSQL: $1 = one shop's id, or NULL for all of them.
const trialSQL = `
	SELECT w.id::text, w.name, w.trial_started_at, w.trial_ends_at, w.trial_offered_at, w.claim_cap, w.claims_taken,
	       n.first_at, n.last_at, COALESCE(n.claimed, 0), COALESCE(n.used, 0)
	FROM workspaces w LEFT JOIN trial_use($1::uuid) n ON n.workspace_id = w.id
	WHERE (w.claim_cap IS NOT NULL OR w.trial_ends_at IS NOT NULL) AND ($1::uuid IS NULL OR w.id = $1)
	ORDER BY w.trial_ends_at NULLS LAST, w.name`

type adminTrial struct {
	ShopID string `json:"shopId"`
	Shop   string `json:"shop"`
	shopTrial
}

func loadTrials(ctx context.Context, db querier, shop *string) ([]adminTrial, error) {
	rows, err := db.Query(ctx, trialSQL, shop)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminTrial, error) {
		var t adminTrial
		var ends, first, last *time.Time
		err := r.Scan(&t.ShopID, &t.Shop, &t.StartedAt, &ends, &t.OfferedAt, &t.Cap, &t.Taken, &first, &last, &t.Claimed, &t.Used)
		if err == nil {
			t.reckon(now, ends, first, last)
		}
		return t, err
	})
}

func dayOf(t time.Time) time.Time {
	y, m, d := t.In(shopClock).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, shopClock)
}

func daysBetween(a, b time.Time) int { return int(math.Round(dayOf(b).Sub(dayOf(a)).Hours() / 24)) }

// reckon fills in what follows from the stored numbers.
func (t *shopTrial) reckon(now time.Time, ends, first, last *time.Time) {
	capped := t.Cap != nil && t.Taken >= *t.Cap
	t.State = "running"
	if t.Cap != nil && t.Taken*100 >= *t.Cap*trialWarnPct {
		t.State = "soon"
	}
	if ends != nil {
		final := ends.Add(-time.Second)
		day, left := final.In(shopClock).Format("2006-01-02"), max(daysBetween(now, final), -1)
		t.LastDay, t.DaysLeft = &day, &left
		if left <= trialWarnDays {
			t.State = "soon"
		}
		if left < 0 {
			t.State = "ended"
		}
	}
	if capped {
		t.State = "ended"
	}
	if first == nil || t.Claimed == 0 {
		return
	}
	// Counted from the first claim, not from the approval: until then the
	// coupon was not out. Not after the shop ran out of claims or of days.
	// A shorter time than a week says little: weekends differ.
	until := now
	if capped {
		until = *last
	}
	if ends != nil && !ends.After(until) {
		until = ends.Add(-time.Second)
	}
	t.Days = max(daysBetween(*first, until)+1, 1)
	t.Monthly = int(math.Round(float64(t.Claimed) * 30 / float64(max(t.Days, 7))))
	t.Plan = bestPlan(t.Monthly)
}

// GET /v1/admin/shops/trials — every shop in its free time or past it, those
// that end first on top.
func (s *Server) adminTrials(w http.ResponseWriter, r *http.Request) {
	list, err := loadTrials(r.Context(), s.DB, nil)
	if err != nil {
		s.internal(w, "trials", err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
