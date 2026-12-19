package httpapi

// The shop's account website (account.sluxpop.com): the owner's view of the
// plan and how much of it is used. Read only; daily work stays in the back
// office, and there are no plans for sale or bills yet.

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// Months are counted on the shops' clock, wherever the server is.
var shopClock = time.FixedZone("Asia/Bangkok", 7*3600)

type accountCoupon struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Claimed int    `json:"claimed"`
	Used    int    `json:"used"`
}

// accountMonth reads "2026-12" as the first moment of that month and of the
// next one. Empty, unreadable, future and older than a year: this month.
func accountMonth(q string, now time.Time) (from, to time.Time) {
	now = now.In(shopClock)
	from = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, shopClock)
	if t, err := time.ParseInLocation("2006-01", q, shopClock); err == nil && t.Before(from) && !t.Before(from.AddDate(0, -11, 0)) {
		from = t
	}
	return from, from.AddDate(0, 1, 0)
}

// GET /v1/vendor/shops/{ws}/account?month=2026-12 -> the cap (trial), what
// the shop has handed out in all, and the month's numbers coupon by coupon.
func (s *Server) vendorAccount(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	ctx := r.Context()
	from, to := accountMonth(r.URL.Query().Get("month"), time.Now())
	out := struct {
		Month    string          `json:"month"`
		ClaimCap *int            `json:"claimCap"` // null = no cap
		Taken    int             `json:"taken"`    // handed out since the shop opened
		Claimed  int             `json:"claimed"`
		Used     int             `json:"used"`
		Coupons  []accountCoupon `json:"coupons"`
	}{Month: from.Format("2006-01"), Coupons: []accountCoupon{}}
	err := platform.WithWorkspace(ctx, s.DB, m.Workspace, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT claim_cap, claims_taken FROM workspaces WHERE id::text = $1`, m.Workspace).Scan(&out.ClaimCap, &out.Taken); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT c.campaign_id::text, k.title,
			       count(*) FILTER (WHERE c.created_at >= $2 AND c.created_at < $3)::int AS claimed,
			       count(*) FILTER (WHERE c.redeemed_at >= $2 AND c.redeemed_at < $3)::int AS used
			FROM claims c JOIN campaigns k ON k.id = c.campaign_id
			WHERE c.workspace_id::text = $1 AND c.status = 'granted'
			  AND ((c.created_at >= $2 AND c.created_at < $3) OR (c.redeemed_at >= $2 AND c.redeemed_at < $3))
			GROUP BY 1, 2 ORDER BY claimed DESC, used DESC, 2`, m.Workspace, from, to)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[accountCoupon])
		for _, c := range list {
			out.Claimed += c.Claimed
			out.Used += c.Used
			out.Coupons = append(out.Coupons, c)
		}
		return err
	})
	if err != nil {
		s.internal(w, "shop account", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
