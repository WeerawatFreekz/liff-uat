package httpapi

// Redeem in our own system. The customer shows the coupon; staff type the
// shop's code on the customer's phone, and the coupon is stamped "used".
// An admin can check every coupon and switch it back to unused (or mark it
// used); each change is kept in redemption_events.

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

// expiresSQL: the deadline set when it was claimed, or the campaign's closing
// time when the campaign set no limit.
const expiresSQL = `COALESCE(cl.expires_at, c.closes_at)`

// limitedSQL: it has a deadline of its own, so past it "time ran out" is what
// happened. usableSQL: an UPDATE of claims that uses one must not take a
// coupon out of time, whose seat may be someone else's by now.
const (
	limitedSQL = `cl.expires_at IS NOT NULL`
	usableSQL  = `redeemed_at IS NULL AND released_at IS NULL AND (expires_at IS NULL OR expires_at > now())
		AND (auto_used_at IS NULL OR auto_used_at > now())`
	// redeemedSQL: when it was used. A coupon whose time ended as "used"
	// (use_timer.go) is used from that moment, before the worker stamps it.
	redeemedSQL = `COALESCE(cl.redeemed_at, CASE WHEN cl.released_at IS NULL AND cl.auto_used_at <= now() THEN cl.auto_used_at END)`
	// clearUseSQL: back to unused, and its time may be started again.
	clearUseSQL = `redeemed_at = NULL, used_branch_id = NULL, used_province = '', use_started_at = NULL, auto_used_at = NULL,
		expires_at = CASE WHEN claims.use_started_at IS NULL THEN claims.expires_at ELSE claims.expires_before_use END,
		expires_before_use = NULL, seat_kept = false`
)

func writeExpired(w http.ResponseWriter, m myClaim) {
	msg := "สิทธิ์นี้หมดอายุแล้ว"
	if m.TimedOut {
		msg = "หมดเวลาใช้สิทธิ์นี้แล้ว"
	}
	writeErr(w, http.StatusConflict, "expired", msg)
}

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
	TitleThai   string     `json:"titleThai,omitempty"` // when Title is a translation: staff read it
	ImageURL    string     `json:"imageUrl"`
	ShopName    string     `json:"shopName"`
	ShopThai    string     `json:"shopThai,omitempty"` // like TitleThai
	QueueNo     int64      `json:"queueNo"`
	Code        string     `json:"code"`        // shown as QR / barcode / text
	CodeMode    string     `json:"codeMode"`    // random | shared | import
	CodeDisplay string     `json:"codeDisplay"` // all | qr | barcode | text
	ClaimedAt   time.Time  `json:"claimedAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	RedeemedAt  *time.Time `json:"redeemedAt"`
	State       string     `json:"state"` // ready | used | expired
	// expired because it was not used in time after claiming. The code is left
	// out then: it may be another person's.
	TimedOut bool `json:"timedOut,omitempty"`
	Limited  bool `json:"limited,omitempty"` // has a deadline of its own
	// Where it can be used: the branch chosen, else the coupon's branches, else
	// its provinces; empty = everywhere.
	Places []string `json:"places"`
	// Claimed for one branch: the queue number counts every branch, so it is not shown.
	ByBranch bool `json:"byBranch"`
	// How it is used: qr (at the shop) | link (website) | app (the shop's app).
	// UseURL has the customer's code in it; see use_link.go.
	UseMode string `json:"useMode"`
	UseURL  string `json:"useUrl,omitempty"`
	// The shop set no confirm code (none for the shop, no branches): staff
	// confirm with a tap, no code asked.
	NoCode bool `json:"noCode,omitempty"`
	// Staff may scan a QR on the phone (counterscan.go) besides typing the code.
	Scan bool `json:"scan,omitempty"`
	// The time that starts with "use this coupon" (use_timer.go). 0 = none.
	// Until it is started the code is left out.
	useTimer
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	AutoUsedAt *time.Time `json:"autoUsedAt,omitempty"` // used by itself then; nil = it expires at ExpiresAt
}

const myClaimSelect = `
	SELECT c.id::text, c.title, c.image_url, ` + couponI18n + `, w.name, w.i18n, cl.queue_no, cl.code, c.code_mode, c.code_display, cl.created_at, ` + expiresSQL + `, ` + redeemedSQL + `, ` + limitedSQL + `,
	       (SELECT COALESCE(json_agg(json_build_object('name', b.name, 'i18n', b.i18n) ORDER BY b.name), '[]') FROM branches b
	        WHERE b.id = cl.branch_id OR cl.branch_id IS NULL
	          AND b.id IN (SELECT cb.branch_id FROM campaign_branches cb WHERE cb.campaign_id = c.id)),
	       c.provinces,
	       cl.branch_id IS NOT NULL,
	       c.use_mode, c.use_url,
	       w.redeem_code = '' AND NOT EXISTS (SELECT 1 FROM branches b2 WHERE b2.workspace_id = w.id),
	       c.confirm_by = 'both' AND c.use_mode = 'qr',
	       COALESCE(c.timer_minutes, 0), c.timer_end, cl.use_started_at, cl.auto_used_at
	FROM claims cl
	JOIN campaigns c ON c.id = cl.campaign_id
	JOIN workspaces w ON w.id = cl.workspace_id
	WHERE cl.user_id = $1 AND cl.status = 'granted'`

func scanMyClaim(row pgx.Row, m *myClaim, now time.Time, lang string) error {
	var tr, shop translations
	var branches []campaignBranch
	*m = myClaim{}
	if err := row.Scan(&m.CampaignID, &m.Title, &m.ImageURL, &tr, &m.ShopName, &shop, &m.QueueNo, &m.Code, &m.CodeMode, &m.CodeDisplay,
		&m.ClaimedAt, &m.ExpiresAt, &m.RedeemedAt, &m.Limited, &branches, &m.Places, &m.ByBranch, &m.UseMode, &m.UseURL, &m.NoCode, &m.Scan,
		&m.TimerMinutes, &m.TimerEnd, &m.StartedAt, &m.AutoUsedAt); err != nil {
		return err
	}
	if title := tr.title(lang, m.Title); title != m.Title {
		m.Title, m.TitleThai = title, m.Title
	}
	if name := shop.title(lang, m.ShopName); name != m.ShopName {
		m.ShopName, m.ShopThai = name, m.ShopName
	}
	m.ImageURL = tr.image(lang, m.ImageURL)
	if len(branches) > 0 {
		m.Places = make([]string, len(branches))
		for i, b := range branches {
			m.Places[i] = branchLabel(lang, b.I18n.title(lang, b.Name))
		}
	}
	m.State = couponState(m.RedeemedAt, m.ExpiresAt, now)
	if m.TimedOut = m.Limited && m.State == "expired"; m.TimedOut {
		m.Code = ""
	}
	if m.State == "ready" && m.TimerMinutes > 0 && m.StartedAt == nil {
		m.Code = "" // shown once the time runs
	}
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
			if err := scanMyClaim(rows, &m, now, langOf(r)); err != nil {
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
	s.fillUse(ctx, out)
	writeJSON(w, http.StatusOK, out)
}

// GET /v1/me/claims/{campaignId}/details — the coupon's text, for its page in
// the wallet. Apart from the list: one text can be 30,000 characters.
func (s *Server) claimDetails(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	var out struct {
		Description string `json:"description"`
		Conditions  string `json:"conditions"`
	}
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(c.i18n->$3::text->>'description', ''), c.description),
			COALESCE(NULLIF(c.i18n->$3::text->>'conditions', ''), c.conditions) FROM claims cl JOIN campaigns c ON c.id = cl.campaign_id
			WHERE cl.user_id = $1 AND cl.campaign_id = $2 AND cl.status = 'granted'`,
			sess.UserID, r.PathValue("campaignId"), langOf(r)).Scan(&out.Description, &out.Conditions)
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสิทธิ์นี้")
		return
	}
	if err != nil {
		s.internal(w, "claim details", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// usedAtSQL: the columns of a coupon stamped used at a branch (arg, a uuid or
// NULL). Without one, a coupon that works in a single province is used there.
func usedAtSQL(arg string) string {
	return `used_branch_id = ` + arg + `, used_province = COALESCE(
		(SELECT p.province FROM branches b JOIN places p ON p.id = b.place_id WHERE b.id = ` + arg + `),
		(SELECT c.provinces[1] FROM campaigns c WHERE c.id = claims.campaign_id AND cardinality(c.provinces) = 1), '')`
}

// POST /v1/me/claims/{campaignId}/redeem {"code": "..."} — staff confirm on
// the customer's phone. A shop with no code at all: no code needed. The code is the branch's, which says where, or the
// shop's for coupons that are not tied to branches. Once used it cannot be undone here (only by an admin).
func (s *Server) redeemClaim(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		Code     string `json:"code"`
		Province string `json:"province"` // sent by pages opened before branches had codes; not used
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
		chosen                  string // branch chosen when claiming
		m                       myClaim
	)
	now := time.Now()
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			SELECT cl.id::text, cl.workspace_id::text, w.redeem_code, COALESCE(cl.branch_id::text, '')
			FROM claims cl JOIN workspaces w ON w.id = cl.workspace_id
			WHERE cl.user_id = $1 AND cl.campaign_id = $2 AND cl.status = 'granted'`,
			sess.UserID, r.PathValue("campaignId"))
		if err := row.Scan(&claimID, &wsID, &shopCode, &chosen); err != nil {
			return err
		}
		return scanMyClaim(tx.QueryRow(ctx, myClaimSelect+` AND cl.id = $2`, sess.UserID, claimID), &m, now, langOf(r))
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
		writeExpired(w, m)
		return
	}
	rows, err := s.DB.Query(ctx, `
		SELECT b.id::text, b.name, b.redeem_code,
		       CASE WHEN $3 <> '' THEN b.id::text = $3
		            ELSE EXISTS (SELECT 1 FROM campaign_branches cb WHERE cb.campaign_id = $2 AND cb.branch_id = b.id) END
		FROM branches b WHERE b.workspace_id = $1 ORDER BY b.name`, wsID, m.CampaignID, chosen)
	if err != nil {
		s.internal(w, "load branches", err)
		return
	}
	branches, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (codeBranch, error) {
		var b codeBranch
		err := r.Scan(&b.id, &b.name, &b.code, &b.usable)
		return b, err
	})
	if err != nil {
		s.internal(w, "load branches", err)
		return
	}
	code := strings.TrimSpace(in.Code)
	branch, problem, msg := whereUsed(code, shopCode, branches)
	if problem == "" {
		if paused, err := s.branchPaused(ctx, branch); err != nil {
			s.internal(w, "branch paused", err)
			return
		} else if paused {
			problem, msg = "branch_paused", branchPausedText
		}
	}
	if problem == "wrong_code" || problem == "wrong_branch" || problem == "branch_paused" {
		s.countMiss(ctx, wsID, problem)
	}
	if problem != "" {
		status := http.StatusBadRequest
		if problem == "no_code" || problem == "branch_paused" {
			status = http.StatusConflict
		}
		writeErr(w, status, problem, msg)
		return
	}

	err = platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE claims SET redeemed_at = now(), `+usedAtSQL("NULLIF($3, '')::uuid")+`
			WHERE id = $1 AND workspace_id = $2 AND `+usableSQL, claimID, wsID, branch)
		if err != nil || tag.RowsAffected() == 0 {
			return err // 0 rows: a second tap at the same moment already stamped it
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip, method, branch_id)
			VALUES ($1, $2, 'used', 'customer', $3, $4, NULLIF($5, '')::uuid)`,
			claimID, wsID, clientIP(r), codeMethod(branch, code, shopCode), branch)
		return err
	})
	if err != nil {
		s.internal(w, "redeem", err)
		return
	}
	err = platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		return scanMyClaim(tx.QueryRow(ctx, myClaimSelect+` AND cl.id = $2`, sess.UserID, claimID), &m, time.Now(), langOf(r))
	})
	if err != nil {
		s.internal(w, "reload coupon", err)
		return
	}
	if m.State != "used" { // its time ran out between the check and the stamp
		writeExpired(w, m)
		return
	}
	ms := []myClaim{m}
	s.fillUse(ctx, ms)
	writeJSON(w, http.StatusOK, ms[0])
}

// codeMethod: which code confirmed it, as kept in redemption_events.method.
func codeMethod(branch, code, shopCode string) string {
	switch {
	case branch != "":
		return "branch_code"
	case shopCode != "" && code == shopCode:
		return "shop_code"
	}
	return "tap"
}

// maxEventNote: the most kept of an admin's reason, in letters.
const maxEventNote = 300

func eventNote(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxEventNote {
		s = string(r[:maxEventNote])
	}
	return s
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

// PATCH /v1/admin/workspaces/{ws} {"redeemCode": "...", "i18n": {...}} — either or both
func (s *Server) adminUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RedeemCode *string      `json:"redeemCode"`
		I18n       translations `json:"i18n"`         // its name, and introduction (shoplinks.go); nil = unchanged
		ClaimCap   *int         `json:"claimCap"`     // trial cap: a new cap; nil = unchanged
		NoCap      bool         `json:"noCap"`        // lift the trial cap and its end: the shop has a package
		TrialLast  *string      `json:"trialLastDay"` // the last free day, 2027-02-04; nil = unchanged
		Offered    bool         `json:"trialOffered"` // the shop was sent its package offer
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.ClaimCap != nil && (*in.ClaimCap < 0 || *in.ClaimCap > 1_000_000 || in.NoCap) {
		writeErr(w, http.StatusBadRequest, "bad_request", "เพดานสิทธิ์ต้องเป็น 0 ถึง 1,000,000")
		return
	}
	if in.RedeemCode == nil && in.I18n == nil && in.ClaimCap == nil && !in.NoCap && in.TrialLast == nil && !in.Offered {
		writeErr(w, http.StatusBadRequest, "bad_request", "ไม่มีข้อมูลที่จะแก้")
		return
	}
	var ends *time.Time
	if in.TrialLast != nil {
		day, err := time.ParseInLocation("2006-01-02", *in.TrialLast, shopClock)
		if err != nil || in.NoCap || day.Before(dayOf(time.Now())) || day.After(time.Now().AddDate(1, 0, 0)) {
			writeErr(w, http.StatusBadRequest, "bad_request", "วันสุดท้ายต้องเป็นวันนี้ถึง 1 ปีข้างหน้า")
			return
		}
		day = day.AddDate(0, 0, 1)
		ends = &day
	}
	if msg := s.cleanI18n(in.I18n, maxI18nTitle, maxAboutI18n); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	code := "" // unchanged
	if in.RedeemCode != nil {
		code = strings.TrimSpace(*in.RedeemCode)
	}
	if in.RedeemCode != nil && !validRedeemCode(code) {
		writeErr(w, http.StatusBadRequest, "bad_request", "รหัสต้องยาว 4–32 ตัว และไม่มีช่องว่าง")
		return
	}
	ctx := r.Context()
	wsID := r.PathValue("ws")
	var ws adminWorkspace
	var taken bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM branches WHERE workspace_id::text = $1 AND redeem_code = $2)`,
		wsID, code).Scan(&taken); err != nil {
		s.internal(w, "check branch codes", err)
		return
	}
	if taken {
		writeErr(w, http.StatusConflict, "exists", "รหัสนี้เป็นรหัสของสาขาอยู่แล้ว ใช้รหัสอื่น")
		return
	}
	err := scanAdminWorkspace(s.DB.QueryRow(ctx, `
		UPDATE workspaces SET redeem_code = COALESCE(NULLIF($2, ''), redeem_code), i18n = COALESCE($3::jsonb, i18n),
		       claim_cap = CASE WHEN $5 THEN NULL ELSE COALESCE($4, claim_cap) END,
		       trial_ends_at = CASE WHEN $5 THEN NULL ELSE COALESCE($6, trial_ends_at) END,
		       trial_offered_at = CASE WHEN $7 THEN now() ELSE trial_offered_at END
		WHERE id = $1
		RETURNING `+adminWorkspaceCols, wsID, code, in.I18n, in.ClaimCap, in.NoCap, ends, in.Offered), &ws)
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านนี้")
		return
	}
	if err != nil {
		s.internal(w, "update workspace", err)
		return
	}
	if in.RedeemCode != nil {
		s.auditAs(r, "redeem_code_change", wsID, nil) // the code itself stays out of the log
	}
	if in.ClaimCap != nil || in.NoCap {
		s.auditAs(r, "claim_cap_change", wsID, map[string]any{"claimCap": ws.ClaimCap})
	}
	if in.TrialLast != nil {
		s.auditAs(r, "trial_last_day", wsID, map[string]any{"lastDay": *in.TrialLast})
	}
	if in.Offered {
		s.auditAs(r, "trial_offered", wsID, nil)
	}
	if in.ClaimCap != nil || in.NoCap || in.TrialLast != nil { // its coupons may be back, or gone
		s.home.forget()
		s.search.forget()
	}
	if in.I18n != nil {
		s.home.forget()
		s.search.forget()
		s.auditAs(r, "workspace_i18n", wsID, nil)
	}
	writeJSON(w, http.StatusOK, ws)
}

// POST /v1/admin/workspaces/{ws}/claims/{claim}/redeem {"used": false}
func (s *Server) adminSetRedeemed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Used *bool  `json:"used"`
		Note string `json:"note"` // why; kept with the event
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
	set := clearUseSQL
	cond := "claims.redeemed_at IS NOT NULL"
	if *in.Used {
		action, set, cond = "used", "redeemed_at = now(), "+usedAtSQL("claims.branch_id"), "claims.redeemed_at IS NULL AND claims.released_at IS NULL"
	}

	var c adminClaim
	changed := false
	err := platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		var branch *string
		err := tx.QueryRow(ctx, `UPDATE claims SET `+set+` FROM `+oldUse+`
			WHERE claims.id = $1 AND claims.workspace_id = $2 AND claims.status = 'granted' AND `+cond+`
			RETURNING COALESCE(claims.used_branch_id, old.used_branch_id)::text`, claimID, wsID).Scan(&branch)
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		} else if err == nil {
			changed = true
			if _, err := tx.Exec(ctx, `
				INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip, method, branch_id, note)
				VALUES ($1, $2, $3, $4, $5, 'admin', $6::uuid, $7)`, claimID, wsID, action, actor, clientIP(r), branch, eventNote(in.Note)); err != nil {
				return err
			}
		}
		if err != nil {
			return err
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
	if *in.Used && !changed && c.RedeemedAt == nil {
		writeErr(w, http.StatusConflict, "released", "หมดเวลาใช้แล้ว และสิทธิ์ถูกคืนเข้าคูปองไปแล้ว ทำเครื่องหมายว่าใช้ไม่ได้")
		return
	}
	if changed {
		s.auditAs(r, "claim_mark_"+action, claimID, nil)
	}
	writeJSON(w, http.StatusOK, c)
}

// oldUse: joined into an UPDATE of claims ($1 = claim id) so RETURNING can
// give the branch it had been used at before the change.
const oldUse = `(SELECT used_branch_id FROM claims WHERE id = $1) old`

type redemptionEvent struct {
	Action    string    `json:"action"` // used | unused | started (use_timer.go)
	Actor     string    `json:"actor"`
	Method    string    `json:"method"` // see migration 0042; "" = not known
	Branch    string    `json:"branch"` // its name; "" = none
	Note      string    `json:"note"`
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
			SELECT e.action, e.actor, e.method, COALESCE(b.name, ''), e.note, e.ip, e.created_at
			FROM redemption_events e LEFT JOIN branches b ON b.id = e.branch_id
			WHERE e.claim_id = $1 AND e.workspace_id = $2 ORDER BY e.id DESC LIMIT 100`, claimID, wsID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (redemptionEvent, error) {
			var e redemptionEvent
			return e, row.Scan(&e.Action, &e.Actor, &e.Method, &e.Branch, &e.Note, &e.IP, &e.CreatedAt)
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
