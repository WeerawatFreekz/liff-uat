package httpapi

// A shop joining: SLUXPOP sends its owner a link (shopinvite.go); they sign in
// as a customer does (phone and OTP), fill in the shop, and SLUXPOP approves it
// or says what to change (shopapprove.go). Nothing of it is shown to customers before that.

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
)

// shopTermsVersion: the shops' agreement accepted when applying. Raise it when the text changes.
const shopTermsVersion = "1"

const (
	shopSendsPerDay    = 10
	shopPicturesPerDay = 20
)

// shopDetails is what the shop fills in.
type shopDetails struct {
	ShopName    string   `json:"shopName"`
	LinkName    string   `json:"linkName"` // wished for; "" = later
	Category    string   `json:"category"`
	InPlace     bool     `json:"inPlace"`    // in a mall or market; false = on the street
	PlaceID     string   `json:"placeId"`    // "" = not in the list: placeOther
	PlaceOther  string   `json:"placeOther"` // a mall or market we do not have
	Floor       string   `json:"floor"`
	AreaID      string   `json:"areaId"` // on the street; "" = not in the list: areaOther
	AreaOther   string   `json:"areaOther"`
	NearPlace   bool     `json:"nearPlace"` // on the street, near placeId
	Province    string   `json:"province"`
	District    string   `json:"district"`
	Tambon      string   `json:"tambon"`   // "" = the district only
	Stations    []string `json:"stations"` // ids of those it says it is near
	Lat         *float64 `json:"lat"`
	Lng         *float64 `json:"lng"`
	PhotoURL    string   `json:"photoUrl"`
	Hours       string   `json:"hours"`
	ContactName string   `json:"contactName"`
	LineOA      string   `json:"lineOa"` // "@padaeng"; "" = none
}

// shopApplication is how the shop sees it.
type shopApplication struct {
	ID string `json:"id"`
	shopDetails
	Status      string    `json:"status"` // pending | changes | approved | rejected
	Rev         int       `json:"rev"`
	Note        string    `json:"note"` // from SLUXPOP: what to change, or why not
	SubmittedAt time.Time `json:"submittedAt"`
	PlaceName   string    `json:"placeName"` // of placeId
	AreaName    string    `json:"areaName"`  // of areaId, or the place's
	Where       string    `json:"where"`     // what customers read; of a shop in a mall: the mall
}

var (
	lineOARe    = regexp.MustCompile(`^@[a-z0-9._-]{2,30}$`)
	markupChars = "<>{}[]\\|^~`"
)

// inThailand: roughly; catches swapped numbers and a phone that does not know where it is.
func inThailand(lat, lng float64) bool { return lat > 5.5 && lat < 20.6 && lng > 97.2 && lng < 105.8 }

// clean tidies the details and says what is wrong with them. photos: pictures can be uploaded here.
func (d *shopDetails) clean(photos bool) string {
	for _, p := range []*string{&d.ShopName, &d.PlaceOther, &d.Floor, &d.AreaOther, &d.Hours, &d.ContactName} {
		*p = oneLine(*p)
		if strings.ContainsFunc(*p, unicode.IsControl) || strings.ContainsAny(*p, markupChars) {
			return "มีตัวอักษรที่ใช้ไม่ได้"
		}
	}
	d.LinkName = strings.ToLower(strings.TrimSpace(d.LinkName))
	d.LineOA = strings.ToLower(strings.TrimSpace(d.LineOA))
	if d.LineOA != "" && !strings.HasPrefix(d.LineOA, "@") {
		d.LineOA = "@" + d.LineOA
	}
	long := func(s string, n int) bool { return utf8.RuneCountInString(s) > n }
	switch {
	case d.ShopName == "" || long(d.ShopName, 60):
		return "กรุณาใส่ชื่อร้าน ไม่เกิน 60 ตัวอักษร"
	case d.Category == "" || !campaignCategories[d.Category]:
		return "กรุณาเลือกประเภทร้าน"
	case long(d.PlaceOther, 80) || long(d.AreaOther, 80) || long(d.Floor, 40):
		return "ข้อความเรื่องที่ตั้งร้านยาวเกินไป"
	case d.Hours == "" || long(d.Hours, 100):
		return "กรุณาใส่เวลาเปิดปิด ไม่เกิน 100 ตัวอักษร"
	case d.LineOA != "" && !lineOARe.MatchString(d.LineOA):
		return "LINE OA ต้องเป็น ID เช่น @padaeng"
	case photos && d.PhotoURL == "":
		return "กรุณาใส่รูปหน้าร้าน"
	case !photos && d.PhotoURL != "":
		return "ยังอัปโหลดรูปไม่ได้ในตอนนี้"
	case d.Province != "" && !isProvince(d.Province):
		return badProvince
	case badDistrict(d.Province, d.District, d.Tambon) != "":
		return badDistrict(d.Province, d.District, d.Tambon)
	case (d.Lat == nil) != (d.Lng == nil) || d.Lat != nil && !inThailand(*d.Lat, *d.Lng):
		return "ตำแหน่งร้านต้องอยู่ในประเทศไทย"
	}
	if _, ok := cleanName(d.ContactName, 60, true); !ok {
		return "กรุณาใส่ชื่อผู้ดูแลร้าน"
	}
	if d.InPlace {
		d.AreaID, d.AreaOther, d.Lat, d.Lng, d.Stations, d.Tambon, d.NearPlace = "", "", nil, nil, []string{}, "", false
		switch {
		case d.PlaceID != "":
			d.PlaceOther, d.Province, d.District = "", "", ""
		case d.PlaceOther == "":
			return "กรุณาเลือกห้างหรือตลาด"
		case d.Province == "":
			return "กรุณาเลือกจังหวัด"
		}
		return ""
	}
	d.PlaceOther, d.Floor = "", ""
	switch {
	case d.Lat == nil:
		return "กรุณาใส่ตำแหน่งร้าน"
	case d.Province == "":
		return "กรุณาเลือกจังหวัด"
	case d.District == "":
		return "กรุณาเลือกเขตหรืออำเภอ"
	}
	if msg := d.cleanStations(); msg != "" {
		return msg
	}
	// One way of saying it: stations, else a mall, else a road.
	if len(d.Stations) > 0 || !d.NearPlace {
		d.PlaceID, d.NearPlace = "", false
	}
	d.NearPlace = d.PlaceID != ""
	if len(d.Stations) > 0 || d.NearPlace {
		d.AreaID, d.AreaOther = "", ""
	}
	if d.AreaID != "" {
		d.AreaOther = ""
	}
	return ""
}

func (d *shopDetails) cleanStations() string {
	out := []string{}
	for _, id := range d.Stations {
		st := stationByID(id)
		switch {
		case st == nil:
			return "ไม่พบสถานีนี้ กรุณาเลือกใหม่"
		case metresBetween(*d.Lat, *d.Lng, st.Lat, st.Lng) > farthestStation:
			return st.Title + " อยู่ไกลจากตำแหน่งร้านเกินไป กรุณาเลือกใหม่"
		case !slices.Contains(out, id):
			out = append(out, id)
		}
	}
	if len(out) > maxStations {
		return "เลือกสถานีได้ไม่เกิน 3 สถานี"
	}
	d.Stations = out
	return ""
}

type shopPlace struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Province string `json:"province"`
	District string `json:"district"` // "" = not known yet
	Kind     string `json:"kind"`     // mall | market; "" = an area
}

// shopPlaces: the malls and markets a shop can be in or near, and the areas.
// A mall from before districts often has its district as the first tag.
func (s *Server) shopPlaces(ctx context.Context) (places, areas []shopPlace, err error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id::text, name, province, COALESCE(NULLIF(district, ''), tags[1], ''), kind FROM places WHERE kind IN ('mall', 'market')
		ORDER BY province, name`)
	if err == nil {
		places, err = pgx.CollectRows(rows, pgx.RowToStructByPos[shopPlace])
	}
	for i := range places {
		if p := &places[i]; districtOf(p.Province, p.District) == nil {
			p.District = ""
		}
	}
	if err == nil {
		rows, err = s.DB.Query(ctx, `SELECT id::text, name, province, district, '' FROM areas ORDER BY province, name`)
	}
	if err == nil {
		areas, err = pgx.CollectRows(rows, pgx.RowToStructByPos[shopPlace])
	}
	return places, areas, err
}

// GET /v1/shop/options — what the form chooses from.
func (s *Server) shopOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var out struct {
		Areas  []shopPlace `json:"areas"`
		Places []shopPlace `json:"places"` // malls and markets
		Photo  bool        `json:"photo"`  // pictures can be uploaded
		// All of them: the pin says which are near. Those in a district: GET /v1/apply/options?province=
		Lines    []geoLine    `json:"lines"`
		Stations []geoStation `json:"stations"`
	}
	out.Lines, out.Stations = geo.Lines, geo.Stations
	out.Photo = s.Images != nil
	var err error
	if out.Places, out.Areas, err = s.shopPlaces(ctx); err != nil {
		s.internal(w, "shop options", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /v1/shop/link-name?name=&area= — may a new shop have this link name.
func (s *Server) shopLinkName(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	if !s.allow(ctx, "rl:link:"+sess.UserID, 300, time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	name := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("name")))
	c, err := checkLink(ctx, s.DB, name, "")
	if err == nil && c.State == "taken" {
		var area string
		if id := r.URL.Query().Get("area"); uuidRe.MatchString(id) {
			err = s.DB.QueryRow(ctx, `SELECT name FROM link_names WHERE area_id = $1`, id).Scan(&area)
			if errors.Is(err, pgx.ErrNoRows) {
				err = nil
			}
		}
		if err == nil {
			c.Suggest, err = suggestLink(ctx, s.DB, name, area)
		}
	}
	if err != nil {
		s.internal(w, "shop link name", err)
		return
	}
	c.Warn = nil // for the approver only
	writeJSON(w, http.StatusOK, c)
}

// POST /v1/shop/photo {"data": "<base64 of the picture>"} — the shopfront.
func (s *Server) shopPhoto(w http.ResponseWriter, r *http.Request) {
	if s.Images == nil {
		writeErr(w, http.StatusServiceUnavailable, "uploads_off", "ยังอัปโหลดรูปไม่ได้ในตอนนี้")
		return
	}
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	if !s.allow(ctx, "rl:shoppic:"+sess.UserID, shopPicturesPerDay, 24*time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "อัปโหลดรูปบ่อยเกินไป ลองใหม่พรุ่งนี้")
		return
	}
	var in struct {
		Data string `json:"data"`
	}
	if !readJSONMax(w, r, &in, int64(base64.StdEncoding.EncodedLen(images.MaxBytes)+1024)) {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil || len(raw) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	img, err := images.Process(raw)
	switch {
	case errors.Is(err, images.ErrTooLarge):
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "รูปใหญ่เกินไป")
		return
	case errors.Is(err, images.ErrNotImage):
		writeErr(w, http.StatusBadRequest, "not_image", "รองรับเฉพาะไฟล์ JPG, PNG, GIF หรือ WebP")
		return
	case err != nil:
		s.internal(w, "process shop picture", err)
		return
	}
	if err := s.Images.Put(ctx, img); err != nil {
		s.Log.Error("store shop picture", "err", err)
		writeErr(w, http.StatusBadGateway, "store_failed", "อัปโหลดรูปไม่สำเร็จ ลองใหม่อีกครั้ง")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": s.Images.URL(img.Key)})
}

// GET /v1/shop/applications — this person's, newest first.
func (s *Server) myApplications(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	s.replyApplications(w, r.Context(), sess.UserID)
}

func (s *Server) replyApplications(w http.ResponseWriter, ctx context.Context, user string) {
	list, err := s.loadApplications(ctx, s.DB, `WHERE a.user_id = $1 ORDER BY a.created_at DESC LIMIT 20`, user)
	if err != nil {
		s.internal(w, "my applications", err)
		return
	}
	out := make([]shopApplication, len(list))
	for i, a := range list {
		out[i] = a.shopApplication
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /v1/shop/applications, PUT /v1/shop/applications/{id} — send a new
// one, or send again the one SLUXPOP asked to change.
func (s *Server) sendApplication(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		shopDetails
		Terms    bool   `json:"terms"`    // accepted the shops' agreement
		InviteID string `json:"inviteId"` // a new one only: the invitation it answers
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	bad := func(msg string) { writeErr(w, http.StatusBadRequest, "bad_request", msg) }
	d := &in.shopDetails
	if msg := d.clean(s.Images != nil); msg != "" {
		bad(msg)
		return
	}
	if d.PhotoURL != "" && !s.Images.Owns(d.PhotoURL) {
		bad("กรุณาอัปโหลดรูปหน้าร้านใหม่")
		return
	}
	if !in.Terms {
		bad("กรุณายอมรับข้อตกลงร้านค้า")
		return
	}
	if d.LinkName != "" {
		c, err := checkLink(ctx, s.DB, d.LinkName, "")
		if err != nil {
			s.internal(w, "check link name", err)
			return
		}
		if c.State != "free" {
			bad("ชื่อลิงก์: " + c.Message)
			return
		}
	}
	if d.PlaceID != "" {
		var ok bool
		err := s.DB.QueryRow(ctx, `SELECT kind IN ('mall', 'market') FROM places WHERE id = $1`, d.PlaceID).Scan(&ok)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) && !isInvalidInput(err) {
			s.internal(w, "check place", err)
			return
		}
		if !ok {
			bad("ไม่พบห้างหรือตลาดนี้ กรุณาเลือกใหม่")
			return
		}
	}
	if d.AreaID != "" && !uuidRe.MatchString(d.AreaID) {
		bad("ไม่พบจุดนี้ กรุณาเลือกใหม่")
		return
	}
	if !s.allow(ctx, "rl:shop:"+sess.UserID, shopSendsPerDay, 24*time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ส่งบ่อยเกินไป กรุณาลองใหม่พรุ่งนี้")
		return
	}
	contact, err := s.Phone.Encrypt(d.ContactName)
	if err != nil {
		s.internal(w, "encrypt contact", err)
		return
	}
	args := []any{sess.UserID, d.ShopName, d.LinkName, d.Category, d.InPlace, d.PlaceID, d.PlaceOther, d.Floor, d.AreaID, d.AreaOther,
		d.Province, d.Lat, d.Lng, d.PhotoURL, d.Hours, d.LineOA, contact, shopTermsVersion,
		d.District, d.Tambon, d.Stations, d.NearPlace}
	var id string
	if r.PathValue("id") == "" {
		err = s.useInvite(ctx, in.InviteID, sess.UserID, func(tx pgx.Tx) (string, error) {
			err := tx.QueryRow(ctx, `
			INSERT INTO shop_applications (user_id, shop_name, link_name, category, in_place, place_id, place_other, floor, area_id, area_other,
				province, lat, lng, photo_url, hours, line_oa, contact_name_enc, terms_version,
				district, tambon, stations, near_place)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid, $7, $8, NULLIF($9, '')::uuid, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
			RETURNING id::text`, args...).Scan(&id)
			return id, err
		})
	} else {
		err = s.DB.QueryRow(ctx, `
			UPDATE shop_applications SET shop_name = $2, link_name = $3, category = $4, in_place = $5, place_id = NULLIF($6, '')::uuid, place_other = $7,
				floor = $8, area_id = NULLIF($9, '')::uuid, area_other = $10, province = $11, lat = $12, lng = $13, photo_url = $14, hours = $15,
				line_oa = $16, contact_name_enc = $17, terms_version = $18, terms_at = now(),
				district = $19, tambon = $20, stations = $21, near_place = $22,
				status = 'pending', rev = rev + 1, submitted_at = now()
			WHERE id = $23 AND user_id = $1 AND status = 'changes' RETURNING id::text`, append(args, r.PathValue("id"))...).Scan(&id)
	}
	switch {
	case errors.Is(err, errInviteGone):
		writeErr(w, http.StatusForbidden, "invite_gone", shopInviteGone)
	case isUniqueViolation(err):
		writeErr(w, http.StatusConflict, "exists", "มีร้านที่รอตรวจอยู่แล้ว")
	case pgCode(err) == "23503":
		bad("ไม่พบจุดหรือสถานที่นี้ กรุณาเลือกใหม่")
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusConflict, "not_open", "แก้ไขไม่ได้แล้ว กรุณาเปิดหน้านี้ใหม่")
	case err != nil:
		s.internal(w, "send application", err)
	default:
		s.replyApplications(w, ctx, sess.UserID)
	}
}
