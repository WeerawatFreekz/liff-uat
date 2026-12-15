package httpapi

// Confirming a coupon at the counter by scanning (part 3). The customer's
// phone shows a QR that changes every 30 seconds and works once; staff scan it
// in the shop's back office, at a branch they look after. Staff of that
// branch can undo a use within 5 minutes (a wrong customer, a double scan).
// Typing the branch code on the customer's phone (redeem.go) still works.

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const (
	scanPrefix  = "SLX:"           // what the QR says before the code, so other QRs are told apart
	scanLife    = 60 * time.Second // a code works this long, once
	scanRefresh = 30 * time.Second // the phone asks for a new one this often
	undoWindow  = 5 * time.Minute  // staff may undo a use this long after it
	scanKey     = "scan:"          // + hash of the code -> claim|shop|user
	scanLastKey = "scan:last:"     // + claim id -> hash of its newest code
	recentUses  = 20               // the counter's "latest" list
	undoSQL     = `interval '5 minutes'`
)

var scanCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

// ---------------------------------------------------------------------------
// the customer's phone

type scanCode struct {
	State     string     `json:"state"` // ready | used
	Code      string     `json:"code,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	RefreshIn int        `json:"refreshIn,omitempty"` // seconds
}

// POST /v1/me/claims/{campaignId}/scan-code -> a new one-time code for staff
// to scan. The one before stops working.
func (s *Server) myScanCode(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	if !s.allow(ctx, "rl:scancode:"+sess.UserID, 60, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	var claimID, wsID, confirmBy string
	var m myClaim
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT cl.id::text, cl.workspace_id::text, c.confirm_by FROM claims cl JOIN campaigns c ON c.id = cl.campaign_id
			WHERE cl.user_id = $1 AND cl.campaign_id = $2 AND cl.status = 'granted'`,
			sess.UserID, r.PathValue("campaignId")).Scan(&claimID, &wsID, &confirmBy); err != nil {
			return err
		}
		return scanMyClaim(tx.QueryRow(ctx, myClaimSelect+` AND cl.id = $2`, sess.UserID, claimID), &m, time.Now(), langOf(r))
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสิทธิ์นี้")
		return
	}
	if err != nil {
		s.internal(w, "scan code", err)
		return
	}
	switch {
	case m.State == "used":
		writeJSON(w, http.StatusOK, scanCode{State: "used"})
		return
	case m.State == "expired":
		writeExpired(w, m)
		return
	case confirmBy != "both" || m.UseMode != "qr":
		writeErr(w, http.StatusConflict, "no_scan", "คูปองนี้ให้พนักงานกรอกรหัสสาขา")
		return
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		s.internal(w, "scan code", err)
		return
	}
	code := base64.RawURLEncoding.EncodeToString(raw)
	h := hashToken(code)
	old, err := s.Redis.Get(ctx, scanLastKey+claimID).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		s.internal(w, "scan code", err)
		return
	}
	pipe := s.Redis.TxPipeline()
	if old != "" {
		pipe.Del(ctx, scanKey+old)
	}
	pipe.Set(ctx, scanKey+h, claimID+"|"+wsID+"|"+sess.UserID, scanLife)
	pipe.Set(ctx, scanLastKey+claimID, h, scanLife)
	if _, err := pipe.Exec(ctx); err != nil {
		s.internal(w, "scan code", err)
		return
	}
	expires := time.Now().Add(scanLife)
	writeJSON(w, http.StatusOK, scanCode{State: "ready", Code: scanPrefix + code, ExpiresAt: &expires,
		RefreshIn: int(scanRefresh.Seconds())})
}

// GET /v1/me/claims/{campaignId}/scan-code -> {state}: asked every few
// seconds while the QR is on screen, so the phone shows "used" right after
// the scan.
func (s *Server) myScanState(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	if !s.allow(ctx, "rl:scanstate:"+sess.UserID, 400, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	var used bool
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT redeemed_at IS NOT NULL FROM claims WHERE user_id = $1 AND campaign_id = $2 AND status = 'granted'`,
			sess.UserID, r.PathValue("campaignId")).Scan(&used)
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสิทธิ์นี้")
		return
	}
	if err != nil {
		s.internal(w, "scan state", err)
		return
	}
	state := "ready"
	if used {
		state = "used"
	}
	writeJSON(w, http.StatusOK, scanCode{State: state})
}

// ---------------------------------------------------------------------------
// the counter (shop back office)

// seesUse: the member looks after where a coupon was used. branch "" = the
// main branch (coupons not tied to a branch).
func (m shopMember) seesUse(branch string) bool {
	if branch == "" {
		return len(m.Branches) == 0
	}
	return m.sees(branch)
}

type scanResult struct {
	Result    string     `json:"result"`  // ok | used | expired | wrong_branch | other_shop | not_found | no_scan
	Message   string     `json:"message"` // the big line
	Say       string     `json:"say"`     // what staff tell the customer
	Title     string     `json:"title,omitempty"`
	ClaimID   string     `json:"claimId,omitempty"`
	UsedAt    *time.Time `json:"usedAt,omitempty"`
	Branch    string     `json:"branch,omitempty"`    // where it was used
	UndoUntil *time.Time `json:"undoUntil,omitempty"` // ok: staff may undo until then
}

// POST /v1/vendor/shops/{ws}/scan {code, branchId} -> what the scan did.
// branchId: the branch at the counter; "" = the main branch.
func (s *Server) vendorScan(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	ctx := r.Context()
	var in struct {
		Code     string `json:"code"`
		BranchID string `json:"branchId"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !s.allow(ctx, "rl:scan:"+m.who(), 120, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "สแกนบ่อยเกินไป รอสักครู่แล้วลองใหม่")
		return
	}
	if !m.seesUse(in.BranchID) {
		writeErr(w, http.StatusForbidden, "no_permission", "บัญชีนี้ไม่ได้ดูแลสาขานี้")
		return
	}
	var shopBranches int
	if err := s.DB.QueryRow(ctx, `SELECT count(*)::int FROM branches WHERE workspace_id::text = $1`, m.Workspace).Scan(&shopBranches); err != nil {
		s.internal(w, "scan branches", err)
		return
	}
	if in.BranchID == "" && shopBranches > 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "เลือกสาขาที่หน้าร้านก่อนสแกน")
		return
	}

	log := func(res scanResult) {
		result, reason := activity.OK, ""
		if res.Result != "ok" {
			result, reason = activity.Denied, res.Result
		}
		s.shopLog(r, m, "shop.coupon_scan", "claim", res.ClaimID, result, reason, map[string]any{"branch": in.BranchID})
	}
	reply := func(res scanResult) {
		log(res)
		writeJSON(w, http.StatusOK, res)
	}

	code := strings.TrimPrefix(strings.TrimSpace(in.Code), scanPrefix)
	if !scanCodePattern.MatchString(code) {
		reply(scanResult{Result: "not_found", Message: "ไม่ใช่ QR ของคูปอง SLUXPOP",
			Say: "ให้ลูกค้าเปิดคูปองในแอป แล้วกด \"ให้พนักงานกดยืนยันการใช้สิทธิ์\""})
		return
	}
	h := hashToken(code)
	val, err := s.Redis.Get(ctx, scanKey+h).Result()
	if errors.Is(err, redis.Nil) {
		reply(scanResult{Result: "not_found", Message: "QR นี้หมดอายุแล้ว", Say: "ให้ลูกค้ารอ QR ใหม่ (เปลี่ยนทุก 30 วินาที) แล้วสแกนอีกครั้ง"})
		return
	}
	if err != nil {
		s.internal(w, "scan", err)
		return
	}
	parts := strings.Split(val, "|")
	if len(parts) != 3 {
		s.internal(w, "scan", errors.New("bad scan entry"))
		return
	}
	claimID, wsID := parts[0], parts[1]
	if wsID != m.Workspace {
		reply(scanResult{Result: "other_shop", Message: "คูปองนี้ไม่ใช่ของร้านนี้", Say: "คูปองนี้ใช้ที่ร้านนี้ไม่ได้"})
		return
	}

	var res scanResult
	err = platform.WithWorkspace(ctx, s.DB, m.Workspace, func(tx pgx.Tx) error {
		var (
			title, chosen, campaignID, confirmBy, usedBranch string
			redeemedAt                                       *time.Time
			expired                                          bool
		)
		if err := tx.QueryRow(ctx, `
			SELECT c.title, c.id::text, c.confirm_by, COALESCE(cl.branch_id::text, ''), cl.redeemed_at, COALESCE(ub.name, ''),
			       cl.released_at IS NOT NULL OR `+expiresSQL+` <= now()
			FROM claims cl JOIN campaigns c ON c.id = cl.campaign_id LEFT JOIN branches ub ON ub.id = cl.used_branch_id
			WHERE cl.id = $1 AND cl.workspace_id = $2 AND cl.status = 'granted'`, claimID, m.Workspace).
			Scan(&title, &campaignID, &confirmBy, &chosen, &redeemedAt, &usedBranch, &expired); err != nil {
			return err
		}
		res = scanResult{ClaimID: claimID, Title: title}
		switch {
		case redeemedAt != nil:
			res.Result, res.UsedAt, res.Branch = "used", redeemedAt, usedBranch
			res.Message = "คูปองนี้ใช้ไปแล้ว"
			res.Say = "คูปองนี้ถูกใช้ไปแล้ว " + thaiClock(*redeemedAt) + branchSuffix(usedBranch) + " ใช้ซ้ำไม่ได้"
			return nil
		case expired:
			res.Result, res.Message, res.Say = "expired", "คูปองหมดเวลาแล้ว", "คูปองนี้หมดเวลาใช้แล้ว ใช้ไม่ได้"
			return nil
		case confirmBy != "both":
			res.Result, res.Message, res.Say = "no_scan", "คูปองนี้ต้องกรอกรหัสสาขา", "ให้กรอกรหัสสาขาบนมือถือของลูกค้าแทนการสแกน"
			return nil
		}
		rows, err := tx.Query(ctx, `
			SELECT b.id::text, b.name, '',
			       CASE WHEN $3 <> '' THEN b.id::text = $3
			            ELSE EXISTS (SELECT 1 FROM campaign_branches cb WHERE cb.campaign_id = $2 AND cb.branch_id = b.id) END
			FROM branches b WHERE b.workspace_id = $1 ORDER BY b.name`, m.Workspace, campaignID, chosen)
		if err != nil {
			return err
		}
		branches, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (codeBranch, error) {
			var b codeBranch
			return b, row.Scan(&b.id, &b.name, &b.code, &b.usable)
		})
		if err != nil {
			return err
		}
		var usable []string
		here := false
		for _, b := range branches {
			if b.usable {
				usable = append(usable, b.name)
				here = here || b.id == in.BranchID
			}
		}
		if len(usable) > 0 && !here {
			res.Result, res.Message = "wrong_branch", "คูปองนี้ใช้ที่สาขาอื่น"
			res.Say = "คูปองนี้ใช้ได้ที่สาขา" + strings.Join(usable, ", ") + " เท่านั้น"
			return nil
		}
		if paused, err := s.branchPaused(ctx, in.BranchID); err != nil || paused {
			res.Result, res.Message, res.Say = "branch_paused", "สาขานี้ปิดชั่วคราว", "SLUXPOP ปิดสาขานี้ไว้ชั่วคราว ใช้คูปองที่สาขานี้ไม่ได้"
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE claims SET redeemed_at = now(), `+usedAtSQL("NULLIF($3, '')::uuid")+`
			WHERE id = $1 AND workspace_id = $2 AND `+usableSQL, claimID, m.Workspace, in.BranchID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 { // used or out of time a moment ago
			res.Result, res.Message, res.Say = "used", "คูปองนี้ใช้ไปแล้ว", "คูปองนี้ถูกใช้ไปแล้ว ใช้ซ้ำไม่ได้"
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip, method, branch_id)
			VALUES ($1, $2, 'used', $3, $4, $6, NULLIF($5, '')::uuid)`,
			claimID, m.Workspace, m.actor(), clientIP(r), in.BranchID, scanMethod(m)); err != nil {
			return err
		}
		now := time.Now()
		until := now.Add(undoWindow)
		res.Result, res.UsedAt, res.UndoUntil = "ok", &now, &until
		res.Message = "ยืนยันแล้ว"
		res.Say = "ใช้คูปองเรียบร้อย: " + title
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		reply(scanResult{Result: "not_found", Message: "ไม่พบคูปองนี้", Say: "ให้ลูกค้าเปิดคูปองใหม่ แล้วสแกนอีกครั้ง"})
		return
	}
	if err != nil {
		s.internal(w, "scan", err)
		return
	}
	if res.Result == "ok" {
		s.Redis.Del(ctx, scanKey+h) // works once
	}
	reply(res)
}

func branchSuffix(name string) string {
	if name == "" {
		return ""
	}
	return " ที่สาขา" + name
}

// thaiClock: "เมื่อ 14:05" today, else "เมื่อ 3 ม.ค. 14:05", in Thai time.
func thaiClock(t time.Time) string {
	bkk := time.FixedZone("ICT", 7*3600)
	t, now := t.In(bkk), time.Now().In(bkk)
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return "เมื่อ " + t.Format("15:04")
	}
	months := []string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}
	return "เมื่อ " + t.Format("2") + " " + months[t.Month()-1] + " " + t.Format("15:04")
}

type recentUse struct {
	ClaimID    string    `json:"claimId"`
	Title      string    `json:"title"`
	Branch     string    `json:"branch"` // "" = the main branch
	Method     string    `json:"method"` // see migration 0042
	RedeemedAt time.Time `json:"redeemedAt"`
	CanUndo    bool      `json:"canUndo"`
}

// GET /v1/vendor/shops/{ws}/recent -> the latest uses at the branches the
// member looks after, newest first.
func (s *Server) vendorRecent(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	ctx := r.Context()
	out := []recentUse{}
	err := platform.WithWorkspace(ctx, s.DB, m.Workspace, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT cl.id::text, c.title, COALESCE(cl.used_branch_id::text, ''), COALESCE(b.name, ''),
			       COALESCE((SELECT e.method FROM redemption_events e WHERE e.claim_id = cl.id AND e.action = 'used' ORDER BY e.id DESC LIMIT 1), ''),
			       cl.redeemed_at, cl.redeemed_at > now() - `+undoSQL+`
			FROM claims cl JOIN campaigns c ON c.id = cl.campaign_id LEFT JOIN branches b ON b.id = cl.used_branch_id
			WHERE cl.workspace_id = $1 AND cl.redeemed_at > now() - interval '1 day'
			ORDER BY cl.redeemed_at DESC LIMIT 200`, m.Workspace)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() && len(out) < recentUses {
			var u recentUse
			var branchID string
			if err := rows.Scan(&u.ClaimID, &u.Title, &branchID, &u.Branch, &u.Method, &u.RedeemedAt, &u.CanUndo); err != nil {
				return err
			}
			if m.seesUse(branchID) {
				out = append(out, u)
			}
		}
		return rows.Err()
	})
	if err != nil {
		s.internal(w, "recent uses", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"uses": out, "undoMinutes": int(undoWindow.Minutes())})
}

// POST /v1/vendor/shops/{ws}/uses/{claim}/undo -> back to unused, within 5
// minutes of the use, by staff who look after the branch it was used at.
func (s *Server) vendorUndoUse(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	ctx := r.Context()
	claimID := r.PathValue("claim")
	var problem, msg, branch string
	err := platform.WithWorkspace(ctx, s.DB, m.Workspace, func(tx pgx.Tx) error {
		var recent bool
		var used *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(used_branch_id::text, ''), redeemed_at, COALESCE(redeemed_at > now() - `+undoSQL+`, false)
			FROM claims WHERE id = $1 AND workspace_id = $2 AND status = 'granted' FOR UPDATE`, claimID, m.Workspace).
			Scan(&branch, &used, &recent); err != nil {
			return err
		}
		switch {
		case used == nil:
			problem, msg = "not_used", "คูปองนี้ยังไม่ได้ใช้"
			return nil
		case !m.seesUse(branch):
			problem, msg = "no_permission", "บัญชีนี้ไม่ได้ดูแลสาขาที่ใช้คูปองนี้"
			return nil
		case !recent:
			problem, msg = "too_late", "เกิน 5 นาทีแล้ว ยกเลิกเองไม่ได้ ติดต่อทีมงาน SLUXPOP"
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE claims SET redeemed_at = NULL, used_branch_id = NULL, used_province = '' WHERE id = $1`, claimID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip, method, branch_id, note)
			VALUES ($1, $2, 'unused', $3, $4, 'shop', NULLIF($5, '')::uuid, 'ยกเลิกภายใน 5 นาทีที่หน้าร้าน')`,
			claimID, m.Workspace, m.actor(), clientIP(r), branch)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้")
		return
	}
	if err != nil {
		s.internal(w, "undo use", err)
		return
	}
	if problem != "" {
		s.shopLog(r, m, "shop.coupon_undo", "claim", claimID, activity.Denied, problem, nil)
		status := http.StatusConflict
		if problem == "no_permission" {
			status = http.StatusForbidden
		}
		writeErr(w, status, problem, msg)
		return
	}
	s.shopLog(r, m, "shop.coupon_undo", "claim", claimID, activity.OK, "", map[string]any{"branch": branch})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
