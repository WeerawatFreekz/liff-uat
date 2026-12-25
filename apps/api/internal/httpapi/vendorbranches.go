package httpapi

// The shop's own hands on its branches: an approved shop opens a new one at
// once, and closes one for a while. A branch SLUXPOP closed is opened again by
// SLUXPOP only (paused_by_shop).

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const (
	maxShopBranches   = 50 // more than this: SLUXPOP adds them
	branchOpensPerDay = 20
	maxHours          = 100
)

type shopOwnBranch struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Place      string `json:"place"` // the mall or market it is in; "" = on its own
	Province   string `json:"province"`
	District   string `json:"district"`
	Floor      string `json:"floor"`
	Hours      string `json:"hours"` // "" = the shop's
	Code       string `json:"code"`
	Paused     bool   `json:"paused"`
	PausedNote string `json:"pausedNote"`
	ByShop     bool   `json:"byShop"`  // closed by the shop, which may open it again
	Coupons    int    `json:"coupons"` // being given out there now
}

// GET /v1/vendor/shops/{ws}/branches
func (s *Server) vendorBranches(w http.ResponseWriter, r *http.Request) {
	m, ctx := memberFrom(r), r.Context()
	var out struct {
		Hours    string          `json:"hours"` // the shop's
		Branches []shopOwnBranch `json:"branches"`
	}
	err := s.DB.QueryRow(ctx, `SELECT hours FROM workspaces WHERE id = $1`, m.Workspace).Scan(&out.Hours)
	if err == nil {
		out.Branches, err = s.shopBranches(ctx, m.Workspace)
	}
	if err != nil {
		s.internal(w, "shop branches", err)
		return
	}
	out.Branches = slices.DeleteFunc(out.Branches, func(b shopOwnBranch) bool { return !m.sees(b.ID) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) shopBranches(ctx context.Context, ws string) ([]shopOwnBranch, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT b.id::text, b.name, CASE WHEN p.kind = 'store' THEN '' ELSE p.name END, p.province, p.district, b.floor, b.hours, b.redeem_code,
		       b.paused_at IS NOT NULL, b.paused_note, b.paused_by_shop,
		       (SELECT count(*) FROM campaigns c WHERE c.workspace_id = b.workspace_id AND c.status = 'open' AND c.closes_at > now() AND `+nearBranch+`)::int
		FROM branches b JOIN places p ON p.id = b.place_id WHERE b.workspace_id = $1 ORDER BY b.created_at, b.name`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[shopOwnBranch])
}

// GET /v1/vendor/shops/{ws}/branches/options — the malls and markets.
func (s *Server) vendorBranchOptions(w http.ResponseWriter, r *http.Request) {
	places, _, err := s.shopPlaces(r.Context())
	if err != nil {
		s.internal(w, "branch options", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"places": places})
}

type newBranch struct {
	Name     string   `json:"name"`
	PlaceID  string   `json:"placeId"` // a mall or market of ours; "" = an address
	Mall     string   `json:"mall"`    // the name of one we do not have
	Floor    string   `json:"floor"`
	Province string   `json:"province"`
	District string   `json:"district"`
	Lat      *float64 `json:"lat"`
	Lng      *float64 `json:"lng"`
	Hours    string   `json:"hours"` // "" = the shop's
}

// branchText tidies a line of a branch; ok = short enough and plain text.
func branchText(p *string, most int) bool {
	*p = oneLine(*p)
	return utf8.RuneCountInString(*p) <= most && !strings.ContainsFunc(*p, unicode.IsControl) && !strings.ContainsAny(*p, markupChars)
}

// cleanBranchName: the app writes "สาขา" before a name, so it is not kept in it.
func cleanBranchName(p *string) string {
	ok := branchText(p, maxPlaceName)
	if short := strings.TrimSpace(strings.TrimPrefix(*p, "สาขา")); short != "" {
		*p = short
	}
	if !ok || *p == "" {
		return "กรุณาใส่ชื่อสาขา ไม่เกิน 80 ตัวอักษร"
	}
	return ""
}

// clean tidies the branch and says what is wrong with it, or "".
func (b *newBranch) clean() string {
	if msg := cleanBranchName(&b.Name); msg != "" {
		return msg
	}
	if !branchText(&b.Mall, maxPlaceName) || !branchText(&b.Floor, 40) {
		return "ข้อความเรื่องที่ตั้งยาวเกินไป หรือมีตัวอักษรที่ใช้ไม่ได้"
	}
	if !branchText(&b.Hours, maxHours) {
		return badHours
	}
	if b.PlaceID != "" {
		b.Mall, b.Province, b.District, b.Lat, b.Lng = "", "", "", nil, nil
		return ""
	}
	switch {
	case !isProvince(b.Province):
		return "กรุณาเลือกจังหวัด"
	case b.District == "":
		return "กรุณาเลือกเขตหรืออำเภอ"
	case badDistrict(b.Province, b.District, "") != "":
		return badDistrict(b.Province, b.District, "")
	case (b.Lat == nil) != (b.Lng == nil) || b.Lat != nil && !inThailand(*b.Lat, *b.Lng):
		return pinAbroad
	}
	return ""
}

const badHours = "เวลาเปิดปิดยาวได้ไม่เกิน 100 ตัวอักษร"

// POST /v1/vendor/shops/{ws}/branches — open for customers at once.
func (s *Server) vendorOpenBranch(w http.ResponseWriter, r *http.Request) {
	m, ctx := memberFrom(r), r.Context()
	var in newBranch
	if !readJSON(w, r, &in) {
		return
	}
	if m.Branches != nil {
		writeErr(w, http.StatusForbidden, "no_permission", onlyAllBranches)
		return
	}
	if msg := in.clean(); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if !s.allow(ctx, "rl:shopbranch:"+m.Workspace, branchOpensPerDay, 24*time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "วันนี้เปิดสาขาหลายครั้งแล้ว ลองใหม่พรุ่งนี้ หรือติดต่อทีมงาน SLUXPOP")
		return
	}
	var id string
	err := platform.WithWorkspace(ctx, s.DB, m.Workspace, func(tx pgx.Tx) error {
		var shop, shopCode string
		var have int
		// Locked, so two at once are counted.
		if err := tx.QueryRow(ctx, `SELECT name, redeem_code FROM workspaces WHERE id = $1 FOR UPDATE`, m.Workspace).Scan(&shop, &shopCode); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM branches WHERE workspace_id = $1`, m.Workspace).Scan(&have); err != nil {
			return err
		}
		if have >= maxShopBranches {
			return badInput{"เปิดเองได้ไม่เกิน 50 สาขา ติดต่อทีมงาน SLUXPOP เพื่อเพิ่มสาขา"}
		}
		place := in.PlaceID
		if place != "" {
			var ok bool
			err := tx.QueryRow(ctx, `SELECT kind IN ('mall', 'market') FROM places WHERE id::text = $1`, place).Scan(&ok)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if !ok {
				return badInput{"ไม่พบห้างหรือตลาดนี้ กรุณาเลือกใหม่"}
			}
		} else {
			// Its own place, as a shop on the street has. A mall we do not have
			// is only words of the shop's: it stays in the log for SLUXPOP.
			a := adminApplication{}
			a.ShopName, a.Lat, a.Lng = shop, in.Lat, in.Lng
			var err error
			if place, err = newStorePlace(ctx, tx, a, whereabouts{Province: in.Province, District: in.District}, ""); err != nil {
				return err
			}
		}
		code := randomCode(6)
		for code == shopCode {
			code = randomCode(6)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO branches (workspace_id, place_id, name, redeem_code, floor, hours)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`, m.Workspace, place, in.Name, code, in.Floor, in.Hours).Scan(&id); err != nil {
			return err
		}
		return joinCoupons(ctx, tx, m.Workspace, id)
	})
	if !s.branchSaved(w, "open branch", err) {
		return
	}
	s.shopChanged()
	s.shopLog(r, m, "shop.branch_open", "branch", id, activity.OK, "", map[string]any{"name": in.Name, "placeId": in.PlaceID, "mall": in.Mall, "province": in.Province})
	s.replyBranch(w, r, id, http.StatusCreated)
}

const onlyAllBranches = "ต้องเป็นคนที่ดูแลทุกสาขาของร้าน จึงจะทำรายการนี้ได้"

// PATCH /v1/vendor/shops/{ws}/branches/{id} {name, hours, paused} — what is given.
func (s *Server) vendorChangeBranch(w http.ResponseWriter, r *http.Request) {
	m, ctx, id := memberFrom(r), r.Context(), r.PathValue("id")
	var in struct {
		Name   *string `json:"name"`
		Hours  *string `json:"hours"`
		Paused *bool   `json:"paused"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name != nil {
		if msg := cleanBranchName(in.Name); msg != "" {
			writeErr(w, http.StatusBadRequest, "bad_request", msg)
			return
		}
	}
	if in.Hours != nil && !branchText(in.Hours, maxHours) {
		writeErr(w, http.StatusBadRequest, "bad_request", badHours)
		return
	}
	if !m.sees(id) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสาขานี้")
		return
	}
	turned := false
	err := platform.WithWorkspace(ctx, s.DB, m.Workspace, func(tx pgx.Tx) error {
		var paused, byShop bool
		if err := tx.QueryRow(ctx, `SELECT paused_at IS NOT NULL, paused_by_shop FROM branches WHERE id = $1 AND workspace_id = $2 FOR UPDATE`,
			id, m.Workspace).Scan(&paused, &byShop); err != nil {
			return err
		}
		if turned = in.Paused != nil && *in.Paused != paused; turned {
			if paused && !byShop {
				return badInput{"ทีมงาน SLUXPOP ปิดสาขานี้ไว้ ติดต่อทีมงานเพื่อเปิดอีกครั้ง"}
			}
			if _, err := tx.Exec(ctx, `UPDATE branches SET paused_at = CASE WHEN $2 THEN now() END, paused_note = CASE WHEN $2 THEN 'ร้านปิดเอง' ELSE '' END,
				paused_by_shop = $2 WHERE id = $1`, id, *in.Paused); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE branches SET name = COALESCE($2, name), hours = COALESCE($3, hours) WHERE id = $1`, id, in.Name, in.Hours)
		return err
	})
	if !s.branchSaved(w, "change branch", err) {
		return
	}
	s.shopChanged()
	if in.Name != nil || in.Hours != nil {
		s.shopLog(r, m, "shop.branch_update", "branch", id, activity.OK, "", map[string]any{"name": in.Name, "hours": in.Hours})
	}
	if turned {
		action := "shop.branch_resume"
		if *in.Paused {
			action = "shop.branch_pause"
		}
		s.shopLog(r, m, action, "branch", id, activity.OK, "", nil)
	}
	s.replyBranch(w, r, id, http.StatusOK)
}

func (s *Server) branchSaved(w http.ResponseWriter, what string, err error) bool {
	msg, bad := asBadInput(err)
	switch {
	case err == nil:
		return true
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีสาขาชื่อนี้แล้ว ใช้ชื่ออื่น")
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสาขานี้")
	default:
		s.internal(w, what, err)
	}
	return false
}

func (s *Server) replyBranch(w http.ResponseWriter, r *http.Request, id string, status int) {
	m := memberFrom(r)
	list, err := s.shopBranches(r.Context(), m.Workspace)
	if err != nil {
		s.internal(w, "read branch", err)
		return
	}
	for _, b := range list {
		if b.ID == id {
			if !m.Perms.Has(perm.ShopBranches) {
				b.Code = ""
			}
			writeJSON(w, status, b)
			return
		}
	}
	writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสาขานี้")
}

// shopChanged: what customers see of shops is read again.
func (s *Server) shopChanged() {
	s.pages.forget()
	s.home.forget()
	s.search.forget()
}

// joinCoupons: a new branch takes the coupons that work at every branch.
func joinCoupons(ctx context.Context, tx pgx.Tx, ws, branch string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO campaign_branches (campaign_id, branch_id, workspace_id)
		SELECT id, $2, workspace_id FROM campaigns WHERE workspace_id = $1 AND every_branch AND NOT branch_quota AND closes_at > now()
		ON CONFLICT DO NOTHING`, ws, branch); err != nil {
		return err
	}
	return syncProvinces(ctx, tx, ws)
}
