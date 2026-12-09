package httpapi

// Customer care from the console ("ลูกค้า"): find a customer by phone, LINE
// user ID or name, see the coupons they hold and used, and help them:
//
//   - unlock OTP: clears today's limits when they asked for codes too often
//   - remove phone: they verify a (new) number again
//   - block / unblock: LINE sign-in is refused and their sessions end
//   - restore a used coupon: it can be used again
//   - delete: personal data is wiped, the coupon history stays nameless
//
// Anything that changes the customer, except unlocking OTP, asks for the
// admin's own 6-digit code and a reason, both kept in the audit log. Delete
// is for owners only. The script token (ADMIN_TOKEN) cannot reach any of it:
// it is personal data.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/adminauth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/auth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const (
	sessionCutKey   = "usr:cut:"
	customerSearchN = 20
)

var lineUserID = regexp.MustCompile(`^U[0-9a-f]{32}$`)

// cutSessions ends every session the customer holds now: tokens are signed,
// not stored, so the time is kept and older tokens are refused (sessionCut).
func (s *Server) cutSessions(ctx context.Context, userID string) error {
	return s.Redis.Set(ctx, sessionCutKey+userID, time.Now().Unix(), s.Sessions.TTL+time.Hour).Err()
}

// sessionCut: the token was issued before its customer's sessions were ended.
// Redis down: let it through (logged); blocked customers still cannot sign in.
func (s *Server) sessionCut(ctx context.Context, sess auth.Session) bool {
	cut, err := s.Redis.Get(ctx, sessionCutKey+sess.UserID).Int64()
	if errors.Is(err, redis.Nil) {
		return false
	}
	if err != nil {
		s.Log.Warn("session cut", "err", err)
		return false
	}
	issued := sess.Exp - int64(s.Sessions.TTL.Seconds())
	return issued < cut
}

// requireCare: a signed-in admin with their own account (not the script token).
func (s *Server) requireCare(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if adminFrom(r).ViaToken {
			writeErr(w, http.StatusForbidden, "forbidden", "ต้องเข้าสู่ระบบด้วยบัญชีของตัวเอง")
			return
		}
		next(w, r)
	})
}

func maskLineID(id string) string {
	if len(id) < 10 {
		return id
	}
	return id[:5] + "…" + id[len(id)-4:]
}

type customerRow struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Picture    string     `json:"picture"`
	Phone      string     `json:"phone"`  // masked
	LineID     string     `json:"lineId"` // masked in the list, whole in the detail
	CreatedAt  time.Time  `json:"createdAt"`
	BlockedAt  *time.Time `json:"blockedAt"`
	DeletedAt  *time.Time `json:"deletedAt"`
	Coupons    int        `json:"coupons"` // granted
	Used       int        `json:"used"`
	phoneEnc   []byte
	lineIDFull string
}

const customerCols = `u.id::text, u.display_name, u.picture_url, u.phone_enc, COALESCE(u.line_user_id, ''), u.created_at, u.blocked_at, u.deleted_at`

// countCoupons fills each customer's coupon counts. Claims belong to shops
// (row-level security), so each customer's are read as theirs.
func (s *Server) countCoupons(ctx context.Context, cs []customerRow) error {
	if len(cs) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		for i := range cs {
			if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", cs[i].ID); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE redeemed_at IS NOT NULL)
				FROM claims WHERE user_id = $1 AND status = 'granted'`, cs[i].ID).Scan(&cs[i].Coupons, &cs[i].Used); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Server) scanCustomer(row pgx.Row, c *customerRow) error {
	if err := row.Scan(&c.ID, &c.Name, &c.Picture, &c.phoneEnc, &c.lineIDFull, &c.CreatedAt, &c.BlockedAt, &c.DeletedAt); err != nil {
		return err
	}
	if len(c.phoneEnc) > 0 {
		if e164, err := s.Phone.Decrypt(c.phoneEnc); err == nil {
			c.Phone = phone.Mask(e164)
		}
	}
	c.LineID = maskLineID(c.lineIDFull)
	return nil
}

// GET /v1/admin/customers?q= — a phone number, a LINE user ID or part of a name.
func (s *Server) adminCustomers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a := adminFrom(r)
	if !s.allow(ctx, "adm:cust:"+a.ID, 120, 15*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ค้นหาบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var where, by string
	var arg any
	switch {
	case lineUserID.MatchString(q):
		where, arg, by = `u.line_user_id = $1`, q, "line"
	default:
		if e164, err := phone.Normalize(q); err == nil {
			where, arg, by = `u.phone_hash = $1`, s.Phone.Hash(e164), "phone"
			break
		}
		if utf8.RuneCountInString(q) < 2 || utf8.RuneCountInString(q) > 60 {
			writeErr(w, http.StatusBadRequest, "bad_query", "กรอกเบอร์มือถือ 10 หลัก, LINE user ID (ขึ้นต้นด้วย U) หรือชื่ออย่างน้อย 2 ตัวอักษร")
			return
		}
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		where, arg, by = `u.display_name ILIKE '%' || $1 || '%'`, esc, "name"
	}
	rows, err := s.DB.Query(ctx, `SELECT `+customerCols+` FROM users u WHERE `+where+
		` ORDER BY u.deleted_at IS NOT NULL, u.created_at DESC LIMIT `+strconv.Itoa(customerSearchN+1), arg)
	if err != nil {
		s.internal(w, "customer search", err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (customerRow, error) {
		var c customerRow
		return c, s.scanCustomer(row, &c)
	})
	if err != nil {
		s.internal(w, "customer search", err)
		return
	}
	more := len(out) > customerSearchN
	if more {
		out = out[:customerSearchN]
	}
	if out == nil {
		out = []customerRow{}
	}
	if err := s.countCoupons(ctx, out); err != nil {
		s.internal(w, "customer counts", err)
		return
	}
	// The search itself is kept, not what was typed: a phone number is personal data.
	s.auditAs(r, "customer_search", by, map[string]any{"found": len(out)})
	writeJSON(w, http.StatusOK, map[string]any{"customers": out, "more": more, "by": by})
}

type customerClaim struct {
	ClaimID     string     `json:"claimId"`
	WorkspaceID string     `json:"workspaceId"`
	CampaignID  string     `json:"campaignId"`
	Title       string     `json:"title"`
	ShopName    string     `json:"shopName"`
	Status      string     `json:"status"` // granted | full | rejected
	State       string     `json:"state"`  // ready | used | expired, for granted
	Code        string     `json:"code"`
	UseMode     string     `json:"useMode"`
	ClaimedAt   time.Time  `json:"claimedAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	RedeemedAt  *time.Time `json:"redeemedAt"`
	UsedAt      string     `json:"usedAt"` // branch name, if used at one
}

type otpState struct {
	CooldownLeft int    `json:"cooldownLeft"` // seconds before another SMS
	SentToday    int    `json:"sentToday"`
	DailyLimit   int    `json:"dailyLimit"`
	Changes      int    `json:"changesToday"` // phone number changes
	ChangeLimit  int    `json:"changeLimit"`
	Pending      string `json:"pending"` // a code is out to this (masked) number
	Locked       bool   `json:"locked"`
}

type customerAction struct {
	Action    string         `json:"action"`
	Actor     string         `json:"actor"`
	Detail    map[string]any `json:"detail"`
	CreatedAt time.Time      `json:"createdAt"`
}

type customerDetail struct {
	customerRow
	PhoneVerifiedAt *time.Time       `json:"phoneVerifiedAt"`
	ConsentAt       *time.Time       `json:"consentAt"`
	OffersAt        *time.Time       `json:"offersAt"`
	Province        string           `json:"province"`
	OTP             otpState         `json:"otp"`
	Claims          []customerClaim  `json:"claims"`
	Actions         []customerAction `json:"actions"`
}

func (s *Server) loadCustomer(ctx context.Context, id string) (customerDetail, error) {
	var d customerDetail
	err := s.scanCustomerDetail(s.DB.QueryRow(ctx, `SELECT `+customerCols+`, u.phone_verified_at, u.pdpa_consent_at, u.offers_consent_at, u.province
		FROM users u WHERE u.id = $1`, id), &d)
	if err != nil {
		return d, err
	}
	d.LineID = d.lineIDFull
	now := time.Now()
	d.Claims = []customerClaim{}
	err = platform.WithUser(ctx, s.DB, id, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT cl.id::text, cl.workspace_id::text, c.id::text, c.title, w.name, cl.status, COALESCE(cl.code, ''), c.use_mode,
			       cl.created_at, `+expiresSQL+`, cl.redeemed_at, COALESCE(b.name, '')
			FROM claims cl
			JOIN campaigns c ON c.id = cl.campaign_id
			JOIN workspaces w ON w.id = cl.workspace_id
			LEFT JOIN branches b ON b.id = cl.used_branch_id
			WHERE cl.user_id = $1
			ORDER BY cl.created_at DESC LIMIT 200`, id)
		if err != nil {
			return err
		}
		d.Claims, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (customerClaim, error) {
			var c customerClaim
			err := row.Scan(&c.ClaimID, &c.WorkspaceID, &c.CampaignID, &c.Title, &c.ShopName, &c.Status, &c.Code, &c.UseMode,
				&c.ClaimedAt, &c.ExpiresAt, &c.RedeemedAt, &c.UsedAt)
			if c.Status == "granted" {
				c.State = couponState(c.RedeemedAt, c.ExpiresAt, now)
			}
			return c, err
		})
		return err
	})
	if err != nil {
		return d, err
	}
	if d.Claims == nil {
		d.Claims = []customerClaim{}
	}
	for _, c := range d.Claims {
		if c.Status == "granted" {
			d.Coupons++
			if c.RedeemedAt != nil {
				d.Used++
			}
		}
	}
	d.OTP = s.otpStateOf(ctx, id, d.phoneEnc)
	rows, err := s.DB.Query(ctx, `SELECT action, actor, detail, created_at FROM admin_audit
		WHERE target = $1 AND action LIKE 'customer\_%' AND action <> 'customer_view' ORDER BY created_at DESC LIMIT 50`, id)
	if err != nil {
		return d, err
	}
	d.Actions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (customerAction, error) {
		var a customerAction
		return a, row.Scan(&a.Action, &a.Actor, &a.Detail, &a.CreatedAt)
	})
	if d.Actions == nil {
		d.Actions = []customerAction{}
	}
	return d, err
}

func (s *Server) scanCustomerDetail(row pgx.Row, d *customerDetail) error {
	c := &d.customerRow
	if err := row.Scan(&c.ID, &c.Name, &c.Picture, &c.phoneEnc, &c.lineIDFull, &c.CreatedAt, &c.BlockedAt, &c.DeletedAt,
		&d.PhoneVerifiedAt, &d.ConsentAt, &d.OffersAt, &d.Province); err != nil {
		return err
	}
	if len(c.phoneEnc) > 0 {
		if e164, err := s.Phone.Decrypt(c.phoneEnc); err == nil {
			c.Phone = phone.Mask(e164)
		}
	}
	return nil
}

// otpKeys: every OTP limit kept for the customer, with the numbers they
// verified or asked a code for.
func (s *Server) otpKeys(ctx context.Context, userID string, phoneEnc []byte) (keys []string, pending string) {
	keys = []string{"otp:" + userID, "otp:cd:" + userID, "otp:day:u:" + userID, phoneChangeKey + userID}
	if len(phoneEnc) > 0 {
		if e164, err := s.Phone.Decrypt(phoneEnc); err == nil {
			keys = append(keys, fmt.Sprintf("otp:day:p:%x", s.Phone.Hash(e164)))
		}
	}
	if p, err := s.Redis.HGet(ctx, "otp:"+userID, "phone").Result(); err == nil && p != "" {
		keys = append(keys, fmt.Sprintf("otp:day:p:%x", s.Phone.Hash(p)))
		pending = phone.Mask(p)
	}
	return keys, pending
}

func (s *Server) otpStateOf(ctx context.Context, userID string, phoneEnc []byte) otpState {
	st := otpState{DailyLimit: otpDailyLimit, ChangeLimit: phoneChangeLimit}
	_, st.Pending = s.otpKeys(ctx, userID, phoneEnc)
	if ttl, err := s.Redis.TTL(ctx, "otp:cd:"+userID).Result(); err == nil && ttl > 0 {
		st.CooldownLeft = int(ttl.Seconds())
	}
	st.SentToday, _ = s.Redis.Get(ctx, "otp:day:u:"+userID).Int()
	st.Changes, _ = s.Redis.Get(ctx, phoneChangeKey+userID).Int()
	st.Locked = st.SentToday >= otpDailyLimit || st.Changes >= phoneChangeLimit
	return st
}

// GET /v1/admin/customers/{id}
func (s *Server) adminCustomer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d, err := s.loadCustomer(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบลูกค้านี้")
		return
	}
	if err != nil {
		s.internal(w, "customer", err)
		return
	}
	s.auditAs(r, "customer_view", id, nil)
	writeJSON(w, http.StatusOK, d)
}

// GET /v1/admin/customers/{id}/phone — the whole number, to call them back.
func (s *Server) adminCustomerPhone(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var enc []byte
	err := s.DB.QueryRow(r.Context(), `SELECT phone_enc FROM users WHERE id = $1`, id).Scan(&enc)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบลูกค้านี้")
		return
	}
	if err != nil {
		s.internal(w, "customer phone", err)
		return
	}
	if len(enc) == 0 {
		writeErr(w, http.StatusNotFound, "no_phone", "ลูกค้ายังไม่ได้ยืนยันเบอร์")
		return
	}
	e164, err := s.Phone.Decrypt(enc)
	if err != nil {
		s.internal(w, "decrypt phone", err)
		return
	}
	s.auditAs(r, "customer_phone_view", id, nil)
	writeJSON(w, http.StatusOK, map[string]string{"phone": "0" + strings.TrimPrefix(e164, "+66")})
}

// careInput: the admin's code and why, for every change but unlocking OTP.
type careInput struct {
	Code    string `json:"code"`
	Reason  string `json:"reason"`
	Blocked *bool  `json:"blocked,omitempty"`
}

func (s *Server) careConfirm(w http.ResponseWriter, r *http.Request, in *careInput) bool {
	if !readJSON(w, r, in) {
		return false
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if n := utf8.RuneCountInString(in.Reason); n < 5 || n > 300 {
		writeErr(w, http.StatusBadRequest, "reason_required", "กรุณาระบุเหตุผลอย่างน้อย 5 ตัวอักษร (เช่น เลขเคสหรือสิ่งที่ลูกค้าแจ้ง)")
		return false
	}
	return s.confirmCode(w, r, in.Code)
}

func (s *Server) replyCustomer(w http.ResponseWriter, r *http.Request, id string) {
	d, err := s.loadCustomer(r.Context(), id)
	if err != nil {
		s.internal(w, "customer reload", err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// customerExists answers 404 for a customer that is not there (or deleted, when live).
func (s *Server) customerExists(w http.ResponseWriter, r *http.Request, id string, live bool) (phoneEnc []byte, ok bool) {
	var deleted *time.Time
	err := s.DB.QueryRow(r.Context(), `SELECT phone_enc, deleted_at FROM users WHERE id = $1`, id).Scan(&phoneEnc, &deleted)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบลูกค้านี้")
		return nil, false
	}
	if err != nil {
		s.internal(w, "customer", err)
		return nil, false
	}
	if live && deleted != nil {
		writeErr(w, http.StatusConflict, "deleted", "ลูกค้านี้ถูกลบข้อมูลแล้ว")
		return nil, false
	}
	return phoneEnc, true
}

// POST /v1/admin/customers/{id}/otp-unlock — today's OTP limits start over.
func (s *Server) adminCustomerOTPUnlock(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	enc, ok := s.customerExists(w, r, id, true)
	if !ok {
		return
	}
	keys, _ := s.otpKeys(r.Context(), id, enc)
	if err := s.Redis.Del(r.Context(), keys...).Err(); err != nil {
		s.internal(w, "otp unlock", err)
		return
	}
	s.auditAs(r, "customer_otp_unlock", id, nil)
	s.replyCustomer(w, r, id)
}

// POST /v1/admin/customers/{id}/phone-reset {code, reason} — the number is
// removed; the app asks them to verify one again.
func (s *Server) adminCustomerPhoneReset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in careInput
	if !s.careConfirm(w, r, &in) {
		return
	}
	enc, ok := s.customerExists(w, r, id, true)
	if !ok {
		return
	}
	ctx := r.Context()
	keys, _ := s.otpKeys(ctx, id, enc)
	if _, err := s.DB.Exec(ctx, `UPDATE users SET phone_hash = NULL, phone_enc = NULL, phone_verified_at = NULL WHERE id = $1`, id); err != nil {
		s.internal(w, "phone reset", err)
		return
	}
	s.Redis.Del(ctx, keys...)
	if err := s.cutSessions(ctx, id); err != nil {
		s.Log.Error("cut sessions", "err", err)
	}
	s.auditAs(r, "customer_phone_reset", id, map[string]any{"reason": in.Reason})
	s.replyCustomer(w, r, id)
}

// POST /v1/admin/customers/{id}/block {blocked, code, reason}
func (s *Server) adminCustomerBlock(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in careInput
	if !s.careConfirm(w, r, &in) {
		return
	}
	if in.Blocked == nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "ต้องระบุ blocked")
		return
	}
	if _, ok := s.customerExists(w, r, id, true); !ok {
		return
	}
	ctx := r.Context()
	set, action := "NULL", "customer_unblock"
	if *in.Blocked {
		set, action = "now()", "customer_block"
	}
	if _, err := s.DB.Exec(ctx, `UPDATE users SET blocked_at = `+set+` WHERE id = $1`, id); err != nil {
		s.internal(w, "block", err)
		return
	}
	if *in.Blocked {
		if err := s.cutSessions(ctx, id); err != nil {
			s.Log.Error("cut sessions", "err", err)
		}
	}
	s.auditAs(r, action, id, map[string]any{"reason": in.Reason})
	s.replyCustomer(w, r, id)
}

// POST /v1/admin/customers/{id}/delete {code, reason} — owners only. The
// person's data is wiped; their coupons stay, nameless, so counts add up.
func (s *Server) adminCustomerDelete(w http.ResponseWriter, r *http.Request) {
	if a := adminFrom(r); a.Role != adminauth.RoleOwner {
		writeErr(w, http.StatusForbidden, "owner_only", "เฉพาะผู้ดูแลระบบเท่านั้น")
		return
	}
	id := r.PathValue("id")
	var in careInput
	if !s.careConfirm(w, r, &in) {
		return
	}
	enc, ok := s.customerExists(w, r, id, true)
	if !ok {
		return
	}
	ctx := r.Context()
	keys, _ := s.otpKeys(ctx, id, enc)
	if _, err := s.DB.Exec(ctx, `UPDATE users SET line_user_id = NULL, email = NULL, display_name = '', picture_url = '',
		phone_hash = NULL, phone_enc = NULL, phone_verified_at = NULL, pdpa_consent_at = NULL, offers_consent_at = NULL,
		province = '', blocked_at = NULL, deleted_at = now() WHERE id = $1`, id); err != nil {
		s.internal(w, "customer delete", err)
		return
	}
	s.Redis.Del(ctx, keys...)
	if err := s.cutSessions(ctx, id); err != nil {
		s.Log.Error("cut sessions", "err", err)
	}
	s.auditAs(r, "customer_delete", id, map[string]any{"reason": in.Reason})
	s.replyCustomer(w, r, id)
}

// POST /v1/admin/customers/{id}/claims/{claim}/restore {code, reason} — a
// used coupon can be used again (staff confirmed by mistake, the shop's
// system failed). A coupon that has ended stays used.
func (s *Server) adminCustomerRestore(w http.ResponseWriter, r *http.Request) {
	id, claimID := r.PathValue("id"), r.PathValue("claim")
	var in careInput
	if !s.careConfirm(w, r, &in) {
		return
	}
	if _, ok := s.customerExists(w, r, id, false); !ok {
		return
	}
	ctx := r.Context()
	var wsID, title string
	var redeemed *time.Time
	var expires time.Time
	err := platform.WithUser(ctx, s.DB, id, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT cl.workspace_id::text, c.title, cl.redeemed_at, `+expiresSQL+`
			FROM claims cl JOIN campaigns c ON c.id = cl.campaign_id
			WHERE cl.id = $1 AND cl.user_id = $2 AND cl.status = 'granted'`, claimID, id).Scan(&wsID, &title, &redeemed, &expires)
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้ของลูกค้า")
		return
	}
	if err != nil {
		s.internal(w, "restore load", err)
		return
	}
	if redeemed == nil {
		writeErr(w, http.StatusConflict, "not_used", "คูปองนี้ยังไม่ได้ใช้")
		return
	}
	if !expires.After(time.Now()) {
		writeErr(w, http.StatusConflict, "expired", "คูปองนี้หมดอายุแล้ว คืนให้ใช้อีกไม่ได้")
		return
	}
	a := adminFrom(r)
	err = platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE claims SET redeemed_at = NULL, used_branch_id = NULL, used_province = ''
			WHERE id = $1 AND workspace_id = $2 AND redeemed_at IS NOT NULL`, claimID, wsID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip)
			VALUES ($1, $2, 'unused', $3, $4)`, claimID, wsID, a.Email, clientIP(r))
		return err
	})
	if err != nil {
		s.internal(w, "restore", err)
		return
	}
	s.auditAs(r, "customer_claim_restore", id, map[string]any{"reason": in.Reason, "claim": claimID, "coupon": title})
	s.replyCustomer(w, r, id)
}
