package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
)

type roleView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"` // for Super Admin: every one
	Builtin     bool     `json:"builtin"`
	Locked      bool     `json:"locked"` // Super Admin: cannot be changed
	Users       int      `json:"users"`  // accounts with this role, disabled ones not counted
}

// GET /v1/admin/roles -> the Admin roles and every permission there is.
func (s *Server) adminRoles(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT r.id, r.name, r.description, r.permissions, r.builtin,
		       (SELECT count(*)::int FROM admin_users u WHERE u.role = r.id AND u.status <> 'disabled')
		FROM roles r WHERE r.door = 'admin' ORDER BY r.id = 'owner' DESC, r.builtin DESC, r.name`)
	var list []roleView
	if err == nil {
		list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (roleView, error) {
			var v roleView
			err := row.Scan(&v.ID, &v.Name, &v.Description, &v.Permissions, &v.Builtin, &v.Users)
			v.Locked = v.ID == perm.SuperAdmin
			got := []string{}
			for _, p := range perm.ForRole(v.ID, v.Permissions).List() {
				got = append(got, string(p))
			}
			v.Permissions = got
			return v, err
		})
	}
	if err != nil {
		s.internal(w, "list roles", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": list, "permissions": perm.AdminDefs})
}

type roleInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
	Code        string   `json:"code"` // the authenticator, like every account change
}

func (in *roleInput) clean() error {
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 60 {
		return badInput{"ตั้งชื่อ Role 1–60 ตัวอักษร"}
	}
	if utf8.RuneCountInString(in.Description) > 300 {
		return badInput{"คำอธิบายยาวเกิน 300 ตัวอักษร"}
	}
	if k, ok := perm.Grantable(in.Permissions); !ok {
		return badInput{"ให้สิทธิ์ " + k + " กับ Role นี้ไม่ได้"}
	}
	slices.Sort(in.Permissions)
	in.Permissions = slices.Compact(in.Permissions)
	if in.Permissions == nil {
		in.Permissions = []string{}
	}
	return nil
}

// POST /v1/admin/roles {name, description, permissions, code}
func (s *Server) adminCreateRole(w http.ResponseWriter, r *http.Request) {
	var in roleInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := in.clean(); err != nil {
		s.roleChanged(w, "create role", err)
		return
	}
	if !s.confirmCode(w, r, in.Code) {
		return
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	id := "role_" + hex.EncodeToString(b)
	_, err := s.DB.Exec(r.Context(), `INSERT INTO roles (id, door, name, description, permissions) VALUES ($1, 'admin', $2, $3, $4)`,
		id, in.Name, in.Description, in.Permissions)
	if !s.roleChanged(w, "create role", err) {
		return
	}
	s.auditAs(r, "role_create", id, map[string]any{"name": in.Name, "permissions": in.Permissions})
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// PATCH /v1/admin/roles/{id} {name, description, permissions, code}. The
// people with the role get the change on their next request.
func (s *Server) adminUpdateRole(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in roleInput
	if !readJSON(w, r, &in) {
		return
	}
	if id == perm.SuperAdmin {
		writeErr(w, http.StatusBadRequest, "locked", "Super Admin มีทุกสิทธิ์เสมอ แก้ไม่ได้")
		return
	}
	if err := in.clean(); err != nil {
		s.roleChanged(w, "update role", err)
		return
	}
	if !s.confirmCode(w, r, in.Code) {
		return
	}
	ctx := r.Context()
	var before []string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT permissions FROM roles WHERE id = $1 AND door = 'admin' FOR UPDATE`, id).Scan(&before); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE roles SET name = $2, description = $3, permissions = $4, updated_at = now() WHERE id = $1`,
			id, in.Name, in.Description, in.Permissions)
		return err
	})
	if !s.roleChanged(w, "update role", err) {
		return
	}
	added, removed := diff(before, in.Permissions)
	s.auditAs(r, "role_update", id, map[string]any{"name": in.Name, "added": added, "removed": removed})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /v1/admin/roles/{id}/delete {code}: only a role of our own that no
// account uses.
func (s *Server) adminDeleteRole(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) || !s.confirmCode(w, r, in.Code) {
		return
	}
	ctx := r.Context()
	var name string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var builtin bool
		if err := tx.QueryRow(ctx, `SELECT name, builtin FROM roles WHERE id = $1 AND door = 'admin' FOR UPDATE`, id).Scan(&name, &builtin); err != nil {
			return err
		}
		if builtin {
			return badInput{"Role ตั้งต้นของระบบลบไม่ได้"}
		}
		var users int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM admin_users WHERE role = $1`, id).Scan(&users); err != nil {
			return err
		}
		if users > 0 {
			return badInput{"ยังมีบัญชีใช้ Role นี้อยู่ ย้ายบัญชีไป Role อื่นก่อน (รวมบัญชีที่ปิดแล้ว)"}
		}
		_, err := tx.Exec(ctx, `DELETE FROM roles WHERE id = $1`, id)
		return err
	})
	if !s.roleChanged(w, "delete role", err) {
		return
	}
	s.auditAs(r, "role_delete", id, map[string]any{"name": name})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) roleChanged(w http.ResponseWriter, what string, err error) bool {
	msg, bad := asBadInput(err)
	switch {
	case err == nil:
		return true
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case errors.Is(err, pgx.ErrNoRows):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบ Role นี้")
	default:
		s.internal(w, what, err)
	}
	return false
}

// diff lists what b has that a does not, and the other way round.
func diff(a, b []string) (added, removed []string) {
	added, removed = []string{}, []string{}
	for _, x := range b {
		if !slices.Contains(a, x) {
			added = append(added, x)
		}
	}
	for _, x := range a {
		if !slices.Contains(b, x) {
			removed = append(removed, x)
		}
	}
	return
}
