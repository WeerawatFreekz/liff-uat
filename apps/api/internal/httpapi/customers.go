package httpapi

// Customer care from the console ("ลูกค้า"): find a customer by phone, LINE
// user ID or name, see the coupons they hold and used, and help them:
//
//   - unlock OTP: clears today's limits when they asked for codes too often
//   - remove phone: they verify a (new) number again; in the LINE app that
//     number then gets this wallet back, coupons and all
//   - log out everywhere: every session ends, they sign in with an OTP again
//   - block / unblock: sign-in is refused and their sessions end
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
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const customerSearchN = 20

var lineUserID = regexp.MustCompile(`^U[0-9a-f]{32}$`)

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
	TimedOut    bool       `json:"timedOut"` // expired: not used in time after claiming
	UsedAt      string     `json:"usedAt"`   // branch name, if used at one
}

type otpState struct {
	CooldownLeft int  `json:"cooldownLeft"` // seconds before another SMS
	SentToday    int  `json:"sentToday"`
	DailyLimit   int  `json:"dailyLimit"`
	Changes      int  `json:"changesToday"` // the LINE account moved to another number
	ChangeLimit  int  `json:"changeLimit"`
	Locked       bool `json:"locked"`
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
	FirstName       string           `json:"firstName"`
	LastName        string           `json:"lastName"`
	BirthDate       string           `json:"birthDate"`
	ProfileAt       *time.Time       `json:"profileAt"`
	LineFriend      *bool            `json:"lineFriend"`
	LastLoginAt     *time.Time       `json:"lastLoginAt"`
	JoinedVia       string           `json:"joinedVia"`  // line | web: the first way in
	LineSeenAt      *time.Time       `json:"lineSeenAt"` // last sign-in in LINE; nil = never
	WebSeenAt       *time.Time       `json:"webSeenAt"`  // last sign-in on the web app; nil = never
	Sessions        int              `json:"sessions"`   // signed in on this many devices
	OTP             otpState         `json:"otp"`
	Claims          []customerClaim  `json:"claims"`
	Actions         []customerAction `json:"actions"`
	Shops           []customerShop   `json:"shops"` // the shops they are in the team of

	firstEnc, lastEnc, birthEnc []byte
}

type customerShop struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	RoleName string `json:"roleName"`
	// The only Owner Admin: deleting the account leaves the shop without one.
	OnlyOwner bool `json:"onlyOwner"`
}

func (s *Server) customerShops(ctx context.Context, id string) ([]customerShop, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT w.id::text, w.name, r.name,
		       m.role = 'shop_owner' AND NOT EXISTS (SELECT 1 FROM memberships o WHERE o.workspace_id = m.workspace_id AND o.role = 'shop_owner' AND o.user_id <> m.user_id)
		FROM memberships m JOIN workspaces w ON w.id = m.workspace_id JOIN roles r ON r.id = m.role
		WHERE m.user_id = $1 ORDER BY w.name`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[customerShop])
}

func (s *Server) loadCustomer(ctx context.Context, id string) (customerDetail, error) {
	var d customerDetail
	err := s.scanCustomerDetail(s.DB.QueryRow(ctx, `SELECT `+customerCols+`, u.phone_verified_at, u.pdpa_consent_at, u.offers_consent_at, u.province,
		       u.first_name_enc, u.last_name_enc, u.birth_date_enc, u.profile_at, u.line_friend, u.last_login_at,
		       u.joined_via, u.line_seen_at, u.web_seen_at
		FROM users u WHERE u.id = $1`, id), &d)
	if err != nil {
		return d, err
	}
	d.LineID = d.lineIDFull
	if d.Shops, err = s.customerShops(ctx, id); err != nil {
		return d, err
	}
	now := time.Now()
	d.Claims = []customerClaim{}
	err = platform.WithUser(ctx, s.DB, id, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT cl.id::text, cl.workspace_id::text, c.id::text, c.title, w.name, cl.status, COALESCE(cl.code, ''), c.use_mode,
			       cl.created_at, `+expiresSQL+`, cl.redeemed_at, `+limitedSQL+`, COALESCE(b.name, '')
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
				&c.ClaimedAt, &c.ExpiresAt, &c.RedeemedAt, &c.TimedOut, &c.UsedAt)
			if c.Status == "granted" {
				c.State = couponState(c.RedeemedAt, c.ExpiresAt, now)
			}
			c.TimedOut = c.TimedOut && c.State == "expired"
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
	d.Sessions = s.countSessions(ctx, id)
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
		&d.PhoneVerifiedAt, &d.ConsentAt, &d.OffersAt, &d.Province,
		&d.firstEnc, &d.lastEnc, &d.birthEnc, &d.ProfileAt, &d.LineFriend, &d.LastLoginAt,
		&d.JoinedVia, &d.LineSeenAt, &d.WebSeenAt); err != nil {
		return err
	}
	d.FirstName, d.LastName, d.BirthDate = s.decrypt(d.firstEnc), s.decrypt(d.lastEnc), s.decrypt(d.birthEnc)
	if len(c.phoneEnc) > 0 {
		if e164, err := s.Phone.Decrypt(c.phoneEnc); err == nil {
			c.Phone = phone.Mask(e164)
		}
	}
	return nil
}

// otpKeys: every OTP limit kept for the customer's number, and how often
// their LINE account moved to another number today.
func (s *Server) otpKeys(ctx context.Context, userID string, phoneEnc []byte) (keys []string) {
	if len(phoneEnc) > 0 {
		if e164, err := s.Phone.Decrypt(phoneEnc); err == nil {
			hash := s.Phone.Hash(e164)
			keys = append(keys, otpPhoneKey("cd", hash), otpPhoneKey("day", hash))
		}
	}
	var line string
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE(line_user_id, '') FROM users WHERE id = $1`, userID).Scan(&line); err == nil && line != "" {
		keys = append(keys, lineMoveKey+line)
	}
	return keys
}

func (s *Server) otpStateOf(ctx context.Context, userID string, phoneEnc []byte) otpState {
	st := otpState{DailyLimit: otpDailyLimit, ChangeLimit: lineMoveLimit}
	for _, k := range s.otpKeys(ctx, userID, phoneEnc) {
		switch {
		case strings.HasPrefix(k, "otp:cd:"):
			if ttl, err := s.Redis.TTL(ctx, k).Result(); err == nil && ttl > 0 {
				st.CooldownLeft = int(ttl.Seconds())
			}
		case strings.HasPrefix(k, "otp:day:"):
			st.SentToday, _ = s.Redis.Get(ctx, k).Int()
		default:
			st.Changes, _ = s.Redis.Get(ctx, k).Int()
		}
	}
	st.Locked = st.SentToday >= otpDailyLimit || st.Changes >= lineMoveLimit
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
	// birth-date: the corrected date, YYYY-MM-DD
	BirthDate string `json:"birthDate,omitempty"`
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
	keys := s.otpKeys(r.Context(), id, enc)
	if err := s.Redis.Del(r.Context(), keys...).Err(); err != nil {
		s.internal(w, "otp unlock", err)
		return
	}
	s.auditAs(r, "customer_otp_unlock", id, nil)
	s.replyCustomer(w, r, id)
}

// POST /v1/admin/customers/{id}/logout — every session ends (a lost phone,
// a shared computer): they sign in with an OTP again.
func (s *Server) adminCustomerLogout(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.customerExists(w, r, id, true); !ok {
		return
	}
	n := s.countSessions(r.Context(), id)
	if err := s.endSessions(r.Context(), id); err != nil {
		s.internal(w, "end sessions", err)
		return
	}
	s.auditAs(r, "customer_logout", id, map[string]any{"sessions": n})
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
	keys := s.otpKeys(ctx, id, enc)
	if _, err := s.DB.Exec(ctx, `UPDATE users SET phone_hash = NULL, phone_enc = NULL, phone_verified_at = NULL WHERE id = $1`, id); err != nil {
		s.internal(w, "phone reset", err)
		return
	}
	s.Redis.Del(ctx, keys...)
	if err := s.endSessions(ctx, id); err != nil {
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
		if err := s.endSessions(ctx, id); err != nil {
			s.Log.Error("cut sessions", "err", err)
		}
	}
	s.auditAs(r, action, id, map[string]any{"reason": in.Reason})
	s.replyCustomer(w, r, id)
}

// POST /v1/admin/customers/{id}/delete {code, reason} — customers.delete. The
// person's data is wiped; their coupons stay, nameless, so counts add up.
func (s *Server) adminCustomerDelete(w http.ResponseWriter, r *http.Request) {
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
	// The account goes even so (it is theirs to delete); the log keeps which
	// shops are left without an Owner Admin, and Admin sends those a new link.
	shops, err := s.customerShops(ctx, id)
	if err != nil {
		s.internal(w, "customer shops", err)
		return
	}
	ownerless := []string{}
	for _, sh := range shops {
		if sh.OnlyOwner {
			ownerless = append(ownerless, sh.ID)
		}
	}
	keys := s.otpKeys(ctx, id, enc)
	var avatar, lineAvatar string
	_ = s.DB.QueryRow(ctx, `SELECT avatar_url, line_avatar_url FROM users WHERE id = $1`, id).Scan(&avatar, &lineAvatar)
	if _, err := s.DB.Exec(ctx, `UPDATE users SET line_user_id = NULL, email = NULL, display_name = '', picture_url = '', avatar_url = '', line_avatar_url = '',
		phone_hash = NULL, phone_enc = NULL, phone_verified_at = NULL, pdpa_consent_at = NULL, offers_consent_at = NULL,
		province = '', first_name_enc = NULL, last_name_enc = NULL, birth_date_enc = NULL, profile_at = NULL,
		line_friend = NULL, blocked_at = NULL, deleted_at = now() WHERE id = $1`, id); err != nil {
		s.internal(w, "customer delete", err)
		return
	}
	// Their shop stays, without them; what they told us to open it goes.
	if _, err := s.DB.Exec(ctx, `WITH gone AS (DELETE FROM shop_applications WHERE user_id = $1 AND status <> 'approved'),
		member AS (DELETE FROM memberships WHERE user_id = $1),
		site AS (UPDATE site_applications SET contact_name_enc = NULL, phone_enc = NULL, phone_hash = NULL, email_enc = NULL, line_id_enc = NULL,
			invite_hash = NULL WHERE invite_user_id = $1)
		UPDATE shop_applications SET contact_name_enc = NULL WHERE user_id = $1 AND status = 'approved'`, id); err != nil {
		s.internal(w, "customer delete shop", err)
		return
	}
	s.Redis.Del(ctx, keys...)
	s.dropAvatar(ctx, avatar)
	s.dropAvatar(ctx, lineAvatar)
	if err := s.endSessions(ctx, id); err != nil {
		s.Log.Error("cut sessions", "err", err)
	}
	s.auditAs(r, "customer_delete", id, map[string]any{"reason": in.Reason, "ownerlessShops": ownerless})
	s.replyCustomer(w, r, id)
}

// POST /v1/admin/customers/{id}/birth-date {birthDate, code, reason} —
// customers cannot change their birth date themselves once saved; customer
// care corrects a mistake. The history keeps who and why, not the dates.
func (s *Server) adminCustomerBirthDate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in careInput
	if !s.careConfirm(w, r, &in) {
		return
	}
	birth, ok := parseBirth(in.BirthDate, time.Now())
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_birth_date", "วันเกิดไม่ถูกต้อง (ต้องไม่เกินวันนี้ และไม่เกิน 120 ปี)")
		return
	}
	if _, ok := s.customerExists(w, r, id, true); !ok {
		return
	}
	enc, err := s.Phone.Encrypt(birth.Format("2006-01-02"))
	if err != nil {
		s.internal(w, "encrypt birth date", err)
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE users SET birth_date_enc = $2 WHERE id = $1`, id, enc); err != nil {
		s.internal(w, "customer birth date", err)
		return
	}
	s.auditAs(r, "customer_birth_date", id, map[string]any{"reason": in.Reason})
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
		return tx.QueryRow(ctx, `SELECT cl.workspace_id::text, c.title, cl.redeemed_at,
			       COALESCE(CASE WHEN cl.use_started_at IS NULL THEN cl.expires_at ELSE cl.expires_before_use END, c.closes_at)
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
		var branch *string
		err := tx.QueryRow(ctx, `UPDATE claims SET `+clearUseSQL+` FROM `+oldUse+`
			WHERE claims.id = $1 AND claims.workspace_id = $2 AND claims.redeemed_at IS NOT NULL
			RETURNING old.used_branch_id::text`, claimID, wsID).Scan(&branch)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip, method, branch_id, note)
			VALUES ($1, $2, 'unused', $3, $4, 'admin', $5::uuid, $6)`, claimID, wsID, a.Email, clientIP(r), branch, eventNote(in.Reason))
		return err
	})
	if err != nil {
		s.internal(w, "restore", err)
		return
	}
	s.auditAs(r, "customer_claim_restore", id, map[string]any{"reason": in.Reason, "claim": claimID, "coupon": title})
	s.replyCustomer(w, r, id)
}
