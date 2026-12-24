package httpapi

// Made-up use of the sample shops, so that every badge has someone to show it
// (-demo-badges). It is in the database like real use: reports count it too.
// Everything it adds hangs on made-up customers and closed coupons with a mark,
// and goes with -remove-demo-badges. Only sample shops are touched, but for the
// area of three malls, which is true and stays.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const (
	demoBadgePeople = 10500 // the last people badge takes 10,000
	demoBadgeCoupon = "[ตัวอย่างป้าย] "
	demoBadgeHot    = 60 // claims today on each coupon to be "hot"
	// The made-up customers have fixed ids: found again, and no real one is taken for one.
	demoBadgeUsers = `(SELECT md5('sluxpop-demo-badges-' || n)::uuid FROM generate_series(0, 10499) n)`
)

// demoUse: people of a shop by when they came. back: of last month's, came again.
type demoUse struct{ older, last, this, back int }

// The first shops of a category get these, the next ones the same in smaller.
var demoUses = []demoUse{
	{710, 310, 220, 180}, {470, 240, 150, 60}, {350, 180, 90, 100}, {220, 120, 70, 30},
	{120, 70, 40, 45}, {58, 40, 30, 8}, {46, 30, 20, 4}, {24, 18, 12, 3},
}

// DemoBadgesDone is what was added, or taken away.
type DemoBadgesDone struct{ Shops, Uses, Hot, New int }

type demoBadgeShop struct {
	id, category, branch, province string
	open                           string // an open coupon that can be hot
	anyOpen                        bool
}

// DemoBadges gives the sample shops made-up use up to now, replacing what an
// earlier run gave: run it again in a new month. With remove, only takes it away.
func DemoBadges(ctx context.Context, db *pgxpool.Pool, now time.Time, remove bool) (DemoBadgesDone, error) {
	var done DemoBadgesDone
	rows, err := db.Query(ctx, `
		SELECT w.id::text, COALESCE(NULLIF(w.category, ''), 'other'), COALESCE(b.id::text, ''), COALESCE(b.province, ''), COALESCE(c.id::text, ''),
		       EXISTS (SELECT 1 FROM campaigns c WHERE c.workspace_id = w.id AND c.status = 'open' AND c.opens_at <= $2 AND c.closes_at > $2)
		FROM workspaces w
		LEFT JOIN LATERAL (SELECT b.id, p.province, p.name = ANY(ARRAY['เซ็นทรัลเวิลด์', 'เซ็นทรัลลาดพร้าว', 'สยามพารากอน']) AS known FROM branches b JOIN places p ON p.id = b.place_id
			WHERE b.workspace_id = w.id AND b.paused_at IS NULL
			ORDER BY 3 DESC, p.name <> 'เซ็นทรัลเวิลด์', b.id LIMIT 1) b ON true
		LEFT JOIN LATERAL (SELECT c.id FROM campaigns c WHERE c.workspace_id = w.id AND c.status = 'open'
			AND c.opens_at < $2::timestamptz - interval '4 days' AND c.closes_at > $2::timestamptz + interval '1 day'
			AND c.capacity - c.granted_count >= $3 AND NOT c.branch_quota ORDER BY c.opens_at LIMIT 1) c ON true
		WHERE w.slug LIKE $1 AND NOT w.private ORDER BY 2, COALESCE(b.known, false) DESC, w.slug`, demoSlugPrefix+"%", now, 2*demoBadgeHot)
	if err != nil {
		return done, err
	}
	shops, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (demoBadgeShop, error) {
		var s demoBadgeShop
		return s, r.Scan(&s.id, &s.category, &s.branch, &s.province, &s.open, &s.anyOpen)
	})
	if err != nil {
		return done, err
	}
	// Sent as a list: worked out inside the delete, it can be worked out again for every claim.
	rows, err = db.Query(ctx, `SELECT id::text FROM `+demoBadgeUsers+` u(id)`)
	if err != nil {
		return done, err
	}
	people, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return done, err
	}
	for _, s := range shops {
		if err := platform.WithWorkspace(ctx, db, s.id, func(tx pgx.Tx) error { return clearDemoBadges(ctx, tx, s.id, people) }); err != nil {
			return done, err
		}
	}
	if remove {
		done.Shops = len(shops)
		_, err := db.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, people)
		return done, err
	}

	if _, err := db.Exec(ctx, `
		INSERT INTO users (id, display_name, created_at) SELECT id, 'ลูกค้าตัวอย่าง', $1::timestamptz - interval '200 days' FROM `+demoBadgeUsers+` u(id)
		ON CONFLICT (id) DO NOTHING`, now); err != nil {
		return done, err
	}
	for place, area := range map[string]string{"เซ็นทรัลเวิลด์": "ราชประสงค์", "เซ็นทรัลลาดพร้าว": "ลาดพร้าว", "สยามพารากอน": "สยาม"} {
		if _, err := db.Exec(ctx, `
			WITH p AS (SELECT id, province FROM places WHERE name = $1 AND area_id IS NULL),
			     n AS (INSERT INTO areas (name, province) SELECT $2, province FROM p ON CONFLICT (province, name) DO UPDATE SET name = EXCLUDED.name RETURNING id)
			UPDATE places SET area_id = n.id FROM p, n WHERE places.id = p.id`, place, area); err != nil {
			return done, fmt.Errorf("area of %s: %w", place, err)
		}
	}

	type plan struct {
		use     demoUse
		created time.Time
		hot     string
	}
	plans := make([]plan, len(shops))
	var many []int // shops that can have thousands: nothing else to show first
	inCategory := map[string]int{}
	for i, s := range shops {
		k := inCategory[s.category]
		inCategory[s.category]++
		use, size := demoUses[k%len(demoUses)], k/len(demoUses)+1
		use = demoUse{use.older / size, use.last / size, use.this / size, use.back / size}
		// No two shops with the same numbers.
		use.older -= use.older * (i * 37 % 25) / 100
		use.last += use.last * (i * 7 % 9) / 100
		use.this -= use.this * (i * 11 % 17) / 100
		// The first two of a category lead it and its area; the hot and the new come later.
		created := now.AddDate(0, 0, -200)
		if s.anyOpen && k >= 5 && done.New < 3 {
			use, created = demoUse{0, 0, 12 + i%9, 0}, now.AddDate(0, 0, -9-done.New)
			done.New++
		}
		hot := ""
		if s.open != "" && k >= 2 && k < 5 && done.Hot < 2 {
			hot = s.open
			done.Hot++
		}
		plans[i] = plan{use, created, hot}
		if people := use.last + use.this; hot == "" && use.older > 0 && peopleStep(use.older+people) > 0 && use.back*100 < badgeLovePct*people {
			many = append(many, i)
		}
	}
	// One shop for each step of the people badge above a thousand, the busier the
	// higher. They came long ago: the other badges stay as they are.
	slices.SortStableFunc(many, func(a, b int) int { return cmp.Compare(plans[a].use.last, plans[b].use.last) })
	for n, i := range many[:min(len(many), 9)] {
		use := &plans[i].use
		use.older = (n+2)*1000 + 40 + i*37%300 - use.last - use.this
	}

	for i, s := range shops {
		use, created, hot := plans[i].use, plans[i].created, plans[i].hot
		err := platform.WithWorkspace(ctx, db, s.id, func(tx pgx.Tx) error {
			n, err := addDemoUse(ctx, tx, s, use, i*97, now)
			done.Uses += n
			if err != nil || hot == "" {
				return err
			}
			return addDemoClaims(ctx, tx, s, hot, now)
		})
		if err == nil {
			_, err = db.Exec(ctx, `UPDATE workspaces SET created_at = $2 WHERE id = $1`, s.id, created)
		}
		if err != nil {
			return done, err
		}
		done.Shops++
	}
	return done, nil
}

// clearDemoBadges takes the made-up claims of one shop away and gives their seats back.
func clearDemoBadges(ctx context.Context, tx pgx.Tx, ws string, people []string) error {
	if _, err := tx.Exec(ctx, `
		WITH gone AS (DELETE FROM claims WHERE workspace_id = $1 AND user_id = ANY($2::uuid[]) RETURNING campaign_id, released_at),
		     n AS (SELECT campaign_id, count(*) FILTER (WHERE released_at IS NULL) AS held FROM gone GROUP BY 1)
		UPDATE campaigns c SET granted_count = GREATEST(c.granted_count - n.held, 0) FROM n WHERE c.id = n.campaign_id`, ws, people); err != nil {
		return err
	}
	// A closed coupon with the mark and nobody real in it.
	_, err := tx.Exec(ctx, `DELETE FROM campaigns c WHERE workspace_id = $1 AND status = 'closed' AND starts_with(title, $2)
		AND NOT EXISTS (SELECT 1 FROM claims WHERE campaign_id = c.id)`, ws, demoBadgeCoupon)
	return err
}

// addDemoUse adds two closed coupons and the uses of them, confirmed by a scan.
func addDemoUse(ctx context.Context, tx pgx.Tx, s demoBadgeShop, use demoUse, from int, now time.Time) (int, error) {
	var coupons [2]string
	for i, title := range []string{"คูปองรอบแรก", "คูปองรอบสอง"} {
		if err := tx.QueryRow(ctx, `
			INSERT INTO campaigns (workspace_id, title, description, capacity, opens_at, closes_at, status, show_on_home, category, created_at)
			VALUES ($1, $2, 'ยอดใช้สมมติสำหรับดูป้ายรางวัล', 12000, $3, $4, 'closed', false, $5, $3) RETURNING id::text`,
			s.id, demoBadgeCoupon+title, now.AddDate(0, 0, -200), now, s.category).Scan(&coupons[i]); err != nil {
			return 0, err
		}
	}
	m0, m1 := badgeMonth(now)
	var campaign []string
	var who []int
	var at []time.Time
	add := func(coupon, person int, t time.Time) {
		campaign, who, at = append(campaign, coupons[coupon]), append(who, (from+person)%demoBadgePeople), append(at, t)
	}
	// spread puts person i of n somewhere between a and b, not in order.
	spread := func(a, b time.Time, i, n int) time.Time {
		return a.Add(time.Duration(float64(b.Sub(a)) * (float64(i*61%n) + 0.5) / float64(n)))
	}
	person := 0
	for i := range use.last {
		t := spread(m0, m1, i, use.last)
		add(0, person, t)
		if i < use.back {
			again := t.AddDate(0, 0, 3)
			if again.After(now) {
				again = t.AddDate(0, 0, -3)
			}
			add(1, person, again)
		}
		person++
	}
	for i := range use.this {
		add(0, person, spread(m1, now, i, use.this))
		person++
	}
	for i := range use.older {
		add(0, person, spread(now.AddDate(0, 0, -195), now.AddDate(0, 0, -95), i, use.older))
		person++
	}
	_, err := tx.Exec(ctx, `
		WITH used AS (
			INSERT INTO claims (campaign_id, workspace_id, user_id, queue_no, status, created_at, redeemed_at, used_branch_id, used_province)
			SELECT v.c, $1, md5('sluxpop-demo-badges-' || v.n)::uuid, row_number() OVER (PARTITION BY v.c ORDER BY v.at), 'granted',
			       v.at - interval '40 minutes', v.at, NULLIF($5, '')::uuid, $6
			FROM unnest($2::uuid[], $3::int[], $4::timestamptz[]) v(c, n, at)
			RETURNING id, campaign_id, redeemed_at
		), events AS (
			INSERT INTO redemption_events (claim_id, workspace_id, action, actor, method, branch_id, created_at)
			SELECT id, $1, 'used', 'demo', 'scan', NULLIF($5, '')::uuid, redeemed_at FROM used
		)
		UPDATE campaigns SET granted_count = n.n FROM (SELECT campaign_id, count(*) AS n FROM used GROUP BY 1) n WHERE id = n.campaign_id`,
		s.id, campaign, who, at, s.branch, s.province)
	return len(at), err
}

// addDemoClaims: many people take an open coupon today; they have not used it.
func addDemoClaims(ctx context.Context, tx pgx.Tx, s demoBadgeShop, coupon string, now time.Time) error {
	_, err := tx.Exec(ctx, `
		WITH taken AS (
			INSERT INTO claims (campaign_id, workspace_id, user_id, queue_no, status, created_at)
			SELECT $1, $2, md5('sluxpop-demo-badges-' || n)::uuid,
			       (SELECT COALESCE(max(queue_no), 0) FROM claims WHERE campaign_id = $1) + n + 1, 'granted', $3::timestamptz - n * interval '15 minutes'
			FROM generate_series(0, $4 - 1) n
			ON CONFLICT (campaign_id, user_id) DO NOTHING RETURNING 1
		)
		UPDATE campaigns SET granted_count = granted_count + (SELECT count(*) FROM taken) WHERE id = $1`, coupon, s.id, now, demoBadgeHot)
	return err
}
