package httpapi

// How coupons are confirmed, per branch (part 4): by scan, by branch code, by
// the shop's code, by an Admin. From those numbers, checks that point at a
// branch worth a look: codes only and no scans, many uses undone, many coupons
// running out unused, many wrong codes. An Admin closes a check with a note.

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// usageRow: one branch of one shop. Branch "" = coupons not tied to a branch
// (the main branch).
type usageRow struct {
	WorkspaceID string         `json:"workspaceId"`
	Shop        string         `json:"shop"`
	BranchID    string         `json:"branchId"`
	Branch      string         `json:"branch"`
	Used        int            `json:"used"`
	Methods     map[string]int `json:"methods"` // scan, branch_code, shop_code, tap, self, admin, …
	Undone      int            `json:"undone"`
	TimedOut    int            `json:"timedOut"`
}

func usageDays(r *http.Request) int {
	switch r.URL.Query().Get("days") {
	case "1":
		return 1
	case "7":
		return 7
	case "90":
		return 90
	}
	return 30
}

// usage reads the numbers since a time; ws "" = every shop.
func (s *Server) usage(ctx context.Context, ws string, since time.Time) ([]usageRow, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT u.workspace_id::text, w.name, COALESCE(u.branch_id::text, ''), COALESCE(b.name, ''), u.method, u.used, u.undone, u.timed_out
		FROM usage_by_branch($1, now(), NULLIF($2, '')::uuid) u
		JOIN workspaces w ON w.id = u.workspace_id LEFT JOIN branches b ON b.id = u.branch_id`, since, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byKey := map[string]*usageRow{}
	var order []string
	for rows.Next() {
		var wsID, shop, branchID, branch, method string
		var used, undone, timedOut int
		if err := rows.Scan(&wsID, &shop, &branchID, &branch, &method, &used, &undone, &timedOut); err != nil {
			return nil, err
		}
		k := wsID + "|" + branchID
		u := byKey[k]
		if u == nil {
			u = &usageRow{WorkspaceID: wsID, Shop: shop, BranchID: branchID, Branch: branch, Methods: map[string]int{}}
			byKey[k] = u
			order = append(order, k)
		}
		if method != "" || used > 0 {
			if method == "" {
				method = "tap" // events from before methods were kept
			}
			u.Methods[method] += used
			u.Used += used
		}
		u.Undone += undone
		u.TimedOut += timedOut
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]usageRow, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Shop != out[j].Shop {
			return out[i].Shop < out[j].Shop
		}
		if (out[i].BranchID == "") != (out[j].BranchID == "") {
			return out[i].BranchID == ""
		}
		return out[i].Branch < out[j].Branch
	})
	return out, nil
}

// GET /v1/vendor/shops/{ws}/usage?days=1|7|30|90 -> how coupons were confirmed
// at the branches the member sees.
func (s *Server) vendorUsage(w http.ResponseWriter, r *http.Request) {
	m := memberFrom(r)
	days := usageDays(r)
	all, err := s.usage(r.Context(), m.Workspace, time.Now().AddDate(0, 0, -days))
	if err != nil {
		s.internal(w, "vendor usage", err)
		return
	}
	out := []usageRow{}
	for _, u := range all {
		if m.seesUse(u.BranchID) {
			out = append(out, u)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "branches": out})
}

// usageCheck: something about a branch that is worth a look.
type usageCheck struct {
	WorkspaceID string `json:"workspaceId"`
	Shop        string `json:"shop"`
	BranchID    string `json:"branchId"`
	Branch      string `json:"branch"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Detail      string `json:"detail"`
}

// When a check shows. Small numbers say nothing, so each has a floor.
const (
	checkMinUses     = 20 // codes only: at least this many uses
	checkMinUndone   = 3  // undone: at least this many, and 10% of uses
	checkMinTimedOut = 10 // ran out: at least this many, and 40% of claims that ended
	checkMinWrong    = 30 // wrong codes over the time
)

func usageChecks(rows []usageRow, wrong map[string]int, shops map[string]string) []usageCheck {
	var out []usageCheck
	for _, u := range rows {
		add := func(kind, title, detail string) {
			out = append(out, usageCheck{WorkspaceID: u.WorkspaceID, Shop: u.Shop, BranchID: u.BranchID, Branch: u.Branch,
				Kind: kind, Title: title, Detail: detail})
		}
		codes := u.Methods["branch_code"] + u.Methods["shop_code"]
		if u.Used >= checkMinUses && codes == u.Used {
			add("code_only", "กรอกรหัสทุกครั้ง ไม่มีการสแกนเลย",
				"ใช้ "+strconv.Itoa(u.Used)+" ครั้ง กรอกรหัสทั้งหมด รหัสสาขาอาจหลุดไปถึงลูกค้า ลองถามร้าน หรือเปลี่ยนรหัสสาขา")
		}
		if u.Undone >= checkMinUndone && u.Undone*10 >= u.Used {
			add("undo_high", "ยกเลิกการใช้บ่อย", "ยกเลิก "+strconv.Itoa(u.Undone)+" ครั้ง จากที่ใช้ "+strconv.Itoa(u.Used)+" ครั้ง")
		}
		if u.TimedOut >= checkMinTimedOut && u.TimedOut*100 >= 40*(u.TimedOut+u.Used) {
			add("timed_out_high", "คูปองหมดเวลาเยอะผิดปกติ",
				"หมดเวลาโดยไม่ได้ใช้ "+strconv.Itoa(u.TimedOut)+" ใบ ใช้แล้ว "+strconv.Itoa(u.Used)+" ใบ ลูกค้าอาจมาแล้วใช้ไม่ได้ หรือเวลาใช้สั้นไป")
		}
	}
	for ws, n := range wrong {
		if n >= checkMinWrong {
			out = append(out, usageCheck{WorkspaceID: ws, Shop: shops[ws], Kind: "wrong_code", Title: "กรอกรหัสผิดบ่อย",
				Detail: "กรอกรหัสผิด " + strconv.Itoa(n) + " ครั้ง อาจมีคนเดารหัส หรือพนักงานจำรหัสผิด"})
		}
	}
	return out
}

type usageReview struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Shop        string    `json:"shop"`
	BranchID    string    `json:"branchId"`
	Branch      string    `json:"branch"`
	Kind        string    `json:"kind"`
	Note        string    `json:"note"`
	ClosedBy    string    `json:"closedBy"`
	ClosedAt    time.Time `json:"closedAt"`
}

// GET /v1/admin/usage?days=7|30|90 -> numbers per branch, checks still open,
// and checks closed lately.
func (s *Server) adminUsage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	days := usageDays(r)
	since := time.Now().AddDate(0, 0, -days)
	rows, err := s.usage(ctx, "", since)
	if err != nil {
		s.internal(w, "usage", err)
		return
	}
	wrong := map[string]int{}
	shops := map[string]string{}
	var reviews []usageReview
	err = func() error {
		q, err := s.DB.Query(ctx, `SELECT m.workspace_id::text, w.name, sum(m.n)::int FROM redeem_misses m JOIN workspaces w ON w.id = m.workspace_id
			WHERE m.kind = 'wrong_code' AND m.day >= ($1 AT TIME ZONE 'Asia/Bangkok')::date GROUP BY 1, 2`, since)
		if err != nil {
			return err
		}
		for q.Next() {
			var ws, name string
			var n int
			if err := q.Scan(&ws, &name, &n); err != nil {
				q.Close()
				return err
			}
			wrong[ws], shops[ws] = n, name
		}
		q.Close()
		q, err = s.DB.Query(ctx, `SELECT v.id::text, v.workspace_id::text, w.name, COALESCE(v.branch_id::text, ''), COALESCE(b.name, ''),
			v.kind, v.note, v.closed_by, v.closed_at
			FROM usage_reviews v JOIN workspaces w ON w.id = v.workspace_id LEFT JOIN branches b ON b.id = v.branch_id
			WHERE v.closed_at >= now() - interval '90 days' ORDER BY v.closed_at DESC LIMIT 100`)
		if err != nil {
			return err
		}
		reviews, err = pgx.CollectRows(q, pgx.RowToStructByPos[usageReview])
		return err
	}()
	if err != nil {
		s.internal(w, "usage checks", err)
		return
	}
	// A check closed within the time shown stays closed.
	closed := map[string]bool{}
	for _, v := range reviews {
		if v.ClosedAt.After(since) {
			closed[v.WorkspaceID+"|"+v.BranchID+"|"+v.Kind] = true
		}
	}
	open := []usageCheck{}
	for _, c := range usageChecks(rows, wrong, shops) {
		if !closed[c.WorkspaceID+"|"+c.BranchID+"|"+c.Kind] {
			open = append(open, c)
		}
	}
	sort.Slice(open, func(i, j int) bool { return open[i].Shop+open[i].Branch < open[j].Shop+open[j].Branch })
	if reviews == nil {
		reviews = []usageReview{}
	}
	if rows == nil {
		rows = []usageRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "branches": rows, "checks": open, "reviews": reviews})
}

var checkKinds = map[string]bool{"code_only": true, "undo_high": true, "timed_out_high": true, "wrong_code": true}

// POST /v1/admin/usage/reviews {"workspaceId", "branchId", "kind", "note"}:
// close a check with what was found.
func (s *Server) adminCloseReview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		WorkspaceID string `json:"workspaceId"`
		BranchID    string `json:"branchId"`
		Kind        string `json:"kind"`
		Note        string `json:"note"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Note = strings.Join(strings.Fields(in.Note), " ")
	if n := utf8.RuneCountInString(in.Note); n < 3 || n > 500 || !checkKinds[in.Kind] {
		writeErr(w, http.StatusBadRequest, "bad_request", "บันทึกผลที่ตรวจ 3–500 ตัวอักษร")
		return
	}
	a := adminFrom(r)
	var id string
	err := s.DB.QueryRow(r.Context(), `INSERT INTO usage_reviews (workspace_id, branch_id, kind, note, closed_by)
		SELECT w.id, b.id, $3, $4, $5 FROM workspaces w LEFT JOIN branches b ON b.id::text = NULLIF($2, '') AND b.workspace_id = w.id
		WHERE w.id::text = $1 AND ($2 = '' OR b.id IS NOT NULL) RETURNING id::text`,
		in.WorkspaceID, in.BranchID, in.Kind, in.Note, a.Email).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านหรือสาขานี้")
		return
	case err != nil:
		s.internal(w, "close review", err)
		return
	}
	s.auditAs(r, "usage_review_close", id, map[string]any{"workspace": in.WorkspaceID, "branch": in.BranchID, "kind": in.Kind, "note": in.Note})
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}
