package httpapi

// A time that starts when the customer taps "use this coupon", for shops
// whose staff do not confirm. Until then the code is not shown. When the time
// ends the coupon is used by itself (the worker stamps it, see queue/release.go
// and redeemedSQL) or has run out like one not used in time. Staff can still
// confirm it while the time runs.

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const maxTimerMinutes = 1440

type useTimer struct {
	TimerMinutes int    `json:"timerMinutes"` // 0 = none
	TimerEnd     string `json:"timerEnd"`     // used | expired (the seat goes back) | expired_keep (it does not)
}

var timerEnds = map[string]bool{"used": true, "expired": true, "expired_keep": true}

// badTimer returns a message when the form's timer cannot be saved.
func (in useSettings) badTimer() string {
	switch {
	case in.TimerMinutes != nil && (*in.TimerMinutes < 0 || *in.TimerMinutes > maxTimerMinutes):
		return "เวลาหลังกดใช้ต้องอยู่ระหว่าง 1 ถึง 1,440 นาที"
	case in.TimerEnd != nil && !timerEnds[*in.TimerEnd]:
		return "เมื่อหมดเวลาหลังกดใช้ ต้องเป็น used, expired หรือ expired_keep"
	}
	return ""
}

// POST /v1/me/claims/{campaignId}/start — the customer uses the coupon now:
// its time starts. Again, or on a coupon without a time, changes nothing.
func (s *Server) startUse(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	if !s.allow(ctx, "rl:redeem:"+sess.UserID, 60, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	var claimID, wsID string
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id::text, workspace_id::text FROM claims
			WHERE user_id = $1 AND campaign_id = $2 AND status = 'granted'`,
			sess.UserID, r.PathValue("campaignId")).Scan(&claimID, &wsID)
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสิทธิ์นี้")
		return
	}
	if err != nil {
		s.internal(w, "load coupon", err)
		return
	}
	err = platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		// Never later than it could be used anyway.
		tag, err := tx.Exec(ctx, `
			UPDATE claims cl SET use_started_at = now(),
			       auto_used_at = CASE WHEN c.timer_end = 'used' THEN LEAST(now() + make_interval(mins => c.timer_minutes), `+expiresSQL+`) END,
			       expires_at = CASE WHEN c.timer_end <> 'used' THEN LEAST(now() + make_interval(mins => c.timer_minutes), `+expiresSQL+`) ELSE cl.expires_at END,
			       expires_before_use = cl.expires_at, seat_kept = (c.timer_end = 'expired_keep')
			FROM campaigns c
			WHERE cl.id = $1 AND cl.workspace_id = $2 AND c.id = cl.campaign_id AND c.timer_minutes IS NOT NULL
			  AND cl.use_started_at IS NULL AND cl.redeemed_at IS NULL AND cl.released_at IS NULL AND `+expiresSQL+` > now()`, claimID, wsID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip, method)
			VALUES ($1, $2, 'started', 'customer-self', $3, 'self')`, claimID, wsID, clientIP(r))
		return err
	})
	if err != nil {
		s.internal(w, "start use", err)
		return
	}
	var m myClaim
	err = platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		return scanMyClaim(tx.QueryRow(ctx, myClaimSelect+` AND cl.id = $2`, sess.UserID, claimID), &m, time.Now(), langOf(r))
	})
	if err != nil {
		s.internal(w, "reload coupon", err)
		return
	}
	if m.State == "expired" {
		writeExpired(w, m)
		return
	}
	ms := []myClaim{m}
	s.fillUse(ctx, ms)
	writeJSON(w, http.StatusOK, ms[0])
}
