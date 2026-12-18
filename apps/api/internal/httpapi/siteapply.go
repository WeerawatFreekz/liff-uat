package httpapi

// Asking to join from the website (sluxpop.com/apply). No sign-in: the form
// is checked, then the visitor (Turnstile), then it is kept for SLUXPOP to read.

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
)

const (
	// siteConsentVersion: the consent line on the form. Raise it when the text changes.
	siteConsentVersion = "1"
	siteApplyAction    = "apply" // the form's own Turnstile action
	siteAppliesPerDay  = 5       // per phone number
)

type siteApplication struct {
	SendID      string `json:"sendId"`
	Role        string `json:"role"` // shop | partner | company
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Size        string `json:"size"`
	Channel     string `json:"channel"`
	ProfileURL  string `json:"profileUrl"`
	Province    string `json:"province"`
	PlaceID     string `json:"placeId"`
	AreaID      string `json:"areaId"`
	PlaceOther  string `json:"placeOther"`
	NearPlace   bool   `json:"nearPlace"` // only near placeId, not in it
	Station     string `json:"station"`
	District    string `json:"district"`
	Tambon      string `json:"tambon"`
	ContactName string `json:"contactName"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
	LineID      string `json:"lineId"`
	Src         string `json:"src"`
	Consent     bool   `json:"consent"`
	Token       string `json:"token"` // Turnstile
}

func oneOf(list ...string) map[string]bool {
	m := map[string]bool{}
	for _, v := range list {
		m[v] = true
	}
	return m
}

var (
	applyBranches     = oneOf("1", "2-5", "6+")
	applyPartnerKinds = oneOf("agency", "creator", "refer", "pos")
	applyCompanyKinds = oneOf("mall", "market", "franchise", "brand")
	applyShops        = oneOf("1-10", "11-50", "51+")
	applyFollowers    = oneOf("<10k", "10k-100k", "100k+")
	applyChannels     = oneOf("tiktok", "instagram", "facebook", "youtube", "line", "other")

	lineIDRe   = regexp.MustCompile(`^@?[a-z0-9._-]{2,30}$`)
	applySrcRe = regexp.MustCompile(`^[a-z0-9_-]{1,30}$`)
)

// clean tidies the form, drops what does not belong to the role, and says
// what is wrong. field names the input to show it at.
func (a *siteApplication) clean() (field, msg string) {
	a.SendID = strings.ToLower(a.SendID)
	if !uuidRe.MatchString(a.SendID) {
		return "", "ข้อมูลไม่ถูกต้อง กรุณาโหลดหน้านี้ใหม่"
	}
	text := func(s *string, max int) bool {
		*s = oneLine(*s)
		return utf8.RuneCountInString(*s) <= max && !strings.ContainsFunc(*s, unicode.IsControl) && !strings.ContainsAny(*s, markupChars)
	}
	if !text(&a.Name, 80) || a.Name == "" {
		return "name", "กรุณาใส่ชื่อ ไม่เกิน 80 ตัวอักษร และไม่ใช้สัญลักษณ์พิเศษ"
	}
	creator := a.Role == "partner" && a.Kind == "creator"
	sizes := applyShops
	switch a.Role {
	case "shop":
		a.Kind, sizes = "", applyBranches
		if a.Category == "" || !campaignCategories[a.Category] {
			return "category", "กรุณาเลือกประเภทร้าน"
		}
	case "partner":
		if !applyPartnerKinds[a.Kind] {
			return "kind", "กรุณาเลือกว่าคุณเป็นพาร์ตเนอร์แบบไหน"
		}
	case "company":
		if !applyCompanyKinds[a.Kind] {
			return "kind", "กรุณาเลือกประเภทองค์กร"
		}
	default:
		return "role", "กรุณาเลือกว่าคุณสมัครในฐานะอะไร"
	}
	if creator {
		sizes = applyFollowers
		if !applyChannels[a.Channel] {
			return "channel", "กรุณาเลือกช่องทางหลัก"
		}
		a.ProfileURL = strings.TrimSpace(a.ProfileURL)
		u, err := url.Parse(a.ProfileURL)
		if err != nil || u.Scheme != "https" || u.User != nil || !strings.Contains(u.Host, ".") || len(a.ProfileURL) > 300 {
			return "profileUrl", "กรุณาใส่ลิงก์โปรไฟล์ที่ขึ้นต้นด้วย https://"
		}
	} else {
		a.Channel, a.ProfileURL = "", ""
	}
	if !sizes[a.Size] {
		return "size", "กรุณาเลือกจำนวน"
	}
	if !isProvince(a.Province) {
		return "province", "กรุณาเลือกจังหวัด"
	}
	if a.Role != "shop" {
		a.Category, a.PlaceID, a.AreaID, a.PlaceOther, a.Station, a.District, a.Tambon = "", "", "", "", "", "", ""
	}
	if a.Station != "" {
		st := stationByID(a.Station)
		if st == nil || st.Province != a.Province {
			return "place", "ไม่พบสถานีนี้ กรุณาเลือกใหม่"
		}
		a.District, a.Tambon, a.PlaceID, a.AreaID, a.PlaceOther = st.District, "", "", "", ""
	}
	if msg := badDistrict(a.Province, a.District, a.Tambon); msg != "" {
		return "place", msg
	}
	switch {
	case a.PlaceID != "":
		a.AreaID, a.PlaceOther = "", ""
	case a.AreaID != "":
		a.PlaceOther = ""
	}
	a.NearPlace = a.NearPlace && a.PlaceID != ""
	if a.PlaceID != "" && !uuidRe.MatchString(a.PlaceID) || a.AreaID != "" && !uuidRe.MatchString(a.AreaID) {
		return "place", "ไม่พบสถานที่นี้ กรุณาเลือกใหม่"
	}
	if !text(&a.PlaceOther, 80) {
		return "place", "ชื่อสถานที่ไม่เกิน 80 ตัวอักษร และไม่ใช้สัญลักษณ์พิเศษ"
	}
	if a.Role == "shop" && a.District == "" && a.PlaceID == "" && a.AreaID == "" && a.PlaceOther == "" {
		return "place", "กรุณาบอกว่าร้านอยู่แถวไหน"
	}
	var ok bool
	if a.ContactName, ok = cleanName(a.ContactName, 60, true); !ok {
		return "contactName", "กรุณาใส่ชื่อผู้ติดต่อ"
	}
	num, err := phone.Normalize(a.Phone)
	if err != nil {
		return "phone", "เบอร์มือถือไม่ถูกต้อง เช่น 081 234 5678"
	}
	a.Phone = num
	if a.Email = strings.TrimSpace(a.Email); a.Email != "" {
		if m, err := mail.ParseAddress(a.Email); err != nil || m.Address != a.Email || len(a.Email) > 120 {
			return "email", "อีเมลไม่ถูกต้อง"
		}
	}
	if a.LineID = strings.ToLower(strings.TrimSpace(a.LineID)); a.LineID != "" && !lineIDRe.MatchString(a.LineID) {
		return "lineId", "LINE ID ไม่ถูกต้อง"
	}
	if !applySrcRe.MatchString(a.Src) {
		a.Src = ""
	}
	if !a.Consent {
		return "consent", "กรุณาให้ความยินยอมก่อนส่ง"
	}
	return "", ""
}

// applyRef: short enough to read out on the phone; no 0/O, 1/I/L.
func applyRef() string {
	const abc = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	b := make([]byte, 6)
	for i := 0; i < len(b); {
		var one [1]byte
		_, _ = rand.Read(one[:])
		if int(one[0]) < 256-256%len(abc) {
			b[i] = abc[int(one[0])%len(abc)]
			i++
		}
	}
	return "AP-" + string(b)
}

// GET /v1/apply/options — what the form chooses from. Public: the same names customers see.
// With ?province=: that province's districts and stations only.
func (s *Server) applyOptions(w http.ResponseWriter, r *http.Request) {
	if p := r.URL.Query().Get("province"); p != "" {
		if !isProvince(p) {
			writeErr(w, http.StatusBadRequest, "bad_request", badProvince)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		writeJSON(w, http.StatusOK, optionsOf(p))
		return
	}
	ctx := r.Context()
	out := struct {
		SiteKey string      `json:"turnstileSiteKey"`
		Regions []region    `json:"regions"`
		Places  []shopPlace `json:"places"` // malls and markets
		Areas   []shopPlace `json:"areas"`
	}{SiteKey: s.turnstileSiteKey(), Regions: regions}
	var err error
	if out.Places, out.Areas, err = s.shopPlaces(ctx); err != nil {
		s.internal(w, "apply options", err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, out)
}

// POST /v1/apply
func (s *Server) siteApply(w http.ResponseWriter, r *http.Request) {
	var in siteApplication
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	if field, msg := in.clean(); msg != "" {
		noteError(w, "bad_request")
		writeJSON(w, http.StatusBadRequest, apiError{Error: "bad_request", Message: msg, Extra: map[string]string{"field": field},
			Ref: w.Header().Get("X-Request-Id")})
		return
	}
	busy := func() {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ส่งบ่อยเกินไป กรุณาลองใหม่ภายหลัง")
	}
	// Many phones share one address on a mobile network, so this one is loose.
	if !s.allow(ctx, "rl:apply:ip:"+clientIP(r), 60, time.Hour) {
		busy()
		return
	}
	if s.Turnstile.Enabled() {
		ok, codes, err := s.Turnstile.VerifyAction(ctx, siteApplyAction, in.Token, clientIP(r))
		if err != nil {
			s.Log.ErrorContext(ctx, "turnstile verify", "err", err)
			writeErr(w, http.StatusBadGateway, "human_check_unavailable", "ตรวจสอบไม่ได้ชั่วคราว ลองใหม่อีกครั้ง")
			return
		}
		if !ok {
			s.Log.InfoContext(ctx, "turnstile rejected", "who", "apply", "codes", codes)
			writeHumanRequired(w)
			return
		}
	}
	// Counted after the bot check, so a script cannot use up someone's number.
	hash := s.Phone.Hash(in.Phone)
	if !s.allow(ctx, "rl:apply:p:"+hex.EncodeToString(hash), siteAppliesPerDay, 24*time.Hour) {
		busy()
		return
	}
	var enc [4][]byte
	for i, v := range []string{in.ContactName, in.Phone, in.Email, in.LineID} {
		if v == "" {
			continue
		}
		var err error
		if enc[i], err = s.Phone.Encrypt(v); err != nil {
			s.internal(w, "encrypt contact", err)
			return
		}
	}
	var ref string
	err := s.DB.QueryRow(ctx, `
		INSERT INTO site_applications (ref, send_id, role, kind, name, category, size, channel, profile_url, province, place_id, area_id, place_other,
			contact_name_enc, phone_enc, email_enc, line_id_enc, phone_hash, src, consent_version,
			district, tambon, station, near_place)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, '')::uuid, NULLIF($12, '')::uuid, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
		ON CONFLICT (send_id) DO UPDATE SET send_id = EXCLUDED.send_id
		RETURNING ref`,
		applyRef(), in.SendID, in.Role, in.Kind, in.Name, in.Category, in.Size, in.Channel, in.ProfileURL, in.Province, in.PlaceID, in.AreaID,
		in.PlaceOther, enc[0], enc[1], enc[2], enc[3], hash, in.Src, siteConsentVersion,
		in.District, in.Tambon, in.Station, in.NearPlace).Scan(&ref)
	switch {
	case pgCode(err) == "23503":
		writeErr(w, http.StatusBadRequest, "bad_request", "ไม่พบสถานที่นี้แล้ว กรุณาเลือกใหม่")
	case err != nil:
		s.internal(w, "site application", err)
	default:
		noteTarget(w, ref)
		writeJSON(w, http.StatusCreated, map[string]string{"ref": ref})
	}
}
