package httpapi

// Admin: a shop's team, for when the shop cannot help itself: a new link to
// get in (lost phone, owner left), changing a role or moving the ownership,
// and removing someone. Every change needs the Admin's 6-digit code and a
// reason; handing over a shop also needs the three identity checks.

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
)

// ownerChecks: what the Admin confirmed before handing a shop to someone.
var ownerChecks = []string{"request", "contact", "document"}

type adminTeamInput struct {
	memberInput
	Code   string   `json:"code"`
	Reason string   `json:"reason"`
	Checks []string `json:"checks"`
}

// read takes the body and confirms the reason and the code. owner: the
// change gives someone Owner Admin, so all three checks are needed.
func (s *Server) readTeamInput(w http.ResponseWriter, r *http.Request, in *adminTeamInput, owner func() bool) bool {
	if !readJSON(w, r, in) {
		return false
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if n := utf8.RuneCountInString(in.Reason); n < 5 || n > 300 {
		writeErr(w, http.StatusBadRequest, "reason_required", "กรุณาระบุเหตุผลอย่างน้อย 5 ตัวอักษร (เช่น เลขเคสหรือสิ่งที่ร้านแจ้ง)")
		return false
	}
	if owner != nil && owner() {
		for _, c := range ownerChecks {
			if !slices.Contains(in.Checks, c) {
				writeErr(w, http.StatusBadRequest, "checks_required", "ให้สิทธิ์ Owner Admin ต้องตรวจครบ 3 ข้อก่อน")
				return false
			}
		}
	}
	in.Checks = slices.DeleteFunc(in.Checks, func(c string) bool { return !slices.Contains(ownerChecks, c) })
	return s.confirmCode(w, r, in.Code)
}

// GET /v1/admin/workspaces/{ws}/team
func (s *Server) adminShopTeam(w http.ResponseWriter, r *http.Request) {
	ws := r.PathValue("ws")
	var name string
	if err := s.DB.QueryRow(r.Context(), `SELECT name FROM workspaces WHERE id::text = $1`, ws).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
			writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านนี้")
			return
		}
		s.internal(w, "shop team", err)
		return
	}
	t, err := s.loadTeam(r.Context(), ws, "")
	if err != nil {
		s.internal(w, "shop team", err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// POST /v1/admin/workspaces/{ws}/team/invites {role, branchIds, note, reason, code, checks}
// -> a one-time link for the shop, shown once.
func (s *Server) adminShopInvite(w http.ResponseWriter, r *http.Request) {
	ws := r.PathValue("ws")
	var in adminTeamInput
	if !s.readTeamInput(w, r, &in, func() bool { return in.Role == perm.ShopOwner }) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 60 {
		writeErr(w, http.StatusBadRequest, "bad_request", "ชื่อผู้รับคำเชิญยาวเกิน 60 ตัวอักษร")
		return
	}
	if !s.memberInputOK(w, r, ws, &in.memberInput) {
		return
	}
	id, token, expires, err := s.makeInvite(r.Context(), ws, in.memberInput, nil)
	if err != nil {
		if isInvalidInput(err) || pgCode(err) == "23503" {
			writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านนี้")
			return
		}
		s.internal(w, "admin invite", err)
		return
	}
	s.auditAs(r, "shop_invite_create", id, map[string]any{"shop": ws, "role": in.Role, "branches": in.BranchIDs, "reason": in.Reason, "checks": in.Checks})
	// The token rides in the address's #part, which browsers never send.
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "link": s.VendorURL + "/#/join/" + token, "expiresAt": expires})
}

// POST /v1/admin/workspaces/{ws}/team/invites/{id}/revoke
func (s *Server) adminShopRevokeInvite(w http.ResponseWriter, r *http.Request) {
	ws, id := r.PathValue("ws"), r.PathValue("id")
	tag, err := s.DB.Exec(r.Context(), `UPDATE shop_invites SET revoked_at = now()
		WHERE id::text = $1 AND workspace_id::text = $2 AND used_at IS NULL AND revoked_at IS NULL`, id, ws)
	if err != nil {
		s.internal(w, "admin revoke invite", err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคำเชิญนี้ หรือถูกใช้ไปแล้ว")
		return
	}
	s.auditAs(r, "shop_invite_revoke", id, map[string]any{"shop": ws})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PATCH /v1/admin/workspaces/{ws}/team/{user} {role, branchIds, reason, code, checks}
// Moving the ownership = make the new person Owner Admin, then change or
// remove the old one; the shop keeps at least one Owner Admin throughout.
func (s *Server) adminShopUpdateMember(w http.ResponseWriter, r *http.Request) {
	ws, user := r.PathValue("ws"), r.PathValue("user")
	ctx := r.Context()
	var before string
	err := s.DB.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id::text = $1 AND user_id::text = $2`, ws, user).Scan(&before)
	if !s.teamChanged(w, "admin member", err) {
		return
	}
	var in adminTeamInput
	if !s.readTeamInput(w, r, &in, func() bool { return in.Role == perm.ShopOwner && before != perm.ShopOwner }) {
		return
	}
	if !s.memberInputOK(w, r, ws, &in.memberInput) {
		return
	}
	err = s.changeTeam(ctx, ws, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE memberships SET role = $3 WHERE workspace_id::text = $1 AND user_id::text = $2`, ws, user, in.Role)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
		if err != nil {
			return err
		}
		return setMemberBranches(ctx, tx, ws, user, in.BranchIDs)
	})
	if !s.teamChanged(w, "admin update member", err) {
		return
	}
	s.auditAs(r, "shop_member_update", user, map[string]any{"shop": ws, "roleBefore": before, "role": in.Role,
		"branches": in.BranchIDs, "reason": in.Reason, "checks": in.Checks})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /v1/admin/workspaces/{ws}/team/{user}/remove {reason, code}
func (s *Server) adminShopRemoveMember(w http.ResponseWriter, r *http.Request) {
	ws, user := r.PathValue("ws"), r.PathValue("user")
	var in adminTeamInput
	if !s.readTeamInput(w, r, &in, nil) {
		return
	}
	ctx := r.Context()
	err := s.changeTeam(ctx, ws, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM memberships WHERE workspace_id::text = $1 AND user_id::text = $2`, ws, user)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
		return err
	})
	if !s.teamChanged(w, "admin remove member", err) {
		return
	}
	s.auditAs(r, "shop_member_remove", user, map[string]any{"shop": ws, "reason": in.Reason})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
