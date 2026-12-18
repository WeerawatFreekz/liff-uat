package httpapi

// Coupons from a JSON file, usually written by an AI from a business document
// (docs/coupon-import.md). A file always makes new coupons, as drafts: a
// person looks at each before customers see it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	importFormat      = "liff-coupons"
	importVersion     = 1
	maxImportCoupons  = 200
	maxImportBranches = 1000    // over all coupons in a file
	maxImportCodes    = 100_000 // over all coupons in a file
	maxImportSeats    = 1_000_000
	maxTitle          = 120
	maxDescription    = 30_000 // the full terms of a mall's campaign run to 22,000
)

type importFile struct {
	Schema  string            `json:"$schema"` // for editors
	Format  string            `json:"format"`
	Version int               `json:"version"`
	Places  []json.RawMessage `json:"places"`
	Coupons []json.RawMessage `json:"coupons"`
}

type importPlace struct {
	Name     string   `json:"name"`
	Province string   `json:"province"`
	Tags     []string `json:"tags"`
	Lat      *float64 `json:"lat"`
	Lng      *float64 `json:"lng"`
	Radius   int      `json:"radius"` // metres
}

type importCoupon struct {
	Shop struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"shop"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Conditions  string       `json:"conditions"`
	ImageURL    string       `json:"imageUrl"`
	I18n        translations `json:"i18n"` // English and Chinese
	Category    string       `json:"category"`
	Campaign    string       `json:"campaign"` // series in our code: the group of coupons
	Tags        []string     `json:"tags"`
	Capacity    int          `json:"capacity"`
	OpensAt     string       `json:"opensAt"`
	ClosesAt    string       `json:"closesAt"`
	UseMinutes  int          `json:"useMinutes"`
	RedeemDays  int          `json:"redeemDays"` // files from before useMinutes
	// The time after "use this coupon" (use_timer.go); left out = none.
	TimerMinutes *int    `json:"timerMinutes"`
	TimerEnd     *string `json:"timerEnd"`
	ClaimMode    string  `json:"claimMode"`
	ShowOnHome   *bool   `json:"showOnHome"`
	Code         struct {
		Mode    *string  `json:"mode"`
		Prefix  *string  `json:"prefix"`
		Length  *int     `json:"length"`
		Shared  *string  `json:"shared"`
		Display *string  `json:"display"`
		Codes   []string `json:"codes"`
	} `json:"code"`
	Provinces []string       `json:"provinces"`
	Branches  []importBranch `json:"branches"`
	Notes     []string       `json:"notes"` // what the document left open
}

type importBranch struct {
	Name  string `json:"name"`
	Place string `json:"place"`
	Quota *int   `json:"quota"`
}

// importResult: what becomes, or would become, of one coupon in the file.
type importResult struct {
	Title     string   `json:"title"`
	Campaign  string   `json:"campaign"`
	Shop      string   `json:"shop"`
	Seats     int      `json:"seats"`
	OpensAt   string   `json:"opensAt"` // "" = could not be read
	ClosesAt  string   `json:"closesAt"`
	Branches  []string `json:"branches"`
	Creates   []string `json:"creates"` // shop, places and branches made for it
	Errors    []string `json:"errors"`
	Warnings  []string `json:"warnings"`
	Notes     []string `json:"notes"`
	Duplicate bool     `json:"duplicate"` // there is one like it: left out
	ID        string   `json:"id"`        // "" = not created
}

func (r *importResult) fail(format string, a ...any) {
	r.Errors = append(r.Errors, fmt.Sprintf(format, a...))
}
func (r *importResult) warn(format string, a ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, a...))
}

// strictJSON decodes one value and says in Thai which field is wrong.
func strictJSON(raw []byte, v any) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	var wrong *json.UnmarshalTypeError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &wrong) && wrong.Field == "":
		return "ต้องเป็น object { … }"
	case errors.As(err, &wrong):
		want := map[string]string{"string": "ข้อความใน \"…\"", "int": "จำนวนเต็ม ไม่มีเครื่องหมายคำพูด", "float64": "ตัวเลข", "bool": "true หรือ false"}[wrong.Type.String()]
		if want == "" {
			want = "รายการใน [ … ] หรือ object { … }"
		}
		return fmt.Sprintf("%s ต้องเป็น%s", wrong.Field, want)
	}
	if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		return "ไม่รู้จักช่อง " + name
	}
	return "อ่าน JSON ไม่ได้"
}

// importTime: with a zone, or Thai time. A date alone is its first minute, or
// its last when it ends something.
func importTime(v string, end bool) (time.Time, string) {
	v = strings.TrimSpace(v)
	t, err := time.Parse(time.RFC3339, v)
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if err != nil {
			t, err = time.ParseInLocation(layout, v, thaiTime)
		}
	}
	if err != nil {
		if t, err = time.ParseInLocation("2006-01-02", v, thaiTime); err == nil && end {
			t = t.Add(24*time.Hour - time.Minute)
		}
	}
	switch {
	case v == "":
		return t, "ไม่ได้ระบุ"
	case err != nil:
		return t, fmt.Sprintf("อ่านวันเวลา %q ไม่ได้ ใช้แบบ 2027-01-31T10:00", v)
	case t.Year() > 2400:
		return t, fmt.Sprintf("%q เป็นปี พ.ศ. ใช้ปี ค.ศ. (%d)", v, t.Year()-543)
	case t.Year() < 2020 || t.Year() > 2100:
		return t, fmt.Sprintf("ปีของ %q ไม่ถูกต้อง", v)
	}
	return t, ""
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// importProvince: also as documents tend to write it.
func importProvince(p string) string {
	p = strings.TrimPrefix(oneLine(p), "จังหวัด")
	switch p {
	case "กรุงเทพ", "กรุงเทพฯ", "กทม", "กทม.":
		return "กรุงเทพมหานคร"
	}
	return p
}

// prepareImport reads one coupon; what is wrong goes to res.
func (s *Server) prepareImport(in *importCoupon, res *importResult) newCampaign {
	if in.Title = oneLine(in.Title); in.Title == "" {
		res.fail("ไม่มีชื่อคูปอง (title)")
	} else if utf8.RuneCountInString(in.Title) > maxTitle {
		res.fail("ชื่อคูปอง (title) ยาวได้ไม่เกิน %d ตัวอักษร", maxTitle)
	}
	if utf8.RuneCountInString(in.Description) > maxDescription {
		res.fail("รายละเอียด (description) ยาวได้ไม่เกิน %d ตัวอักษร", maxDescription)
	}
	if utf8.RuneCountInString(in.Conditions) > maxDescription {
		res.fail("เงื่อนไข (conditions) ยาวได้ไม่เกิน %d ตัวอักษร", maxDescription)
	}
	in.Shop.Slug, in.Shop.Name = strings.ToLower(strings.TrimSpace(in.Shop.Slug)), oneLine(in.Shop.Name)
	if res.Shop = in.Shop.Name; res.Shop == "" {
		res.Shop = in.Shop.Slug
	}
	opens, msg := importTime(in.OpensAt, false)
	if msg != "" {
		res.fail("เวลาเปิดรับ (opensAt): %s", msg)
	} else {
		res.OpensAt = opens.Format(time.RFC3339)
	}
	closes, msg := importTime(in.ClosesAt, true)
	if msg != "" {
		res.fail("เวลาปิดรับ (closesAt): %s", msg)
	} else {
		res.ClosesAt = closes.Format(time.RFC3339)
	}
	if res.OpensAt != "" && res.ClosesAt != "" {
		if !closes.After(opens) {
			res.fail("เวลาปิดรับต้องอยู่หลังเวลาเปิดรับ")
		} else if closes.Before(time.Now()) {
			res.warn("เลยเวลาปิดรับแล้ว")
		}
	}
	if !campaignCategories[in.Category] {
		var ids []string
		for id := range campaignCategories {
			if id != "" {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		res.fail("ไม่มีหมวดหมู่ %q (category) ใช้ได้: %s", in.Category, strings.Join(ids, ", "))
	}
	for i, p := range in.Provinces {
		in.Provinces[i] = importProvince(p)
		if !isProvince(in.Provinces[i]) {
			res.fail("ไม่รู้จักจังหวัด %q", p)
		}
	}
	if in.ImageURL = strings.TrimSpace(in.ImageURL); !s.validImageURL(in.ImageURL) {
		res.warn("ใช้ลิงก์รูปนี้ไม่ได้ จึงไม่มีรูป อัปโหลดรูปที่หน้าแก้ไขหลังนำเข้า")
		in.ImageURL = ""
	}

	// The seats: said once, by the branches, by the list of codes, or here.
	total, codes := 0, in.Code.Mode != nil && *in.Code.Mode == "import"
	for i := range in.Branches {
		b := &in.Branches[i]
		b.Name, b.Place = oneLine(b.Name), oneLine(b.Place)
		res.Branches = append(res.Branches, b.Name)
		if n := utf8.RuneCountInString(b.Name); n == 0 || n > maxPlaceName {
			res.fail("ชื่อสาขาต้องยาว 1–%d ตัวอักษร", maxPlaceName)
		} else if slices.ContainsFunc(in.Branches[:i], func(o importBranch) bool { return o.Name == b.Name }) {
			res.fail("มีสาขา %q ซ้ำในคูปองนี้", b.Name)
		}
		if (b.Quota == nil) != (in.Branches[0].Quota == nil) {
			res.fail("ใส่จำนวนสิทธิ์ (quota) ให้ครบทุกสาขา หรือไม่ใส่เลย")
			break
		}
		if b.Quota != nil {
			if *b.Quota <= 0 || *b.Quota > maxImportSeats {
				res.fail("จำนวนสิทธิ์ (quota) ของสาขา %q ต้องอยู่ระหว่าง 1–%d", b.Name, maxImportSeats)
				break
			}
			total += *b.Quota
		}
	}
	perBranch := len(in.Branches) > 0 && in.Branches[0].Quota != nil
	res.Seats = in.Capacity
	switch {
	case codes && len(in.Code.Codes) == 0:
		res.fail("code.mode เป็น import ต้องใส่รหัสใน code.codes หรือใช้ random")
	case codes && in.Capacity != 0 && in.Capacity != len(in.Code.Codes):
		res.fail("จำนวนสิทธิ์ (capacity) %d ไม่เท่ากับจำนวนรหัสใน code.codes %d", in.Capacity, len(in.Code.Codes))
	case codes:
		res.Seats = len(in.Code.Codes)
	case perBranch && in.Capacity != 0 && in.Capacity != total:
		res.fail("จำนวนสิทธิ์ (capacity) %d ไม่เท่ากับทุกสาขารวมกัน %d", in.Capacity, total)
	case perBranch:
		res.Seats = total
	case in.Capacity <= 0:
		res.fail("ไม่มีจำนวนสิทธิ์ (capacity)")
	}
	if res.Seats > maxImportSeats {
		res.fail("จำนวนสิทธิ์ (capacity) ต้องไม่เกิน %d", maxImportSeats)
	}

	return newCampaign{Title: in.Title, Description: strings.TrimSpace(in.Description), Conditions: strings.TrimSpace(in.Conditions), ImageURL: in.ImageURL, I18n: in.I18n, Capacity: res.Seats,
		OpensAt: opens, ClosesAt: closes, Status: "draft", UseMinutes: in.UseMinutes, RedeemDays: in.RedeemDays, ShowOnHome: in.ShowOnHome,
		Category: in.Category, ClaimMode: in.ClaimMode, Tags: in.Tags, Series: in.Campaign, Provinces: in.Provinces,
		useSettings: useSettings{TimerMinutes: in.TimerMinutes, TimerEnd: in.TimerEnd},
		codeSettings: codeSettings{Mode: in.Code.Mode, Prefix: in.Code.Prefix, Length: in.Code.Length,
			Shared: in.Code.Shared, Display: in.Code.Display, Codes: in.Code.Codes}}
}

// importShop finds or makes the coupon's shop and scopes tx to it.
func importShop(ctx context.Context, tx pgx.Tx, in *importCoupon, res *importResult) (id, code string, err error) {
	slug, name := in.Shop.Slug, in.Shop.Name
	var found string
	if slug != "" {
		err = tx.QueryRow(ctx, `SELECT id::text, name, redeem_code FROM workspaces WHERE slug = $1`, slug).Scan(&id, &found, &code)
		if errors.Is(err, pgx.ErrNoRows) {
			if !shopSlugRe.MatchString(slug) {
				return "", "", badInput{"รหัสร้าน (shop.slug) ใช้ a-z, 0-9 และ - (2–41 ตัว)"}
			}
			if name == "" {
				return "", "", badInput{fmt.Sprintf("ยังไม่มีร้าน %q ร้านใหม่ต้องมีชื่อ (shop.name)", slug)}
			}
			var twin string
			if err := tx.QueryRow(ctx, `SELECT COALESCE(min(slug), '') FROM workspaces WHERE lower(name) = lower($1)`, name).Scan(&twin); err != nil {
				return "", "", err
			}
			if twin != "" {
				res.warn("มีร้านชื่อนี้อยู่แล้ว (รหัสร้าน %s) ถ้าเป็นร้านเดียวกันให้แก้ shop.slug", twin)
			}
			found = name
			res.Creates = append(res.Creates, "ร้าน "+name)
			err = tx.QueryRow(ctx, `INSERT INTO workspaces (slug, name) VALUES ($1, $2) RETURNING id::text`, slug, name).Scan(&id)
		}
	} else {
		if name == "" {
			return "", "", badInput{"ไม่ได้ระบุร้าน (shop)"}
		}
		rows, err := tx.Query(ctx, `SELECT id::text, name, redeem_code FROM workspaces WHERE lower(name) = lower($1) LIMIT 2`, name)
		if err != nil {
			return "", "", err
		}
		type shop struct{ ID, Name, Code string }
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[shop])
		if err != nil {
			return "", "", err
		}
		if len(list) == 0 {
			return "", "", badInput{fmt.Sprintf("ยังไม่มีร้าน %q ร้านใหม่ต้องมีรหัสร้าน (shop.slug)", name)}
		}
		if len(list) > 1 {
			return "", "", badInput{fmt.Sprintf("มีร้านชื่อ %q มากกว่าหนึ่งร้าน ระบุรหัสร้าน (shop.slug)", name)}
		}
		id, found, code = list[0].ID, list[0].Name, list[0].Code
	}
	if err != nil {
		return "", "", err
	}
	if name != "" && !strings.EqualFold(name, found) {
		res.warn("รหัสร้าน %s คือร้าน %s ไม่ใช่ %s", slug, found, name)
	}
	res.Shop = found
	_, err = tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", id)
	return id, code, err
}

// importBranchID finds or makes a branch, and its place from the file. A new
// branch gets a code of its own for its staff.
func importBranchID(ctx context.Context, tx pgx.Tx, ws, shopCode string, b importBranch, places map[string]placeRow, res *importResult) (id string, err error) {
	var at string
	err = tx.QueryRow(ctx, `SELECT b.id::text, p.name FROM branches b JOIN places p ON p.id = b.place_id
		WHERE b.workspace_id = $1 AND b.name = $2`, ws, b.Name).Scan(&id, &at)
	if err == nil {
		if b.Place != "" && b.Place != at {
			res.warn("สาขา %s มีอยู่แล้วที่ %s ไม่ใช่ %s จึงใช้ตามที่มี", b.Name, at, b.Place)
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if b.Place == "" {
		return "", badInput{fmt.Sprintf("ร้านนี้ยังไม่มีสาขา %q สาขาใหม่ต้องมีสถานที่ (place)", b.Name)}
	}
	var place, province string
	p, inFile := places[b.Place]
	err = tx.QueryRow(ctx, `SELECT id::text, province FROM places WHERE name = $1`, b.Place).Scan(&place, &province)
	switch {
	case err == nil && inFile && p.Province != province:
		res.warn("สถานที่ %s มีอยู่แล้วใน%s ไม่ใช่%s จึงใช้ตามที่มี", b.Place, province, p.Province)
	case errors.Is(err, pgx.ErrNoRows) && !inFile:
		return "", badInput{fmt.Sprintf("ยังไม่มีสถานที่ %q ใส่ไว้ใน places พร้อมจังหวัด", b.Place)}
	case errors.Is(err, pgx.ErrNoRows):
		res.Creates = append(res.Creates, "สถานที่ "+p.Name)
		err = tx.QueryRow(ctx, insertPlace, p.Name, p.Province, p.Tags, p.Lat, p.Lng, p.Radius, p.I18n).Scan(&place, &p.Radius, nil)
	}
	if err != nil {
		return "", err
	}
	res.Creates = append(res.Creates, "สาขา "+b.Name)
	for range 10 { // until the code is not one the shop uses
		err = tx.QueryRow(ctx, `
			INSERT INTO branches (workspace_id, place_id, name, redeem_code)
			SELECT $1, $2, $3, c FROM (SELECT new_coupon_code(6) AS c) x WHERE c <> $4
			ON CONFLICT (workspace_id, redeem_code) DO NOTHING RETURNING id::text`, ws, place, b.Name, shopCode).Scan(&id)
		if !errors.Is(err, pgx.ErrNoRows) {
			return id, err
		}
	}
	return "", errors.New("could not make a branch code")
}

// importOne creates a coupon in its own savepoint. A dry run does the same
// work, but makes no random codes: they are many and say nothing.
func (s *Server) importOne(ctx context.Context, tx pgx.Tx, in *importCoupon, places map[string]placeRow, dry bool, res *importResult) error {
	c := s.prepareImport(in, res)
	if len(res.Errors) > 0 {
		return nil
	}
	err := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
		ws, shopCode, err := importShop(ctx, tx, in, res)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM campaigns WHERE workspace_id = $1 AND title = $2 AND opens_at = $3)`,
			ws, c.Title, c.OpensAt).Scan(&res.Duplicate); err != nil || res.Duplicate {
			return err
		}
		for _, b := range in.Branches {
			id, err := importBranchID(ctx, tx, ws, shopCode, b, places, res)
			if err != nil {
				return err
			}
			c.Branches = append(c.Branches, branchChoice{ID: id, Quota: b.Quota})
		}
		if len(c.Branches) == 0 && shopCode == "" {
			res.warn("ร้านนี้ยังไม่มีรหัสกลาง ตั้งที่หน้า ร้านค้า / สาขา ก่อนเผยแพร่ ไม่เช่นนั้นลูกค้าใช้คูปองไม่ได้")
		}
		if msg := c.check(s); msg != "" {
			return badInput{msg}
		}
		if res.ID, err = c.insert(ctx, tx, ws); err != nil {
			return err
		}
		if dry && c.mode == "random" {
			return randomPoolOK(c.length, c.Capacity)
		}
		return c.pool(ctx, tx, ws, res.ID)
	})
	if msg, bad := asBadInput(err); bad {
		res.fail("%s", msg)
		err = nil
	} else if code := pgCode(err); strings.HasPrefix(code, "22") || strings.HasPrefix(code, "23") {
		s.Log.Warn("coupon import", "title", in.Title, "err", err)
		res.fail("ฐานข้อมูลไม่รับข้อมูลของคูปองนี้")
		err = nil
	}
	if len(res.Errors) > 0 || res.Duplicate {
		res.ID, res.Creates = "", []string{}
	}
	return err
}

var errNotSaved = errors.New("import not saved") // rolls back

// POST /v1/admin/coupons/import {dryRun, file} — all of the file or nothing.
// dryRun: the same answer, and nothing is saved.
func (s *Server) adminImportCoupons(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DryRun bool            `json:"dryRun"`
		File   json.RawMessage `json:"file"`
	}
	if !readJSONMax(w, r, &body, maxCodesBody) {
		return
	}
	bad := func(format string, a ...any) {
		writeErr(w, http.StatusBadRequest, "bad_file", fmt.Sprintf(format, a...))
	}
	var f importFile
	if msg := strictJSON(body.File, &f); msg != "" {
		bad("ไฟล์: %s", msg)
		return
	}
	switch {
	case f.Format != importFormat || f.Version != importVersion:
		bad("ไฟล์ต้องมี \"format\": \"%s\" และ \"version\": %d", importFormat, importVersion)
		return
	case len(f.Coupons) == 0:
		bad("ไฟล์ไม่มีคูปอง (coupons)")
		return
	case len(f.Coupons) > maxImportCoupons:
		bad("นำเข้าได้ครั้งละไม่เกิน %d คูปอง ไฟล์นี้มี %d แบ่งเป็นหลายไฟล์", maxImportCoupons, len(f.Coupons))
		return
	}

	out := struct {
		DryRun  bool           `json:"dryRun"`
		OK      bool           `json:"ok"`      // no errors
		Created int            `json:"created"` // dry run: would be
		Errors  []string       `json:"errors"`  // about the places
		Coupons []importResult `json:"coupons"`
	}{DryRun: body.DryRun, OK: true, Errors: []string{}, Coupons: make([]importResult, len(f.Coupons))}

	places := map[string]placeRow{}
	for i, raw := range f.Places {
		var p importPlace
		msg := strictJSON(raw, &p)
		row := placeRow{Name: p.Name, Province: importProvince(p.Province), Tags: p.Tags, Lat: p.Lat, Lng: p.Lng, Radius: p.Radius}
		if msg == "" && !isProvince(row.Province) {
			msg = fmt.Sprintf("ไม่รู้จักจังหวัด %q", p.Province)
		}
		if msg == "" {
			msg = cleanPlace(&row)
		}
		if _, twice := places[row.Name]; msg == "" && twice {
			msg = "มีชื่อนี้ซ้ำใน places"
		}
		if msg != "" {
			out.Errors = append(out.Errors, strings.TrimSpace(fmt.Sprintf("สถานที่ลำดับที่ %d %s", i+1, oneLine(p.Name)))+": "+msg)
			out.OK = false
		}
		places[row.Name] = row // also a wrong one, so its coupons do not say it is missing
	}

	coupons := make([]importCoupon, len(f.Coupons))
	branches, codes := 0, 0
	for i, raw := range f.Coupons {
		res, in := &out.Coupons[i], &coupons[i]
		*res = importResult{Branches: []string{}, Creates: []string{}, Errors: []string{}, Warnings: []string{}, Notes: []string{}}
		if msg := strictJSON(raw, in); msg != "" {
			res.fail("%s", msg)
		}
		res.Title, res.Campaign = oneLine(in.Title), oneLine(in.Campaign)
		if in.Notes != nil {
			res.Notes = in.Notes
		}
		branches += len(in.Branches)
		if in.Code.Mode == nil || *in.Code.Mode != "shared" {
			seats := max(in.Capacity, len(in.Code.Codes), 0)
			sum := 0
			for _, b := range in.Branches {
				if b.Quota != nil && *b.Quota > 0 {
					sum += min(*b.Quota, maxImportSeats)
				}
			}
			codes += min(max(seats, sum), maxImportSeats)
		}
	}
	if branches > maxImportBranches || codes > maxImportCodes {
		bad("ไฟล์ใหญ่เกินไป รวมทั้งไฟล์ได้ไม่เกิน %d สิทธิ์ และ %d สาขา แบ่งเป็นหลายไฟล์", maxImportCodes, maxImportBranches)
		return
	}

	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// One at a time: the same file sent twice finds its coupons the second time.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('coupon_import'))`); err != nil {
			return err
		}
		for i := range coupons {
			res := &out.Coupons[i]
			if len(res.Errors) == 0 {
				// Once something is wrong nothing is saved, so the rest is only checked.
				if err := s.importOne(ctx, tx, &coupons[i], places, body.DryRun || !out.OK, res); err != nil {
					return fmt.Errorf("coupon %d: %w", i+1, err)
				}
			}
			if len(res.Errors) > 0 {
				out.OK = false
			} else if !res.Duplicate {
				out.Created++
			}
		}
		if body.DryRun || !out.OK {
			return errNotSaved
		}
		return nil
	})
	if err != nil && !errors.Is(err, errNotSaved) {
		s.internal(w, "import coupons", err)
		return
	}
	if err != nil { // nothing was saved
		for i := range out.Coupons {
			out.Coupons[i].ID = ""
		}
		if !body.DryRun {
			out.Created = 0
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	s.home.forget()
	s.search.forget()
	for i, c := range out.Coupons {
		if c.ID != "" {
			s.auditAs(r, "campaign_import", c.ID, map[string]any{"title": c.Title, "capacity": c.Seats, "row": i + 1, "creates": c.Creates})
		}
	}
	writeJSON(w, http.StatusOK, out)
}
