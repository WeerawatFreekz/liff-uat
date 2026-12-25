package httpapi

// Coupons an approved shop makes and looks after by itself. They are given
// out at once. Once a customer has one, what it promises stays: the shop can
// change its name and picture, add seats, let it run longer, or stop giving
// it out. One SLUXPOP stopped is started again by SLUXPOP only (shop_stopped).

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const (
	maxShopCoupons    = 100 // given out at the same time
	shopCouponsPerDay = 60
	maxShopTitle      = 120
	maxShopText       = 2000
	maxShopAnswers    = 8 << 10
	couponLongest     = 370 * 24 * time.Hour
)

type ownCoupon struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Conditions  string          `json:"conditions"`
	ImageURL    string          `json:"imageUrl"`
	I18n        translations    `json:"i18n"`
	Capacity    int             `json:"capacity"`
	Granted     int             `json:"granted"`
	Redeemed    int             `json:"redeemed"`
	OpensAt     time.Time       `json:"opensAt"`
	ClosesAt    time.Time       `json:"closesAt"`
	State       string          `json:"state"`       // on | soon | full | stopped (by the shop) | held (by SLUXPOP) | ended
	Started     bool            `json:"started"`     // someone has had one: the offer is fixed
	SeatsFixed  bool            `json:"seatsFixed"`  // seats per branch or codes of the shop's own: SLUXPOP adds them
	EveryBranch bool            `json:"everyBranch"` // and those opened later
	Branches    []string        `json:"branchNames"` // names; empty = not tied to branches
	Answers     json.RawMessage `json:"answers"`     // null = made by SLUXPOP

	branchIDs []string
}

const shopCouponSQL = `SELECT c.id::text, c.title, c.description, c.conditions, c.image_url, c.i18n, c.capacity, c.granted_count,
	(SELECT count(*) FROM claims x WHERE x.campaign_id = c.id AND x.redeemed_at IS NOT NULL)::int, c.opens_at, c.closes_at,
	CASE WHEN c.closes_at <= now() THEN 'ended' WHEN c.shop_stopped THEN 'stopped' WHEN c.status = 'closed' THEN 'held'
	     WHEN c.granted_count >= c.capacity THEN 'full' WHEN c.opens_at > now() THEN 'soon' ELSE 'on' END,
	c.granted_count + c.released_count > 0, c.branch_quota OR c.code_mode = 'import', c.every_branch,
	ARRAY(SELECT b.name FROM campaign_branches cb JOIN branches b ON b.id = cb.branch_id WHERE cb.campaign_id = c.id ORDER BY b.created_at),
	c.shop_answers,
	ARRAY(SELECT cb.branch_id::text FROM campaign_branches cb WHERE cb.campaign_id = c.id)
	FROM campaigns c WHERE c.workspace_id = $1 AND c.status <> 'draft' `

func (s *Server) loadShopCoupons(ctx context.Context, ws, where string, args ...any) (list []ownCoupon, err error) {
	err = platform.WithWorkspace(ctx, s.DB, ws, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, shopCouponSQL+where, append([]any{ws}, args...)...)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ownCoupon, error) {
			var c ownCoupon
			return c, r.Scan(&c.ID, &c.Title, &c.Description, &c.Conditions, &c.ImageURL, &c.I18n, &c.Capacity, &c.Granted, &c.Redeemed,
				&c.OpensAt, &c.ClosesAt, &c.State, &c.Started, &c.SeatsFixed, &c.EveryBranch, &c.Branches, &c.Answers, &c.branchIDs)
		})
		return err
	})
	for i := range list {
		if queued, _ := s.pressed(ctx, list[i].ID); queued { // in the queue, not yet decided
			list[i].Started = true
		}
	}
	return list, err
}

// pressed: someone has pressed for this coupon.
func (s *Server) pressed(ctx context.Context, id string) (bool, error) {
	n, err := s.Redis.Exists(ctx, "q:{"+id+"}:seq").Result()
	return n > 0, err
}

// GET /v1/vendor/shops/{ws}/coupons — and what the questions need to know.
func (s *Server) vendorCoupons(w http.ResponseWriter, r *http.Request) {
	m, ctx := memberFrom(r), r.Context()
	var out struct {
		Coupons  []ownCoupon `json:"coupons"`
		Branches []branchRef `json:"branches"` // open ones, first opened first
		Name     string      `json:"name"`
		Category string      `json:"category"`
		Full     bool        `json:"full"`   // the shop takes no new claims: its free time or claims are used up
		Upload   bool        `json:"upload"` // pictures can be uploaded
	}
	out.Upload = s.Images != nil
	list, err := s.loadShopCoupons(ctx, m.Workspace, `ORDER BY c.closes_at <= now(), c.created_at DESC LIMIT 200`)
	if err == nil {
		err = s.DB.QueryRow(ctx, `SELECT w.name, w.category, `+shopFullSQL+` FROM workspaces w WHERE w.id = $1`, m.Workspace).Scan(&out.Name, &out.Category, &out.Full)
	}
	if err == nil {
		out.Branches, err = openBranches(ctx, s.DB, m.Workspace)
	}
	if err != nil {
		s.internal(w, "shop coupons", err)
		return
	}
	out.Coupons = slices.DeleteFunc(list, func(c ownCoupon) bool {
		return len(c.branchIDs) > 0 && !slices.ContainsFunc(c.branchIDs, m.sees)
	})
	if out.Coupons == nil {
		out.Coupons = []ownCoupon{}
	}
	out.Branches = slices.DeleteFunc(out.Branches, func(b branchRef) bool { return !m.sees(b.ID) })
	writeJSON(w, http.StatusOK, out)
}

func openBranches(ctx context.Context, db querier, ws string) ([]branchRef, error) {
	rows, err := db.Query(ctx, `SELECT id::text, name FROM branches WHERE workspace_id = $1 AND paused_at IS NULL ORDER BY created_at, name`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[branchRef])
}

// POST /v1/vendor/shops/{ws}/coupons/images {"data": "<base64>"}
func (s *Server) vendorCouponPicture(w http.ResponseWriter, r *http.Request) {
	s.takePicture(w, r, "rl:shopcouponpic:"+memberFrom(r).Workspace)
}

// shopCouponInput: only what a shop decides. The rest is the usual.
type shopCouponInput struct {
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	Conditions   string          `json:"conditions"`
	ImageURL     string          `json:"imageUrl"`
	I18n         translations    `json:"i18n"`
	Capacity     int             `json:"capacity"`
	OpensAt      time.Time       `json:"opensAt"` // past = now
	ClosesAt     time.Time       `json:"closesAt"`
	UseMinutes   int             `json:"useMinutes"`   // after claiming; 0 = until it closes
	UseBy        string          `json:"useBy"`        // staff | self | web
	TimerMinutes int             `json:"timerMinutes"` // self: after "use this coupon"
	UseURL       string          `json:"useUrl"`       // web
	BranchIDs    []string        `json:"branchIds"`    // empty = every branch, and those opened later
	Answers      json.RawMessage `json:"answers"`
}

// campaign turns it into a coupon as the Admin form makes them, or says what is wrong.
func (in *shopCouponInput) campaign(s *Server, now time.Time) (*newCampaign, string) {
	in.Title = oneLine(in.Title)
	in.Description, in.Conditions = strings.TrimSpace(in.Description), strings.TrimSpace(in.Conditions)
	if !in.OpensAt.After(now) {
		in.OpensAt = now
	}
	long := func(t string, n int) bool { return utf8.RuneCountInString(t) > n }
	switch {
	case in.Title == "" || long(in.Title, maxShopTitle):
		return nil, "ชื่อคูปองต้องยาว 1–120 ตัวอักษร"
	case long(in.Description, maxShopText) || long(in.Conditions, maxShopText):
		return nil, "ข้อความยาวเกินไป"
	case in.Capacity < 1 || in.Capacity > maxPoolCodes:
		return nil, "จำนวนสิทธิ์ต้องอยู่ระหว่าง 1–100,000"
	case !in.ClosesAt.After(in.OpensAt):
		return nil, "วันสิ้นสุดต้องอยู่หลังวันเริ่มแจก"
	case in.OpensAt.Sub(now) > couponLongest || in.ClosesAt.Sub(in.OpensAt) > couponLongest:
		return nil, "ตั้งเวลาล่วงหน้าและแจกได้ไม่เกิน 1 ปี"
	case in.UseMinutes < 0 || in.UseMinutes > 366*1440:
		return nil, "เวลาหลังกดรับต้องไม่เกิน 1 ปี"
	case s.Images != nil && in.ImageURL == "":
		return nil, "กรุณาเลือกรูปคูปอง"
	case len(in.Answers) == 0 || len(in.Answers) > maxShopAnswers || in.Answers[0] != '{':
		return nil, "ข้อมูลไม่ถูกต้อง"
	}
	c := &newCampaign{Title: in.Title, Description: in.Description, Conditions: in.Conditions, ImageURL: in.ImageURL, I18n: in.I18n,
		Capacity: in.Capacity, OpensAt: in.OpensAt, ClosesAt: in.ClosesAt, UseMinutes: in.UseMinutes}
	mode, timer := "qr", 0
	switch in.UseBy {
	case "staff":
	case "self":
		if timer = in.TimerMinutes; timer < 1 {
			return nil, "เวลาหลังกดใช้ต้องอยู่ระหว่าง 1 ถึง 1,440 นาที"
		}
	case "web":
		mode, c.UseURL = "link", &in.UseURL
	default:
		return nil, "กรุณาเลือกวิธีใช้คูปอง"
	}
	c.UseMode, c.TimerMinutes = &mode, &timer
	for _, w := range in.I18n {
		if long(w.Title, maxShopTitle) || long(w.Description, maxShopText) || long(w.Conditions, maxShopText) {
			return nil, "ข้อความภาษาอื่นยาวเกินไป"
		}
	}
	return c, c.check(s)
}

const askWebsite = "ทีมงาน SLUXPOP ต้องอนุมัติเว็บไซต์นี้ก่อน ติดต่อทีมงาน หรือเลือกวิธีใช้แบบอื่นไปก่อน"

// POST /v1/vendor/shops/{ws}/coupons, PUT .../coupons/{id} — a new coupon, or
// the whole of one no customer has yet.
func (s *Server) vendorSaveCoupon(w http.ResponseWriter, r *http.Request) {
	m, ctx, id := memberFrom(r), r.Context(), r.PathValue("id")
	var in shopCouponInput
	if !readJSON(w, r, &in) {
		return
	}
	bad := func(msg string) { writeErr(w, http.StatusBadRequest, "bad_request", msg) }
	if m.Branches != nil {
		writeErr(w, http.StatusForbidden, "no_permission", onlyAllBranches)
		return
	}
	c, msg := in.campaign(s, time.Now())
	if msg != "" {
		bad(msg)
		return
	}
	var err error
	if c.useMode, c.useURL, msg, err = s.cleanUse(ctx, c.useSettings, "qr", ""); err != nil {
		s.internal(w, "link domains", err)
		return
	} else if msg != "" {
		if strings.HasPrefix(msg, "โดเมน ") {
			msg = askWebsite
		}
		bad(msg)
		return
	}
	isNew := id == ""
	if isNew && !s.allow(ctx, "rl:shopcoupon:"+m.Workspace, shopCouponsPerDay, 24*time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "วันนี้สร้างคูปองหลายใบแล้ว ลองใหม่พรุ่งนี้")
		return
	}
	if !isNew {
		if pressed, err := s.pressed(ctx, id); err != nil {
			s.internal(w, "coupon pressed", err)
			return
		} else if pressed {
			writeErr(w, http.StatusConflict, "already_started", couponFixed)
			return
		}
	}
	err = platform.WithWorkspace(ctx, s.DB, m.Workspace, func(tx pgx.Tx) error {
		// Locked: a branch opened or another coupon made just now is seen.
		if err := tx.QueryRow(ctx, `SELECT category FROM workspaces WHERE id = $1 FOR UPDATE`, m.Workspace).Scan(&c.Category); err != nil {
			return err
		}
		open, err := openBranches(ctx, tx, m.Workspace)
		if err != nil {
			return err
		}
		if len(open) == 0 {
			return badInput{"ต้องมีสาขาที่เปิดอยู่อย่างน้อย 1 สาขา จึงจะแจกคูปองได้"}
		}
		ids := in.BranchIDs
		for _, b := range ids {
			if !slices.ContainsFunc(open, func(o branchRef) bool { return o.ID == b }) {
				return badInput{"มีสาขาที่ปิดอยู่หรือไม่พบ กรุณาเลือกสาขาใหม่"}
			}
		}
		if len(ids) == 0 { // every branch, also those closed for now
			rows, err := tx.Query(ctx, `SELECT id::text FROM branches WHERE workspace_id = $1`, m.Workspace)
			if err != nil {
				return err
			}
			if ids, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
				return err
			}
		}
		c.Branches = nil
		for _, b := range ids {
			c.Branches = append(c.Branches, branchChoice{ID: b})
		}
		if _, _, msg := branchSeats(c.Branches); msg != "" { // the same one twice
			return badInput{msg}
		}
		if isNew {
			var live int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM campaigns WHERE workspace_id = $1 AND status = 'open' AND closes_at > now()`, m.Workspace).Scan(&live); err != nil {
				return err
			}
			if live >= maxShopCoupons {
				return badInput{"แจกพร้อมกันได้ไม่เกิน 100 คูปอง หยุดแจกใบเก่าก่อน"}
			}
			if id, err = c.insert(ctx, tx, m.Workspace); err != nil {
				return err
			}
		} else if err := c.replace(ctx, tx, m.Workspace, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE campaigns SET shop_answers = $2, every_branch = $3 WHERE id = $1`, id, in.Answers, len(in.BranchIDs) == 0); err != nil {
			return err
		}
		return c.pool(ctx, tx, m.Workspace, id)
	})
	if !s.couponSaved(w, "save shop coupon", err) {
		return
	}
	s.forgetCampaign(ctx, id)
	s.shopChanged()
	action, status := "shop.coupon_update", http.StatusOK
	if isNew {
		action, status = "shop.coupon_create", http.StatusCreated
	}
	s.shopLog(r, m, action, "campaign", id, activity.OK, "", map[string]any{"title": in.Title, "capacity": in.Capacity, "closesAt": in.ClosesAt, "useBy": in.UseBy})
	s.replyCoupon(w, r, id, status)
}

const couponFixed = "มีลูกค้ารับคูปองนี้แล้ว เปลี่ยนข้อเสนอหรือเงื่อนไขไม่ได้ ใช้เป็นต้นแบบแล้วทำใบใหม่แทน"

var errCouponFixed = errors.New("coupon already claimed")

// replace writes a checked coupon over one the shop made and nobody has.
func (c *newCampaign) replace(ctx context.Context, tx pgx.Tx, ws, id string) error {
	var own, taken bool
	if err := tx.QueryRow(ctx, `SELECT shop_answers IS NOT NULL AND code_mode = 'random', granted_count + released_count > 0
		FROM campaigns WHERE id = $1 AND workspace_id = $2 AND closes_at > now() FOR UPDATE`, id, ws).Scan(&own, &taken); err != nil {
		return err
	}
	if !own {
		return badInput{"ทีมงาน SLUXPOP ทำคูปองนี้ให้ ติดต่อทีมงานเพื่อแก้ไข"}
	}
	if taken {
		return errCouponFixed
	}
	if _, err := tx.Exec(ctx, `UPDATE campaigns SET title = $2, description = $3, conditions = $4, image_url = $5, i18n = COALESCE($6::jsonb, '{}'),
		capacity = $7, opens_at = CASE WHEN $8 <= now() THEN LEAST(opens_at, $8) ELSE $8 END, closes_at = $9, use_minutes = NULLIF($10::int, 0),
		use_mode = $11, use_url = $12, timer_minutes = NULLIF($13::int, 0), code_prefix = $14, code_length = $15
		WHERE id = $1`, id, c.Title, c.Description, c.Conditions, c.ImageURL, c.I18n, c.Capacity, c.OpensAt, c.ClosesAt, c.UseMinutes,
		c.useMode, c.useURL, c.TimerMinutes, c.prefix, c.length); err != nil {
		return err
	}
	return setBranches(ctx, tx, ws, id, c.Branches, false)
}

// PATCH /v1/vendor/shops/{ws}/coupons/{id} — what can change while customers have it.
func (s *Server) vendorChangeCoupon(w http.ResponseWriter, r *http.Request) {
	m, ctx, id := memberFrom(r), r.Context(), r.PathValue("id")
	var in struct {
		Title    *string           `json:"title"`
		Titles   map[string]string `json:"titles"` // in other languages; "" = none
		ImageURL *string           `json:"imageUrl"`
		AddSeats int               `json:"addSeats"`
		ClosesAt *time.Time        `json:"closesAt"` // later than now
		Stopped  *bool             `json:"stopped"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	bad := func(msg string) { writeErr(w, http.StatusBadRequest, "bad_request", msg) }
	if m.Branches != nil {
		writeErr(w, http.StatusForbidden, "no_permission", onlyAllBranches)
		return
	}
	if in.Title != nil {
		if *in.Title = oneLine(*in.Title); *in.Title == "" || utf8.RuneCountInString(*in.Title) > maxShopTitle {
			bad("ชื่อคูปองต้องยาว 1–120 ตัวอักษร")
			return
		}
	}
	for lang, t := range in.Titles {
		if in.Titles[lang] = oneLine(t); languages[lang] == "" || utf8.RuneCountInString(t) > maxShopTitle {
			bad("ชื่อภาษาอื่นยาวเกินไป")
			return
		}
	}
	switch {
	case in.ImageURL != nil && (*in.ImageURL == "" || !s.validImageURL(*in.ImageURL)):
		bad(s.imageURLMessage())
		return
	case in.AddSeats < 0 || in.AddSeats > maxPoolCodes:
		bad("จำนวนที่เพิ่มต้องอยู่ระหว่าง 1–100,000 สิทธิ์")
		return
	case in.ClosesAt != nil && in.ClosesAt.Sub(time.Now()) > couponLongest:
		bad("ขยายได้ไม่เกิน 1 ปีจากวันนี้")
		return
	}
	var seats int
	var closes time.Time
	turned := false
	was := ""
	err := platform.WithWorkspace(ctx, s.DB, m.Workspace, func(tx pgx.Tx) error {
		var tr translations
		var stopped, closed, fixed bool
		var mode, prefix string
		var length int
		if err := tx.QueryRow(ctx, `SELECT title, i18n, capacity, closes_at, shop_stopped, status = 'closed', branch_quota OR code_mode = 'import', code_mode, code_prefix, code_length
			FROM campaigns WHERE id = $1 AND workspace_id = $2 AND status <> 'draft' FOR UPDATE`, id, m.Workspace).
			Scan(&was, &tr, &seats, &closes, &stopped, &closed, &fixed, &mode, &prefix, &length); err != nil {
			return err
		}
		if !closes.After(time.Now()) {
			return badInput{"คูปองนี้หมดเขตแล้ว ใช้เป็นต้นแบบแล้วทำใบใหม่แทน"}
		}
		if turned = in.Stopped != nil && *in.Stopped != closed; turned {
			if closed && !stopped {
				return badInput{"ทีมงาน SLUXPOP หยุดคูปองนี้ไว้ ติดต่อทีมงานเพื่อแจกต่อ"}
			}
			if _, err := tx.Exec(ctx, `UPDATE campaigns SET shop_stopped = $2, status = CASE WHEN $2 THEN 'closed' ELSE 'open' END WHERE id = $1`, id, *in.Stopped); err != nil {
				return err
			}
		}
		if in.AddSeats > 0 {
			if fixed {
				return badInput{"คูปองนี้แบ่งสิทธิ์รายสาขาหรือใช้รหัสของร้านเอง ติดต่อทีมงานเพื่อเพิ่มสิทธิ์"}
			}
			if seats += in.AddSeats; seats > maxPoolCodes {
				return badInput{"คูปองหนึ่งใบมีได้ไม่เกิน 100,000 สิทธิ์"}
			}
			if mode == "random" {
				if err := fillPool(ctx, tx, id, m.Workspace, prefix, length, seats); err != nil {
					return err
				}
			}
		}
		if in.ClosesAt != nil {
			if in.ClosesAt.Before(closes) {
				return badInput{"เลือกวันหลังวันหมดเขตเดิม ถ้าอยากจบเร็วขึ้น ให้กดหยุดแจก"}
			}
			closes = *in.ClosesAt
		}
		if tr == nil {
			tr = translations{}
		}
		for lang, t := range in.Titles {
			v := tr[lang]
			v.Title = t
			if tr[lang] = v; v == (words{}) {
				delete(tr, lang)
			}
		}
		_, err := tx.Exec(ctx, `UPDATE campaigns SET title = COALESCE($2, title), i18n = $3::jsonb, image_url = COALESCE($4, image_url), capacity = $5, closes_at = $6 WHERE id = $1`,
			id, in.Title, tr, in.ImageURL, seats, closes)
		return err
	})
	if !s.couponSaved(w, "change shop coupon", err) {
		return
	}
	if in.AddSeats > 0 || in.ClosesAt != nil {
		if err := s.Queue.Reopen(ctx, id, seats, closes); err != nil {
			s.Log.ErrorContext(ctx, "reopen coupon", "err", err, "campaign", id)
		}
	}
	s.forgetCampaign(ctx, id)
	s.shopChanged()
	detail := map[string]any{}
	if in.Title != nil && *in.Title != was {
		detail["title"], detail["titleWas"] = *in.Title, was
	}
	if in.Titles != nil {
		detail["i18n"] = true
	}
	if in.ImageURL != nil {
		detail["image"] = true
	}
	if in.AddSeats > 0 {
		detail["addSeats"], detail["capacity"] = in.AddSeats, seats
	}
	if in.ClosesAt != nil {
		detail["closesAt"] = closes
	}
	if len(detail) > 0 {
		s.shopLog(r, m, "shop.coupon_update", "campaign", id, activity.OK, "", detail)
	}
	if turned {
		action := "shop.coupon_resume"
		if *in.Stopped {
			action = "shop.coupon_stop"
		}
		s.shopLog(r, m, action, "campaign", id, activity.OK, "", nil)
	}
	s.replyCoupon(w, r, id, http.StatusOK)
}

func (s *Server) couponSaved(w http.ResponseWriter, what string, err error) bool {
	msg, bad := asBadInput(err)
	switch {
	case err == nil:
		return true
	case bad:
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
	case errors.Is(err, errCouponFixed):
		writeErr(w, http.StatusConflict, "already_started", couponFixed)
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้ หรือหมดเขตแล้ว")
	default:
		s.internal(w, what, err)
	}
	return false
}

func (s *Server) replyCoupon(w http.ResponseWriter, r *http.Request, id string, status int) {
	list, err := s.loadShopCoupons(r.Context(), memberFrom(r).Workspace, `AND c.id = $2`, id)
	if err != nil || len(list) == 0 {
		s.internal(w, "read shop coupon", errors.Join(err, errors.New("coupon not read back")))
		return
	}
	writeJSON(w, status, list[0])
}
