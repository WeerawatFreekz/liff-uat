package httpapi

// Helping a shop (part 5). An Admin can change a branch code at once, close a
// branch for a while, or act as the shop in its back office as Owner Admin or
// Branch. The shop sees each of these on its notices page, and every action
// taken while acting is logged as the Admin, on behalf of the shop role.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
)

const (
	actTTL        = 30 * time.Minute
	actKey        = "act:"
	actHeader     = "X-Act-As" // the pass, sent by the shop site while an Admin acts as the shop
	maxActActions = 200
	actBlocked    = "ตอนเข้าแทนร้านทำรายการนี้ไม่ได้ ทำจากหน้า Admin แทน"
)

// actPass: an Admin acting as a shop. Kept in Redis under the pass's hash
// until EndsAt; the record in act_sessions stays for the shop to see.
type actPass struct {
	ID         string    `json:"id"`
	Workspace  string    `json:"ws"`
	AdminID    string    `json:"adminId"`
	AdminEmail string    `json:"admin"`
	Role       string    `json:"role"`
	Branch     string    `json:"branch"` // Branch role: the branch; "" = the main branch
	Reason     string    `json:"reason"`
	EndsAt     time.Time `json:"endsAt"`
}

// actor: who did it, as written in redemption_events.actor.
func (m shopMember) actor() string {
	if m.Act != nil {
		return "admin:" + m.Act.AdminEmail
	}
	return "shop:" + m.UserID
}

// who: a key for rate limits.
func (m shopMember) who() string {
	if m.Act != nil {
		return "act:" + m.Act.ID
	}
	return m.UserID
}

func (s *Server) loadAct(ctx context.Context, token string) (*actPass, error) {
	raw, err := s.Redis.Get(ctx, actKey+hashToken(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p actPass
	if err := json.Unmarshal(raw, &p); err != nil || time.Now().After(p.EndsAt) {
		return nil, nil
	}
	return &p, nil
}

// actMember is the shop role the Admin acts as.
func (s *Server) actMember(ctx context.Context, p *actPass) (shopMember, error) {
	m := shopMember{Workspace: p.Workspace, Role: p.Role, Act: p}
	var stored []string
	if err := s.DB.QueryRow(ctx, `SELECT name, permissions FROM roles WHERE id = $1 AND door = 'shop'`, p.Role).Scan(&m.RoleName, &stored); err != nil {
		return m, err
	}
	m.Perms = perm.ForShopRole(p.Role, stored)
	if !m.Perms.Has(perm.ShopAllBranches) {
		m.Branches = []string{}
		if p.Branch != "" {
			m.Branches = []string{p.Branch}
		}
	}
	return m, nil
}

// actCan is shopCan for an Admin acting as the shop.
func (s *Server) actCan(p perm.Perm, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pass, err := s.loadAct(r.Context(), r.Header.Get(actHeader))
		if err != nil {
			s.internal(w, "act pass", err)
			return
		}
		if pass == nil {
			writeErr(w, http.StatusUnauthorized, "act_ended", "หมดเวลาเข้าแทนร้านแล้ว เริ่มใหม่จากหน้า Admin")
			return
		}
		m, err := s.actMember(r.Context(), pass)
		if err != nil {
			s.internal(w, "act member", err)
			return
		}
		if pass.Workspace != r.PathValue("ws") || !m.Perms.Has(p) {
			s.shopLog(r, m, "shop.permission_denied", "route", r.Pattern, activity.Denied, string(p), nil)
			writeErr(w, http.StatusForbidden, "no_permission", "Role ที่เข้าแทนอยู่ไม่มีสิทธิ์ทำรายการนี้")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), memberKey{}, m)))
	}
}

// notActing refuses a route that an Admin acting as the shop may not use.
func notActing(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(actHeader) != "" {
			writeErr(w, http.StatusForbidden, "act_blocked", actBlocked)
			return
		}
		next(w, r)
	}
}

// noteAct adds an action to the record of the Admin's visit.
func (s *Server) noteAct(ctx context.Context, p *actPass, action string) {
	if _, err := s.DB.Exec(context.WithoutCancel(ctx), `UPDATE act_sessions SET actions = actions || $2::text
		WHERE id = $1 AND cardinality(actions) < $3`, p.ID, action, maxActActions); err != nil {
		s.Log.ErrorContext(ctx, "act action", "err", err)
	}
}

// notice tells a shop what SLUXPOP did. branch "" = not about one branch.
func (s *Server) notice(ctx context.Context, ws, kind, branch, title, body, admin string) {
	if _, err := s.DB.Exec(context.WithoutCancel(ctx), `INSERT INTO shop_notices (workspace_id, kind, branch_id, title, body, by_admin)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6)`, ws, kind, branch, title, body, admin); err != nil {
		s.Log.ErrorContext(ctx, "shop notice", "err", err, "kind", kind)
	}
}

// ---------------------------------------------------------------------------
// Admin

// POST /v1/admin/workspaces/{ws}/act-as {"role", "branchId", "reason"} ->
// a pass for the shop site, good for 30 minutes.
func (s *Server) adminActAs(w http.ResponseWriter, r *http.Request) {
	a := adminFrom(r)
	ws := r.PathValue("ws")
	var in struct {
		Role     string `json:"role"`
		BranchID string `json:"branchId"`
		Reason   string `json:"reason"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Reason = strings.Join(strings.Fields(in.Reason), " ")
	if n := utf8.RuneCountInString(in.Reason); n < 3 || n > 300 {
		writeErr(w, http.StatusBadRequest, "bad_request", "ใส่เหตุผลหรือเลขเรื่อง 3–300 ตัวอักษร")
		return
	}
	if a.ID == "" {
		writeErr(w, http.StatusForbidden, "no_permission", "เข้าแทนร้านต้องเข้าระบบเป็นคน ไม่ใช่ token")
		return
	}
	ctx := r.Context()
	var shopName string
	var branches int
	if err := s.DB.QueryRow(ctx, `SELECT name, (SELECT count(*)::int FROM branches WHERE workspace_id = w.id) FROM workspaces w WHERE id::text = $1`,
		ws).Scan(&shopName, &branches); err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านนี้")
		return
	}
	branchName := "สาขาหลัก"
	switch in.Role {
	case perm.ShopOwner:
		in.BranchID = ""
		branchName = ""
	case perm.ShopBranch:
		if in.BranchID == "" && branches > 0 {
			writeErr(w, http.StatusBadRequest, "bad_request", "เลือกสาขาที่จะเข้าแทนในฐานะ Branch")
			return
		}
		if in.BranchID != "" {
			if err := s.DB.QueryRow(ctx, `SELECT name FROM branches WHERE id::text = $1 AND workspace_id::text = $2`, in.BranchID, ws).Scan(&branchName); err != nil {
				writeErr(w, http.StatusBadRequest, "bad_request", "ไม่พบสาขานี้ในร้านนี้")
				return
			}
		}
	default:
		writeErr(w, http.StatusBadRequest, "bad_request", "เลือก Owner Admin หรือ Branch")
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		s.internal(w, "act token", err)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	p := actPass{Workspace: ws, AdminID: a.ID, AdminEmail: a.Email, Role: in.Role, Branch: in.BranchID, Reason: in.Reason,
		EndsAt: time.Now().Add(actTTL).Truncate(time.Second)}
	if err := s.DB.QueryRow(ctx, `INSERT INTO act_sessions (workspace_id, admin_id, admin_email, role, branch_id, reason, ends_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6, $7) RETURNING id::text`,
		ws, a.ID, a.Email, in.Role, in.BranchID, in.Reason, p.EndsAt).Scan(&p.ID); err != nil {
		s.internal(w, "act session", err)
		return
	}
	val, _ := json.Marshal(p)
	if err := s.Redis.Set(ctx, actKey+hashToken(token), val, actTTL).Err(); err != nil {
		s.internal(w, "act pass", err)
		return
	}
	as := roleLabel(in.Role)
	if branchName != "" {
		as += " สาขา" + strings.TrimPrefix(branchName, "สาขา")
	}
	s.notice(ctx, ws, "act_start", in.BranchID, "ทีมงาน SLUXPOP เข้าหลังบ้านร้านในฐานะ "+as, "เหตุผล: "+in.Reason, a.Email)
	s.auditAs(r, "shop_act_start", ws, map[string]any{"role": in.Role, "branch": in.BranchID, "reason": in.Reason, "act": p.ID})
	writeJSON(w, http.StatusOK, map[string]any{"link": s.VendorURL + "/#/act/" + token, "endsAt": p.EndsAt})
}

func roleLabel(role string) string {
	if role == perm.ShopOwner {
		return "Owner Admin"
	}
	return "Branch"
}

// The reasons an Admin may give for changing a branch code at once.
var codeResetReasons = map[string]string{
	"leaked":     "รหัสหลุด ลูกค้ารู้รหัส",
	"staff_left": "พนักงานที่รู้รหัสลาออก",
	"shop_asked": "ร้านขอให้เปลี่ยน",
	"other":      "อื่นๆ",
}

// Letters that are hard to mix up when read aloud or typed.
const codeLetters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func newBranchCode() (string, error) {
	b := make([]byte, 6)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeLetters))))
		if err != nil {
			return "", err
		}
		b[i] = codeLetters[n.Int64()]
	}
	return string(b), nil
}

// POST /v1/admin/workspaces/{ws}/branches/{id}/reset-code {"reason", "note"}
// -> a new random code, working at once; the old one stops.
func (s *Server) adminResetBranchCode(w http.ResponseWriter, r *http.Request) {
	ws, id := r.PathValue("ws"), r.PathValue("id")
	var in struct {
		Reason string `json:"reason"`
		Note   string `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	label, ok := codeResetReasons[in.Reason]
	in.Note = strings.Join(strings.Fields(in.Note), " ")
	switch {
	case !ok:
		writeErr(w, http.StatusBadRequest, "bad_request", "เลือกเหตุผล")
		return
	case utf8.RuneCountInString(in.Note) > 300, in.Reason == "other" && utf8.RuneCountInString(in.Note) < 3:
		writeErr(w, http.StatusBadRequest, "bad_request", "อธิบายเหตุผล 3–300 ตัวอักษร")
		return
	}
	ctx := r.Context()
	var code, name string
	var err error
	for range 5 { // a clash with another branch's code is rare; try again
		if code, err = newBranchCode(); err != nil {
			break
		}
		err = platform.WithWorkspace(ctx, s.DB, ws, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `UPDATE branches SET redeem_code = $3 WHERE id::text = $1 AND workspace_id::text = $2
				AND $3 <> (SELECT redeem_code FROM workspaces WHERE id::text = $2) RETURNING name`, id, ws, code).Scan(&name)
		})
		if !isUniqueViolation(err) {
			break
		}
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสาขานี้")
		return
	case err != nil:
		s.internal(w, "reset branch code", err)
		return
	}
	why := label
	if in.Note != "" {
		why += ": " + in.Note
	}
	s.notice(ctx, ws, "code_reset", id, "เปลี่ยนรหัสยืนยันของ"+name+"แล้ว",
		"รหัสเดิมใช้ไม่ได้แล้ว Owner Admin ดูรหัสใหม่ได้ที่หน้าสาขาในหลังบ้านร้าน แล้วแจ้งพนักงานของสาขา · เหตุผล: "+why, adminFrom(r).Email)
	s.auditAs(r, "branch_code_reset", id, map[string]any{"reason": in.Reason, "note": in.Note}) // the code stays out of the log
	writeJSON(w, http.StatusOK, map[string]string{"redeemCode": code})
}

// POST /v1/admin/workspaces/{ws}/branches/{id}/pause {"paused", "note"}:
// close a branch for a while (no claims for it, no use there) or open it again.
func (s *Server) adminPauseBranch(w http.ResponseWriter, r *http.Request) {
	ws, id := r.PathValue("ws"), r.PathValue("id")
	var in struct {
		Paused bool   `json:"paused"`
		Note   string `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Note = strings.Join(strings.Fields(in.Note), " ")
	if n := utf8.RuneCountInString(in.Note); in.Paused && (n < 3 || n > 300) {
		writeErr(w, http.StatusBadRequest, "bad_request", "ใส่เหตุผลที่ปิดสาขา 3–300 ตัวอักษร เช่น ปิดปรับปรุงถึงวันที่ 20")
		return
	}
	ctx := r.Context()
	var name string
	err := platform.WithWorkspace(ctx, s.DB, ws, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE branches SET paused_at = CASE WHEN $3 THEN COALESCE(paused_at, now()) END,
			paused_note = CASE WHEN $3 THEN $4 ELSE '' END, paused_by_shop = false
			WHERE id::text = $1 AND workspace_id::text = $2 RETURNING name`, id, ws, in.Paused, in.Note).Scan(&name)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสาขานี้")
		return
	case err != nil:
		s.internal(w, "pause branch", err)
		return
	}
	if in.Paused {
		s.notice(ctx, ws, "branch_paused", id, "ปิด"+name+"ชั่วคราว",
			"ลูกค้ากดรับสิทธิ์ของสาขานี้และใช้คูปองที่สาขานี้ไม่ได้จนกว่าจะเปิดอีกครั้ง · เหตุผล: "+in.Note, adminFrom(r).Email)
	} else {
		s.notice(ctx, ws, "branch_resumed", id, "เปิด"+name+"อีกครั้ง", "ลูกค้ากดรับสิทธิ์และใช้คูปองที่สาขานี้ได้ตามปกติ", adminFrom(r).Email)
	}
	s.auditAs(r, "branch_pause", id, map[string]any{"paused": in.Paused, "note": in.Note})
	writeJSON(w, http.StatusOK, map[string]bool{"paused": in.Paused})
}

type helpBranch struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Paused     bool   `json:"paused"`
	PausedNote string `json:"pausedNote"`
	Code       string `json:"code,omitempty"` // only for those who may see codes
}

type shopNotice struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	BranchID  string    `json:"branchId"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	ByAdmin   string    `json:"byAdmin"`
	CreatedAt time.Time `json:"createdAt"`
}

type actVisit struct {
	ID        string     `json:"id"`
	Admin     string     `json:"admin"`
	Role      string     `json:"role"`
	Branch    string     `json:"branch"`
	Reason    string     `json:"reason"`
	StartedAt time.Time  `json:"startedAt"`
	EndsAt    time.Time  `json:"endsAt"`
	EndedAt   *time.Time `json:"endedAt"`
	Actions   []string   `json:"actions"`
}

func (s *Server) shopHelp(ctx context.Context, ws string) (branches []helpBranch, notices []shopNotice, visits []actVisit, err error) {
	rows, err := s.DB.Query(ctx, `SELECT id::text, name, paused_at IS NOT NULL, paused_note, redeem_code FROM branches
		WHERE workspace_id::text = $1 ORDER BY name`, ws)
	if err == nil {
		branches, err = pgx.CollectRows(rows, pgx.RowToStructByPos[helpBranch])
	}
	if err == nil {
		rows, err = s.DB.Query(ctx, `SELECT id::text, kind, COALESCE(branch_id::text, ''), title, body, by_admin, created_at
			FROM shop_notices WHERE workspace_id::text = $1 ORDER BY created_at DESC LIMIT 50`, ws)
	}
	if err == nil {
		notices, err = pgx.CollectRows(rows, pgx.RowToStructByPos[shopNotice])
	}
	if err == nil {
		rows, err = s.DB.Query(ctx, `SELECT a.id::text, a.admin_email, a.role, COALESCE(b.name, ''), a.reason, a.started_at,
			a.ends_at, a.ended_at, a.actions
			FROM act_sessions a LEFT JOIN branches b ON b.id = a.branch_id
			WHERE a.workspace_id::text = $1 ORDER BY a.started_at DESC LIMIT 30`, ws)
	}
	if err == nil {
		visits, err = pgx.CollectRows(rows, pgx.RowToStructByPos[actVisit])
	}
	return
}

// GET /v1/admin/workspaces/{ws}/help -> branches with their state, what the
// shop was told, and Admin visits.
func (s *Server) adminShopHelp(w http.ResponseWriter, r *http.Request) {
	branches, notices, visits, err := s.shopHelp(r.Context(), r.PathValue("ws"))
	if err != nil {
		s.internal(w, "shop help", err)
		return
	}
	for i := range branches {
		branches[i].Code = "" // shown in the branch list already
	}
	writeJSON(w, http.StatusOK, map[string]any{"branches": branches, "notices": notices, "visits": visits})
}

// ---------------------------------------------------------------------------
// Shop site

// GET /v1/vendor/shops/{ws}/help -> the branches the member sees (codes for
// those who may see them), notices about them, and Admin visits (Owner Admin).
func (s *Server) vendorShopHelp(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	branches, notices, visits, err := s.shopHelp(r.Context(), m.Workspace)
	if err != nil {
		s.internal(w, "shop help", err)
		return
	}
	outB := []helpBranch{}
	for _, b := range branches {
		if m.sees(b.ID) {
			if !m.Perms.Has(perm.ShopBranches) {
				b.Code = ""
			}
			outB = append(outB, b)
		}
	}
	team := m.Perms.Has(perm.ShopTeam)
	outN := []shopNotice{}
	for _, n := range notices {
		if (n.BranchID == "" && team) || (n.BranchID != "" && m.sees(n.BranchID)) || (team && n.Kind == "act_start") {
			outN = append(outN, n)
		}
	}
	if !team {
		visits = []actVisit{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"branches": outB, "notices": outN, "visits": visits})
}

// GET /v1/vendor/me with the act pass: the one shop, as the role acted as.
func (s *Server) vendorActMe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pass, err := s.loadAct(ctx, r.Header.Get(actHeader))
	if err != nil {
		s.internal(w, "act pass", err)
		return
	}
	if pass == nil {
		writeErr(w, http.StatusUnauthorized, "act_ended", "หมดเวลาเข้าแทนร้านแล้ว เริ่มใหม่จากหน้า Admin")
		return
	}
	m, err := s.actMember(ctx, pass)
	if err != nil {
		s.internal(w, "act member", err)
		return
	}
	var name string
	if err := s.DB.QueryRow(ctx, `SELECT name FROM workspaces WHERE id::text = $1`, pass.Workspace).Scan(&name); err != nil {
		s.internal(w, "act shop", err)
		return
	}
	b, err := s.visibleBranches(ctx, m)
	if err != nil {
		s.internal(w, "act branches", err)
		return
	}
	shop := myShop{ID: pass.Workspace, Name: name, Role: m.Role, RoleName: m.RoleName, Permissions: m.Perms.ShopList(),
		AllBranches: m.Branches == nil, Branches: b}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "ทีมงาน SLUXPOP", "phone": "", "shops": []myShop{shop},
		"act": map[string]any{"admin": pass.AdminEmail, "roleName": m.RoleName, "reason": pass.Reason, "endsAt": pass.EndsAt},
	})
}

// vendorMeRoute: the signed-in person, or the Admin acting as a shop.
func (s *Server) vendorMeRoute() http.HandlerFunc {
	user := s.requireUser(s.vendorMe)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(actHeader) != "" {
			s.vendorActMe(w, r)
			return
		}
		user(w, r)
	}
}

// POST /v1/vendor/act/end: the Admin leaves the shop early.
func (s *Server) vendorActEnd(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := r.Header.Get(actHeader)
	pass, err := s.loadAct(ctx, token)
	if err != nil {
		s.internal(w, "act pass", err)
		return
	}
	if pass != nil {
		s.Redis.Del(ctx, actKey+hashToken(token))
		var actions []string
		if err := s.DB.QueryRow(ctx, `UPDATE act_sessions SET ended_at = now() WHERE id = $1 AND ended_at IS NULL RETURNING actions`,
			pass.ID).Scan(&actions); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			s.internal(w, "act end", err)
			return
		}
		body := "ไม่ได้แก้ไขอะไร"
		if len(actions) > 0 {
			body = "สิ่งที่ทำ: " + strings.Join(actionNames(actions), ", ")
		}
		s.notice(ctx, pass.Workspace, "act_end", pass.Branch, "ทีมงาน SLUXPOP ออกจากหลังบ้านร้านแล้ว", body, pass.AdminEmail)
		e := activity.Entry{RequestID: reqid.From(ctx), ActorType: activity.Admin, ActorID: pass.AdminEmail, ActorRole: "admin", ActAs: pass.Role,
			Action: "shop.act_end", TargetType: "act", TargetID: pass.ID, WorkspaceID: pass.Workspace, Result: activity.OK, IP: clientIP(r)}
		if err := activity.Add(context.WithoutCancel(ctx), s.DB, e); err != nil {
			s.Log.ErrorContext(ctx, "activity log", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Plain names for the actions recorded during a visit.
var actionLabels = map[string]string{
	"shop.coupon_scan":       "สแกนคูปอง",
	"shop.coupon_undo":       "ยกเลิกการใช้คูปอง",
	"shop.invite_create":     "สร้างลิงก์เชิญ",
	"shop.invite_revoke":     "ยกเลิกลิงก์เชิญ",
	"shop.member_update":     "เปลี่ยน Role หรือสาขาของพนักงาน",
	"shop.branch_open":       "เปิดสาขาใหม่",
	"shop.branch_update":     "แก้ข้อมูลสาขา",
	"shop.branch_pause":      "ปิดสาขาชั่วคราว",
	"shop.branch_resume":     "เปิดสาขาอีกครั้ง",
	"shop.coupon_create":     "สร้างคูปอง",
	"shop.coupon_update":     "แก้คูปอง",
	"shop.coupon_stop":       "หยุดแจกคูปอง",
	"shop.coupon_resume":     "แจกคูปองต่อ",
	"shop.permission_denied": "ถูกปฏิเสธเพราะไม่มีสิทธิ์",
}

func actionNames(actions []string) []string {
	count := map[string]int{}
	var order []string
	for _, a := range actions {
		name, result, _ := strings.Cut(a, ":")
		label := actionLabels[name]
		if label == "" {
			label = name
		}
		if result != activity.OK && name != "shop.permission_denied" {
			label += " (ไม่สำเร็จ)"
		}
		if count[label] == 0 {
			order = append(order, label)
		}
		count[label]++
	}
	out := make([]string, len(order))
	for i, l := range order {
		out[i] = l
		if n := count[l]; n > 1 {
			out[i] += " ×" + strconv.Itoa(n)
		}
	}
	return out
}

// scanMethod: a scan by an Admin acting as the shop counts as the Admin's.
func scanMethod(m shopMember) string {
	if m.Act != nil {
		return "admin"
	}
	return "scan"
}

// branchPaused: a branch closed for a while; "" (the main branch) never is.
func (s *Server) branchPaused(ctx context.Context, branch string) (bool, error) {
	if branch == "" {
		return false, nil
	}
	var paused bool
	err := s.DB.QueryRow(ctx, `SELECT paused_at IS NOT NULL FROM branches WHERE id::text = $1`, branch).Scan(&paused)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return paused, err
}

const branchPausedText = "สาขานี้ปิดชั่วคราว ใช้คูปองที่สาขาอื่น"

// countMiss adds one to the shop's wrong codes of today (Bangkok time).
func (s *Server) countMiss(ctx context.Context, ws, kind string) {
	if _, err := s.DB.Exec(context.WithoutCancel(ctx), `INSERT INTO redeem_misses (workspace_id, day, kind, n)
		VALUES ($1, (now() AT TIME ZONE 'Asia/Bangkok')::date, $2, 1)
		ON CONFLICT (workspace_id, day, kind) DO UPDATE SET n = redeem_misses.n + 1`, ws, kind); err != nil {
		s.Log.ErrorContext(ctx, "redeem miss", "err", err)
	}
}
