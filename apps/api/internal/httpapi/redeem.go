package httpapi

// Redeem in our own system. The customer shows the coupon; staff type the
// shop's code on the customer's phone, and the coupon is stamped "used".
// An admin can check every coupon and switch it back to unused (or mark it
// used); each change is kept in redemption_events.

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// expiresSQL: a coupon is usable for redeem_days after it was won, or until
// the campaign closes when the campaign sets no limit.
const expiresSQL = `CASE WHEN c.redeem_days IS NULL THEN c.closes_at
	ELSE cl.created_at + make_interval(days => c.redeem_days) END`

func couponState(redeemedAt *time.Time, expiresAt, now time.Time) string {
	switch {
	case redeemedAt != nil:
		return "used"
	case !now.Before(expiresAt):
		return "expired"
	default:
		return "ready"
	}
}

type myClaim struct {
	CampaignID  string     `json:"campaignId"`
	Title       string     `json:"title"`
	ImageURL    string     `json:"imageUrl"`
	ShopName    string     `json:"shopName"`
	QueueNo     int64      `json:"queueNo"`
	Code        string     `json:"code"`        // shown as QR / barcode / text
	CodeMode    string     `json:"codeMode"`    // random | shared | import
	CodeDisplay string     `json:"codeDisplay"` // all | qr | barcode | text
	ClaimedAt   time.Time  `json:"claimedAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	RedeemedAt  *time.Time `json:"redeemedAt"`
	State       string     `json:"state"`     // ready | used | expired
	Provinces   []string   `json:"provinces"` // where it can be used; empty = everywhere
}

const myClaimSelect = `
	SELECT c.id::text, c.title, c.image_url, w.name, cl.queue_no, cl.code, c.code_mode, c.code_display, cl.created_at, ` + expiresSQL + `, cl.redeemed_at, c.provinces
	FROM claims cl
	JOIN campaigns c ON c.id = cl.campaign_id
	JOIN workspaces w ON w.id = cl.workspace_id
	WHERE cl.user_id = $1 AND cl.status = 'granted'`

func scanMyClaim(row pgx.Row, m *myClaim, now time.Time) error {
	if err := row.Scan(&m.CampaignID, &m.Title, &m.ImageURL, &m.ShopName, &m.QueueNo, &m.Code, &m.CodeMode, &m.CodeDisplay,
		&m.ClaimedAt, &m.ExpiresAt, &m.RedeemedAt, &m.Provinces); err != nil {
		return err
	}
	m.State = couponState(m.RedeemedAt, m.ExpiresAt, now)
	return nil
}

// GET /v1/me/claims — seats the user has won, across all shops.
func (s *Server) myClaims(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	now := time.Now()
	out := []myClaim{}
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, myClaimSelect+` ORDER BY cl.created_at DESC LIMIT 100`, sess.UserID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m myClaim
			if err := scanMyClaim(rows, &m, now); err != nil {
				return err
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	if err != nil {
		s.internal(w, "my claims", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// usedProvinceSQL: where a coupon is used. One that works in a single
// province is used there; otherwise what the staff chose (arg), if anything.
func usedProvinceSQL(arg string) string {
	return `(SELECT CASE WHEN cardinality(c.provinces) = 1 THEN c.provinces[1] ELSE ` + arg + ` END
		FROM campaigns c WHERE c.id = claims.campaign_id)`
}

// POST /v1/me/claims/{campaignId}/redeem {"code": "...", "province": ""} — staff
// confirm on the customer's phone. province: the branch's, optional. Once used it cannot be undone here (only by an admin).
func (s *Server) redeemClaim(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		Code     string `json:"code"`
		Province string `json:"province"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	// Only to keep the server from being flooded: a guessed code gains nothing.
	if !s.allow(ctx, "rl:redeem:"+sess.UserID, 60, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
		return
	}

	var (
		claimID, wsID, shopCode string
		m                       myClaim
	)
	now := time.Now()
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			SELECT cl.id::text, cl.workspace_id::text, w.redeem_code
			FROM claims cl JOIN workspaces w ON w.id = cl.workspace_id
			WHERE cl.user_id = $1 AND cl.campaign_id = $2 AND cl.status = 'granted'`,
			sess.UserID, r.PathValue("campaignId"))
		if err := row.Scan(&claimID, &wsID, &shopCode); err != nil {
			return err
		}
		return scanMyClaim(tx.QueryRow(ctx, myClaimSelect+` AND cl.id = $2`, sess.UserID, claimID), &m, now)
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสิทธิ์นี้")
		return
	}
	if err != nil {
		s.internal(w, "load coupon", err)
		return
	}
	switch m.State {
	case "used":
		writeJSON(w, http.StatusOK, m) // already stamped: show the stamp again
		return
	case "expired":
		writeErr(w, http.StatusConflict, "expired", "สิทธิ์นี้หมดอายุแล้ว")
		return
	}
	if shopCode == "" {
		writeErr(w, http.StatusConflict, "no_code", "ร้านยังไม่ได้ตั้งรหัสยืนยัน กรุณาติดต่อร้าน")
		return
	}
	code := strings.TrimSpace(in.Code)
	if subtle.ConstantTimeCompare([]byte(code), []byte(shopCode)) != 1 {
		writeErr(w, http.StatusBadRequest, "wrong_code", "รหัสไม่ถูกต้อง")
		return
	}
	if in.Province != "" && (!isProvince(in.Province) || len(m.Provinces) > 0 && !slices.Contains(m.Provinces, in.Province)) {
		writeErr(w, http.StatusBadRequest, "wrong_province", "คูปองนี้ใช้ในจังหวัดนี้ไม่ได้")
		return
	}

	err = platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE claims SET redeemed_at = now(), used_province = `+usedProvinceSQL("$3::text")+`
			WHERE id = $1 AND workspace_id = $2 AND redeemed_at IS NULL`, claimID, wsID, in.Province)
		if err != nil || tag.RowsAffected() == 0 {
			return err // 0 rows: a second tap at the same moment already stamped it
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip)
			VALUES ($1, $2, 'used', 'customer', $3)`, claimID, wsID, clientIP(r))
		return err
	})
	if err != nil {
		s.internal(w, "redeem", err)
		return
	}
	err = platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		return scanMyClaim(tx.QueryRow(ctx, myClaimSelect+` AND cl.id = $2`, sess.UserID, claimID), &m, time.Now())
	})
	if err != nil {
		s.internal(w, "reload coupon", err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// ---------------------------------------------------------------------------
// admin

func validRedeemCode(c string) bool {
	n := utf8.RuneCountInString(c)
	if n < 4 || n > 32 {
		return false
	}
	for _, r := range c {
		if unicode.IsSpace(r) || !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// PATCH /v1/admin/workspaces/{ws} {"redeemCode": "..."}
func (s *Server) adminUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RedeemCode *string `json:"redeemCode"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.RedeemCode == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "ไม่มีข้อมูลที่จะแก้")
		return
	}
	code := strings.TrimSpace(*in.RedeemCode)
	if !validRedeemCode(code) {
		writeErr(w, http.StatusBadRequest, "bad_request", "รหัสต้องยาว 4–32 ตัว และไม่มีช่องว่าง")
		return
	}
	ctx := r.Context()
	wsID := r.PathValue("ws")
	var ws adminWorkspace
	err := s.DB.QueryRow(ctx, `
		UPDATE workspaces SET redeem_code = $2 WHERE id = $1
		RETURNING id::text, slug, name, redeem_code`, wsID, code).Scan(&ws.ID, &ws.Slug, &ws.Name, &ws.RedeemCode)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านนี้")
		return
	}
	if err != nil {
		s.internal(w, "update workspace", err)
		return
	}
	s.auditAs(r, "redeem_code_change", wsID, nil) // the code itself stays out of the log
	writeJSON(w, http.StatusOK, ws)
}

// POST /v1/admin/workspaces/{ws}/claims/{claim}/redeem {"used": false}
func (s *Server) adminSetRedeemed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Used *bool `json:"used"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Used == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "ต้องระบุ used")
		return
	}
	ctx := r.Context()
	wsID, claimID := r.PathValue("ws"), r.PathValue("claim")
	a := adminFrom(r)
	actor := a.Email
	if a.ViaToken {
		actor = "token"
	}
	action := "unused"
	set := "NULL, used_province = ''"
	cond := "redeemed_at IS NOT NULL"
	if *in.Used {
		action, set, cond = "used", "now(), used_province = "+usedProvinceSQL("''"), "redeemed_at IS NULL"
	}

	var c adminClaim
	changed := false
	err := platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE claims SET redeemed_at = `+set+`
			WHERE id = $1 AND workspace_id = $2 AND status = 'granted' AND `+cond, claimID, wsID)
		if err != nil {
			return err
		}
		if changed = tag.RowsAffected() > 0; changed {
			if _, err := tx.Exec(ctx, `
				INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip)
				VALUES ($1, $2, $3, $4, $5)`, claimID, wsID, action, actor, clientIP(r)); err != nil {
				return err
			}
		}
		return s.scanAdminClaim(tx.QueryRow(ctx, adminClaimSelect+` AND cl.id = $3`, wsID, "all", claimID), &c, time.Now())
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสิทธิ์นี้")
		return
	}
	if err != nil {
		s.internal(w, "set redeemed", err)
		return
	}
	if changed {
		s.auditAs(r, "claim_mark_"+action, claimID, nil)
	}
	writeJSON(w, http.StatusOK, c)
}

type redemptionEvent struct {
	Action    string    `json:"action"`
	Actor     string    `json:"actor"`
	IP        string    `json:"ip"`
	CreatedAt time.Time `json:"createdAt"`
}

// GET /v1/admin/workspaces/{ws}/claims/{claim}/events
func (s *Server) adminRedeemEvents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wsID, claimID := r.PathValue("ws"), r.PathValue("claim")
	out := []redemptionEvent{}
	err := platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT action, actor, ip, created_at FROM redemption_events
			WHERE claim_id = $1 AND workspace_id = $2 ORDER BY id DESC LIMIT 100`, claimID, wsID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (redemptionEvent, error) {
			var e redemptionEvent
			return e, row.Scan(&e.Action, &e.Actor, &e.IP, &e.CreatedAt)
		})
		return err
	})
	if out == nil {
		out = []redemptionEvent{}
	}
	if isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสิทธิ์นี้")
		return
	}
	if err != nil {
		s.internal(w, "redeem events", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
