package httpapi

// The shop back office (its own website): a shop's people sign in with their
// customer account and act through their membership. Every route checks a
// shop permission, and a Branch member sees only the branches given to them.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
)

const inviteTTL = 24 * time.Hour

// shopMember is the signed-in person inside one shop.
type shopMember struct {
	UserID, Workspace, Role, RoleName string
	Perms                             perm.Set
	Branches                          []string // the branches they work at; nil = every branch
	Act                               *actPass // an Admin acting as the shop; nil = the shop's own person
}

// sees reports whether the member may see branch b.
func (m shopMember) sees(b string) bool { return m.Branches == nil || slices.Contains(m.Branches, b) }

type memberKey struct{}

func memberFrom(r *http.Request) shopMember {
	m, _ := r.Context().Value(memberKey{}).(shopMember)
	return m
}

// loadMember reads a membership; pgx.ErrNoRows when there is none.
func (s *Server) loadMember(ctx context.Context, userID, ws string) (shopMember, error) {
	m := shopMember{UserID: userID, Workspace: ws}
	var stored, branches []string
	err := s.DB.QueryRow(ctx, `
		SELECT m.role, r.name, r.permissions,
		       COALESCE((SELECT array_agg(branch_id::text) FROM member_branches b WHERE b.workspace_id = m.workspace_id AND b.user_id = m.user_id), '{}')
		FROM memberships m JOIN roles r ON r.id = m.role
		WHERE m.user_id = $1 AND m.workspace_id::text = $2`, userID, ws).Scan(&m.Role, &m.RoleName, &stored, &branches)
	if err != nil {
		return m, err
	}
	m.Perms = perm.ForShopRole(m.Role, stored)
	if !m.Perms.Has(perm.ShopAllBranches) {
		m.Branches = branches
	}
	return m, nil
}

// shopCan lets a member of the shop in the path through only with permission
// p. Not a member and no permission look the same to the caller.
func (s *Server) shopCan(p perm.Perm, next http.HandlerFunc) http.HandlerFunc {
	acting := s.actCan(p, next)
	member := s.shopMemberCan(p, next)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(actHeader) != "" {
			acting(w, r)
			return
		}
		member(w, r)
	}
}

func (s *Server) shopMemberCan(p perm.Perm, next http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		sess, _ := sessionFrom(r)
		ws := r.PathValue("ws")
		m, err := s.loadMember(r.Context(), sess.UserID, ws)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) && !isInvalidInput(err) {
			s.internal(w, "load member", err)
			return
		}
		if err != nil || !m.Perms.Has(p) {
			s.shopLog(r, m, "shop.permission_denied", "route", r.Pattern, activity.Denied, string(p), nil)
			writeErr(w, http.StatusForbidden, "no_permission", "บัญชีนี้ไม่มีสิทธิ์ทำรายการนี้ในร้านนี้ ติดต่อ Owner Admin ของร้าน")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), memberKey{}, m)))
	})
}

// shopLog writes an Activity log line for something done in a shop.
func (s *Server) shopLog(r *http.Request, m shopMember, action, targetType, target, result, reason string, detail map[string]any) {
	ws := m.Workspace
	if ws == "" {
		ws = r.PathValue("ws")
	}
	if m.UserID == "" {
		if sess, ok := sessionFrom(r); ok {
			m.UserID = sess.UserID
		}
	}
	e := activity.Entry{
		RequestID: reqid.From(r.Context()), ActorType: activity.Shop, ActorID: m.UserID, ActorRole: m.Role,
		Action: action, TargetType: targetType, TargetID: target, WorkspaceID: ws, Result: result, Reason: reason,
		IP: clientIP(r), Detail: detail,
	}
	if m.Act != nil { // an Admin acting as the shop: logged as the Admin, on behalf of the shop role
		e.ActorType, e.ActorID, e.ActorRole, e.ActAs = activity.Admin, m.Act.AdminEmail, "admin", m.Role
		s.noteAct(r.Context(), m.Act, action+":"+result)
	}
	if err := activity.Add(context.WithoutCancel(r.Context()), s.DB, e); err != nil {
		s.Log.ErrorContext(r.Context(), "activity log", "err", err)
	}
}

type branchRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type myShop struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Role        string      `json:"role"`
	RoleName    string      `json:"roleName"`
	Permissions []perm.Perm `json:"permissions"`
	AllBranches bool        `json:"allBranches"`
	Branches    []branchRef `json:"branches"` // the ones this member sees
}

// GET /v1/vendor/me -> the signed-in person and the shops they belong to.
func (s *Server) vendorMe(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	var name string
	var enc []byte
	if err := s.DB.QueryRow(ctx, `SELECT display_name, phone_enc FROM users WHERE id = $1`, sess.UserID).Scan(&name, &enc); err != nil {
		s.internal(w, "vendor me", err)
		return
	}
	masked := ""
	if e164, err := s.Phone.Decrypt(enc); err == nil {
		masked = phone.Mask(e164)
	}
	rows, err := s.DB.Query(ctx, `
		SELECT m.workspace_id::text, w.name FROM memberships m JOIN workspaces w ON w.id = m.workspace_id
		WHERE m.user_id = $1 ORDER BY w.name`, sess.UserID)
	if err != nil {
		s.internal(w, "my shops", err)
		return
	}
	type ws struct{ id, name string }
	var list []ws
	for rows.Next() {
		var x ws
		if err := rows.Scan(&x.id, &x.name); err != nil {
			rows.Close()
			s.internal(w, "my shops", err)
			return
		}
		list = append(list, x)
	}
	rows.Close()
	shops := []myShop{}
	for _, x := range list {
		m, err := s.loadMember(ctx, sess.UserID, x.id)
		if err != nil {
			s.internal(w, "my shop", err)
			return
		}
		b, err := s.visibleBranches(ctx, m)
		if err != nil {
			s.internal(w, "my branches", err)
			return
		}
		shops = append(shops, myShop{ID: x.id, Name: x.name, Role: m.Role, RoleName: m.RoleName, Permissions: m.Perms.ShopList(),
			AllBranches: m.Branches == nil, Branches: b})
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "phone": masked, "shops": shops})
}

func (s *Server) visibleBranches(ctx context.Context, m shopMember) ([]branchRef, error) {
	rows, err := s.DB.Query(ctx, `SELECT id::text, name FROM branches WHERE workspace_id::text = $1 ORDER BY name`, m.Workspace)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[branchRef])
	if err != nil {
		return nil, err
	}
	out := []branchRef{}
	for _, b := range all {
		if m.sees(b.ID) {
			out = append(out, b)
		}
	}
	return out, nil
}

type branchNumbers struct {
	ID      string `json:"id"` // "" = coupons not tied to a branch
	Name    string `json:"name"`
	Claimed int    `json:"claimed"`
	Used    int    `json:"used"`
}

// GET /v1/vendor/shops/{ws}/overview?days=7 -> coupons claimed and used per
// branch the member sees, over the last days.
func (s *Server) vendorOverview(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	days := 7
	switch r.URL.Query().Get("days") {
	case "1":
		days = 1
	case "30":
		days = 30
	}
	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	var rowsOut []branchNumbers
	var open int
	err := platform.WithWorkspace(r.Context(), s.DB, m.Workspace, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			WITH c AS (SELECT branch_id, used_branch_id, created_at, redeemed_at FROM claims
			           WHERE workspace_id::text = $1 AND status = 'granted' AND (created_at >= $2 OR redeemed_at >= $2)),
			     t AS (SELECT COALESCE(branch_id::text, '') AS b, count(*) FILTER (WHERE created_at >= $2) AS claimed, 0 AS used FROM c GROUP BY 1
			           UNION ALL
			           SELECT COALESCE(COALESCE(used_branch_id, branch_id)::text, ''), 0, count(*) FILTER (WHERE redeemed_at >= $2) FROM c GROUP BY 1)
			SELECT t.b, COALESCE(br.name, ''), sum(t.claimed)::int, sum(t.used)::int
			FROM t LEFT JOIN branches br ON br.id::text = NULLIF(t.b, '')
			GROUP BY 1, 2 ORDER BY t.b = '', 2`, m.Workspace, since)
		if err != nil {
			return err
		}
		all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[branchNumbers])
		if err != nil {
			return err
		}
		for _, b := range all {
			// Coupons without a branch are the main branch's: seen by those who
			// see every branch, and by staff of the main branch (no branch given).
			if (b.ID == "" && len(m.Branches) == 0) || (b.ID != "" && m.sees(b.ID)) {
				rowsOut = append(rowsOut, b)
			}
		}
		return tx.QueryRow(r.Context(), `SELECT count(*)::int FROM campaigns WHERE workspace_id::text = $1 AND status = 'open' AND closes_at > now()`,
			m.Workspace).Scan(&open)
	})
	if err != nil {
		s.internal(w, "vendor overview", err)
		return
	}
	if rowsOut == nil {
		rowsOut = []branchNumbers{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "branches": rowsOut, "openCoupons": open})
}

type teamMember struct {
	UserID   string      `json:"userId"`
	Name     string      `json:"name"`
	Phone    string      `json:"phone"` // masked
	Role     string      `json:"role"`
	RoleName string      `json:"roleName"`
	Branches []branchRef `json:"branches"`
	JoinedAt time.Time   `json:"joinedAt"`
	You      bool        `json:"you"`
}

type invite struct {
	ID        string      `json:"id"`
	Role      string      `json:"role"`
	RoleName  string      `json:"roleName"`
	Branches  []branchRef `json:"branches"`
	Note      string      `json:"note"`
	CreatedAt time.Time   `json:"createdAt"`
	ExpiresAt time.Time   `json:"expiresAt"`
}

type shopRole struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type shopTeam struct {
	Members  []teamMember `json:"members"`
	Invites  []invite     `json:"invites"`
	Roles    []shopRole   `json:"roles"`
	Branches []branchRef  `json:"branches"`
	HasOwner bool         `json:"hasOwner"`
}

// loadTeam reads a shop's members, its invitations still open, and the roles
// and branches to choose from. you: the member asking ("" for an Admin).
func (s *Server) loadTeam(ctx context.Context, ws, you string) (shopTeam, error) {
	t := shopTeam{Members: []teamMember{}, Invites: []invite{}}
	var err error
	if t.Branches, err = s.visibleBranches(ctx, shopMember{Workspace: ws}); err != nil {
		return t, err
	}
	name := func(ids []string) []branchRef {
		out := []branchRef{}
		for _, b := range t.Branches {
			if slices.Contains(ids, b.ID) {
				out = append(out, b)
			}
		}
		return out
	}
	rows, err := s.DB.Query(ctx, `
		SELECT m.user_id::text, u.display_name, u.phone_enc, m.role, r.name, m.created_at,
		       COALESCE((SELECT array_agg(branch_id::text) FROM member_branches b WHERE b.workspace_id = m.workspace_id AND b.user_id = m.user_id), '{}')
		FROM memberships m JOIN users u ON u.id = m.user_id JOIN roles r ON r.id = m.role
		WHERE m.workspace_id::text = $1 ORDER BY m.role = 'shop_owner' DESC, m.created_at`, ws)
	if err != nil {
		return t, err
	}
	for rows.Next() {
		var m teamMember
		var enc []byte
		var ids []string
		if err := rows.Scan(&m.UserID, &m.Name, &enc, &m.Role, &m.RoleName, &m.JoinedAt, &ids); err != nil {
			rows.Close()
			return t, err
		}
		if e164, err := s.Phone.Decrypt(enc); err == nil {
			m.Phone = phone.Mask(e164)
		}
		m.Branches, m.You = name(ids), m.UserID == you
		t.HasOwner = t.HasOwner || m.Role == perm.ShopOwner
		t.Members = append(t.Members, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return t, err
	}

	rows, err = s.DB.Query(ctx, `
		SELECT i.id::text, i.role, r.name, i.branch_ids::text[], i.note, i.created_at, i.expires_at
		FROM shop_invites i JOIN roles r ON r.id = i.role
		WHERE i.workspace_id::text = $1 AND i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
		ORDER BY i.created_at DESC`, ws)
	if err != nil {
		return t, err
	}
	for rows.Next() {
		var v invite
		var ids []string
		if err := rows.Scan(&v.ID, &v.Role, &v.RoleName, &ids, &v.Note, &v.CreatedAt, &v.ExpiresAt); err != nil {
			rows.Close()
			return t, err
		}
		v.Branches = name(ids)
		t.Invites = append(t.Invites, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return t, err
	}

	rows, err = s.DB.Query(ctx, `SELECT id, name, description FROM roles WHERE door = 'shop' ORDER BY id = 'shop_owner' DESC, name`)
	if err != nil {
		return t, err
	}
	t.Roles, err = pgx.CollectRows(rows, pgx.RowToStructByPos[shopRole])
	return t, err
}

// GET /v1/vendor/shops/{ws}/team -> members, invitations still open, and the
// roles and branches to choose from.
func (s *Server) vendorTeam(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	t, err := s.loadTeam(r.Context(), m.Workspace, m.UserID)
	if err != nil {
		s.internal(w, "team", err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type memberInput struct {
	Role      string   `json:"role"`
	BranchIDs []string `json:"branchIds"`
	Note      string   `json:"note"`
}

// check validates a role and its branches for a shop. A Branch member needs
// at least one branch; Owner Admin needs none.
func (s *Server) checkMemberInput(ctx context.Context, ws string, in *memberInput) error {
	var stored []string
	if err := s.DB.QueryRow(ctx, `SELECT permissions FROM roles WHERE id = $1 AND door = 'shop'`, in.Role).Scan(&stored); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return badInput{"ไม่มี Role นี้"}
		}
		return err
	}
	slices.Sort(in.BranchIDs)
	in.BranchIDs = slices.Compact(in.BranchIDs)
	if perm.ForShopRole(in.Role, stored).Has(perm.ShopAllBranches) {
		in.BranchIDs = []string{}
		return nil
	}
	if len(in.BranchIDs) == 0 {
		// A shop without branches is its main branch: staff look after the
		// coupons not tied to a branch.
		var has bool
		if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM branches WHERE workspace_id::text = $1)`, ws).Scan(&has); err != nil {
			return err
		}
		if has {
			return badInput{"เลือกสาขาอย่างน้อย 1 สาขา"}
		}
		return nil
	}
	var n int
	if err := s.DB.QueryRow(ctx, `SELECT count(*)::int FROM branches WHERE workspace_id::text = $1 AND id::text = ANY($2)`, ws, in.BranchIDs).Scan(&n); err != nil {
		return err
	}
	if n != len(in.BranchIDs) {
		return badInput{"มีสาขาที่ไม่ใช่ของร้านนี้"}
	}
	return nil
}

const inviteGone = "ลิงก์เชิญนี้ใช้ไม่ได้แล้ว (หมดอายุ ถูกใช้ หรือถูกยกเลิก) ขอลิงก์ใหม่จาก Owner Admin ของร้าน"

func hashInvite(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// makeInvite stores an invitation and returns its one-time token; only the
// token's hash is kept. by: the member who made it (nil: an Admin).
func (s *Server) makeInvite(ctx context.Context, ws string, in memberInput, by *string) (id, token string, expires time.Time, err error) {
	b := make([]byte, 24)
	if _, err = rand.Read(b); err != nil {
		return
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	err = s.DB.QueryRow(ctx, `
		INSERT INTO shop_invites (workspace_id, role, branch_ids, token_hash, note, created_by, expires_at)
		VALUES ($1, $2, $3::uuid[], $4, $5, $6, now() + $7::interval) RETURNING id::text, expires_at`,
		ws, in.Role, in.BranchIDs, hashInvite(token), in.Note, by, inviteTTL.String()).Scan(&id, &expires)
	return
}

// POST /v1/vendor/shops/{ws}/invites {role, branchIds, note} -> a one-time
// link; only its hash is kept, so it is shown once.
func (s *Server) vendorCreateInvite(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	var in memberInput
	if !readJSON(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 60 {
		writeErr(w, http.StatusBadRequest, "bad_request", "ชื่อผู้รับคำเชิญยาวเกิน 60 ตัวอักษร")
		return
	}
	if m.Act != nil && in.Role == perm.ShopOwner {
		s.shopLog(r, m, "shop.invite_create", "invite", "", activity.Denied, "act_blocked", map[string]any{"role": in.Role})
		writeErr(w, http.StatusForbidden, "act_blocked", "ตอนเข้าแทนร้านเชิญ Owner Admin ไม่ได้ ทำจากหน้า Admin แทน")
		return
	}
	if !s.memberInputOK(w, r, m.Workspace, &in) {
		return
	}
	var by *string
	if m.Act == nil {
		by = &m.UserID
	}
	id, token, expires, err := s.makeInvite(r.Context(), m.Workspace, in, by)
	if err != nil {
		s.internal(w, "create invite", err)
		return
	}
	s.shopLog(r, m, "shop.invite_create", "invite", id, activity.OK, "", map[string]any{"role": in.Role, "branches": in.BranchIDs})
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "token": token, "expiresAt": expires})
}

func (s *Server) memberInputOK(w http.ResponseWriter, r *http.Request, ws string, in *memberInput) bool {
	err := s.checkMemberInput(r.Context(), ws, in)
	if msg, bad := asBadInput(err); bad {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return false
	}
	if err != nil {
		s.internal(w, "check member", err)
		return false
	}
	return true
}

// DELETE /v1/vendor/shops/{ws}/invites/{id}: the link stops working.
func (s *Server) vendorRevokeInvite(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	id := r.PathValue("id")
	tag, err := s.DB.Exec(r.Context(), `UPDATE shop_invites SET revoked_at = now()
		WHERE id::text = $1 AND workspace_id::text = $2 AND used_at IS NULL AND revoked_at IS NULL`, id, m.Workspace)
	if err != nil {
		s.internal(w, "revoke invite", err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคำเชิญนี้ หรือถูกใช้ไปแล้ว")
		return
	}
	s.shopLog(r, m, "shop.invite_revoke", "invite", id, activity.OK, "", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// changeTeam runs fn holding every Owner Admin row of the shop, and refuses a
// result that leaves the shop with none.
func (s *Server) changeTeam(ctx context.Context, ws string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM memberships WHERE workspace_id::text = $1 AND role = 'shop_owner' FOR UPDATE`, ws); err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		var owners int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM memberships WHERE workspace_id::text = $1 AND role = 'shop_owner'`, ws).Scan(&owners); err != nil {
			return err
		}
		if owners == 0 {
			return badInput{"ร้านต้องมี Owner Admin อย่างน้อย 1 คน"}
		}
		return nil
	})
}

func (s *Server) teamChanged(w http.ResponseWriter, what string, err error) bool {
	msg, bad := asBadInput(err)
	switch {
	case err == nil:
		return true
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสมาชิกนี้ในร้าน")
	default:
		s.internal(w, what, err)
	}
	return false
}

func setMemberBranches(ctx context.Context, tx pgx.Tx, ws, user string, ids []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM member_branches WHERE workspace_id::text = $1 AND user_id::text = $2`, ws, user); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO member_branches (workspace_id, user_id, branch_id)
		SELECT $1::uuid, $2::uuid, unnest($3::uuid[])`, ws, user, ids)
	return err
}

// PATCH /v1/vendor/shops/{ws}/members/{user} {role, branchIds}
func (s *Server) vendorUpdateMember(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	user := r.PathValue("user")
	var in memberInput
	if !readJSON(w, r, &in) || !s.memberInputOK(w, r, m.Workspace, &in) {
		return
	}
	ctx := r.Context()
	var before string
	err := s.changeTeam(ctx, m.Workspace, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id::text = $1 AND user_id::text = $2 FOR UPDATE`,
			m.Workspace, user).Scan(&before); err != nil {
			return err
		}
		if m.Act != nil && (before == perm.ShopOwner || in.Role == perm.ShopOwner) {
			return badInput{"ตอนเข้าแทนร้านเปลี่ยน Role ของ Owner Admin ไม่ได้ ทำจากหน้า Admin แทน"}
		}
		if _, err := tx.Exec(ctx, `UPDATE memberships SET role = $3 WHERE workspace_id::text = $1 AND user_id::text = $2`, m.Workspace, user, in.Role); err != nil {
			return err
		}
		return setMemberBranches(ctx, tx, m.Workspace, user, in.BranchIDs)
	})
	if !s.teamChanged(w, "update member", err) {
		return
	}
	s.shopLog(r, m, "shop.member_update", "member", user, activity.OK, "",
		map[string]any{"roleBefore": before, "role": in.Role, "branches": in.BranchIDs})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// DELETE /v1/vendor/shops/{ws}/members/{user}: an Owner Admin removes someone;
// anyone may remove themselves (leave the shop): {user} = their id or "me".
func (s *Server) vendorRemoveMember(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ws, user := r.PathValue("ws"), r.PathValue("user")
	if user == "me" {
		user = sess.UserID
	}
	ctx := r.Context()
	m, err := s.loadMember(ctx, sess.UserID, ws)
	if err != nil || (user != sess.UserID && !m.Perms.Has(perm.ShopTeam)) {
		s.shopLog(r, m, "shop.permission_denied", "route", r.Pattern, activity.Denied, string(perm.ShopTeam), nil)
		writeErr(w, http.StatusForbidden, "no_permission", "บัญชีนี้ไม่มีสิทธิ์ทำรายการนี้ในร้านนี้ ติดต่อ Owner Admin ของร้าน")
		return
	}
	err = s.changeTeam(ctx, ws, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM memberships WHERE workspace_id::text = $1 AND user_id::text = $2`, ws, user)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
		return err
	})
	if !s.teamChanged(w, "remove member", err) {
		return
	}
	action := "shop.member_remove"
	if user == sess.UserID {
		action = "shop.member_leave"
	}
	s.shopLog(r, m, action, "member", user, activity.OK, "", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type inviteView struct {
	Shop      string      `json:"shop"`
	RoleName  string      `json:"roleName"`
	Branches  []branchRef `json:"branches"`
	Main      bool        `json:"main"` // the main branch: a Branch role with no branch given
	ExpiresAt time.Time   `json:"expiresAt"`
	Member    bool        `json:"member"` // the signed-in person is in this shop already
}

// The token travels in the body, never the address, so it stays out of logs.
type inviteToken struct {
	Token string `json:"token"`
}

// loadInvite finds an invitation that still works.
func (s *Server) loadInvite(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, token, userID, lock string) (id, ws, role string, branches []string, v inviteView, err error) {
	err = q.QueryRow(ctx, `
		SELECT i.id::text, i.workspace_id::text, i.role, i.branch_ids::text[], w.name, r.name, i.expires_at,
		       EXISTS (SELECT 1 FROM memberships m WHERE m.workspace_id = i.workspace_id AND m.user_id::text = $2)
		FROM shop_invites i JOIN workspaces w ON w.id = i.workspace_id JOIN roles r ON r.id = i.role
		WHERE i.token_hash = $1 AND i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()`+lock,
		hashInvite(token), userID).Scan(&id, &ws, &role, &branches, &v.Shop, &v.RoleName, &v.ExpiresAt, &v.Member)
	return
}

// POST /v1/vendor/invites/check {token} -> 204 if the link still works,
// 404 if it was revoked, used or ran out. No sign-in needed, so a dead link
// is told before anyone signs in (and pays for an OTP). It says nothing
// about the shop.
func (s *Server) vendorInviteCheck(w http.ResponseWriter, r *http.Request) {
	if !s.allow(r.Context(), "rl:invite:ip:"+clientIP(r), 60, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป รอสักครู่แล้วลองใหม่")
		return
	}
	var in inviteToken
	if !readJSON(w, r, &in) {
		return
	}
	var ok bool
	if err := s.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM shop_invites
		WHERE token_hash = $1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at > now())`, hashInvite(in.Token)).Scan(&ok); err != nil {
		s.internal(w, "invite check", err)
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "invite_gone", inviteGone)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /v1/vendor/invites/preview {token} -> what accepting would do.
func (s *Server) vendorInvitePreview(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in inviteToken
	if !readJSON(w, r, &in) {
		return
	}
	_, ws, role, ids, v, err := s.loadInvite(r.Context(), s.DB, in.Token, sess.UserID, "")
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "invite_gone", inviteGone)
		return
	}
	if err != nil {
		s.internal(w, "invite preview", err)
		return
	}
	all, err := s.visibleBranches(r.Context(), shopMember{Workspace: ws})
	if err != nil {
		s.internal(w, "invite branches", err)
		return
	}
	v.Branches = []branchRef{}
	for _, b := range all {
		if slices.Contains(ids, b.ID) {
			v.Branches = append(v.Branches, b)
		}
	}
	v.Main = len(ids) == 0 && role != perm.ShopOwner
	writeJSON(w, http.StatusOK, v)
}

// POST /v1/vendor/invites/accept {token}: the signed-in person joins the shop.
func (s *Server) vendorInviteAccept(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in inviteToken
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	var id, ws, role string
	var v inviteView
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var ids []string
		var err error
		if id, ws, role, ids, v, err = s.loadInvite(ctx, tx, in.Token, sess.UserID, " FOR UPDATE OF i"); err != nil {
			return err
		}
		if v.Member {
			return badInput{"คุณเป็นสมาชิกร้าน " + v.Shop + " อยู่แล้ว ถ้าต้องเปลี่ยน Role ให้ Owner Admin เปลี่ยนให้"}
		}
		var by *string
		if err := tx.QueryRow(ctx, `SELECT created_by::text FROM shop_invites WHERE id::text = $1`, id).Scan(&by); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO memberships (workspace_id, user_id, role, invited_by) VALUES ($1, $2, $3, $4)`, ws, sess.UserID, role, by); err != nil {
			return err
		}
		// Branches deleted since the invitation was made are dropped here.
		if _, err := tx.Exec(ctx, `INSERT INTO member_branches (workspace_id, user_id, branch_id)
			SELECT $1::uuid, $2::uuid, b.id FROM branches b WHERE b.workspace_id = $1::uuid AND b.id::text = ANY($3)`, ws, sess.UserID, ids); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE shop_invites SET used_by = $2, used_at = now() WHERE id::text = $1`, id, sess.UserID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.shopLog(r, shopMember{}, "shop.invite_accept", "", "", activity.Denied, "invite_gone", nil)
		writeErr(w, http.StatusNotFound, "invite_gone", inviteGone)
		return
	}
	if msg, bad := asBadInput(err); bad {
		s.shopLog(r, shopMember{Workspace: ws}, "shop.invite_accept", "invite", id, activity.Denied, "already_member", nil)
		writeErr(w, http.StatusBadRequest, "already_member", msg)
		return
	}
	if err != nil {
		s.internal(w, "accept invite", err)
		return
	}
	s.shopLog(r, shopMember{UserID: sess.UserID, Workspace: ws, Role: role}, "shop.invite_accept", "invite", id, activity.OK, "", nil)
	writeJSON(w, http.StatusOK, map[string]string{"shop": ws, "name": v.Shop})
}
