package httpapi

// Where coupons can be used, where they were used, and which province a
// customer says they live in. The last is for sending offers by province
// later: LINE's own area filter knows eight zones of Thailand, not provinces.

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type region struct {
	Name      string   `json:"name"`
	Provinces []string `json:"provinces"`
}

var regions = []region{
	{"กรุงเทพฯ และปริมณฑล", []string{"กรุงเทพมหานคร", "นครปฐม", "นนทบุรี", "ปทุมธานี", "สมุทรปราการ", "สมุทรสาคร"}},
	{"ภาคกลาง", []string{"กำแพงเพชร", "ชัยนาท", "นครนายก", "นครสวรรค์", "พระนครศรีอยุธยา", "พิจิตร", "พิษณุโลก", "เพชรบูรณ์",
		"ลพบุรี", "สมุทรสงคราม", "สระบุรี", "สิงห์บุรี", "สุโขทัย", "สุพรรณบุรี", "อ่างทอง", "อุทัยธานี"}},
	{"ภาคเหนือ", []string{"เชียงราย", "เชียงใหม่", "น่าน", "พะเยา", "แพร่", "แม่ฮ่องสอน", "ลำปาง", "ลำพูน", "อุตรดิตถ์"}},
	{"ภาคตะวันออกเฉียงเหนือ", []string{"กาฬสินธุ์", "ขอนแก่น", "ชัยภูมิ", "นครพนม", "นครราชสีมา", "บึงกาฬ", "บุรีรัมย์", "มหาสารคาม",
		"มุกดาหาร", "ยโสธร", "ร้อยเอ็ด", "เลย", "ศรีสะเกษ", "สกลนคร", "สุรินทร์", "หนองคาย", "หนองบัวลำภู", "อำนาจเจริญ", "อุดรธานี", "อุบลราชธานี"}},
	{"ภาคตะวันออก", []string{"จันทบุรี", "ฉะเชิงเทรา", "ชลบุรี", "ตราด", "ปราจีนบุรี", "ระยอง", "สระแก้ว"}},
	{"ภาคตะวันตก", []string{"กาญจนบุรี", "ตาก", "ประจวบคีรีขันธ์", "เพชรบุรี", "ราชบุรี"}},
	{"ภาคใต้", []string{"กระบี่", "ชุมพร", "ตรัง", "นครศรีธรรมราช", "นราธิวาส", "ปัตตานี", "พังงา", "พัทลุง", "ภูเก็ต", "ยะลา",
		"ระนอง", "สงขลา", "สตูล", "สุราษฎร์ธานี"}},
}

var provinceOrder = func() map[string]int {
	m := map[string]int{}
	for _, r := range regions {
		for _, p := range r.Provinces {
			m[p] = len(m)
		}
	}
	return m
}()

func isProvince(p string) bool { _, ok := provinceOrder[p]; return ok }

// cleanProvinces: in the list's order, each once; ok = false for an unknown name.
func cleanProvinces(in []string) (out []string, ok bool) {
	out = []string{}
	for _, p := range in {
		if !isProvince(p) {
			return nil, false
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return provinceOrder[a] - provinceOrder[b] })
	return out, true
}

const maxSeries = 60

// cleanSeries: a campaign's name as it is kept. nearKey is not one, only
// banners and shelves may name it.
func cleanSeries(s string) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	return s, utf8.RuneCountInString(s) <= maxSeries && s != nearKey
}

const (
	badProvince = "ไม่รู้จักจังหวัดนี้"
	badSeries   = "ชื่อแคมเปญยาวได้ไม่เกิน 60 ตัวอักษร"
)

// GET /v1/provinces — the list every screen chooses from.
func (s *Server) listProvinces(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	writeJSON(w, http.StatusOK, regions)
}

// PUT /v1/me/province {province, offers} — two separate answers: where they
// live ("" takes it back), and whether they want offers over LINE for it and
// for the places they claim or use coupons at.
func (s *Server) setProvince(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		Province string `json:"province"`
		Offers   bool   `json:"offers"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Province != "" && !isProvince(in.Province) {
		writeErr(w, http.StatusBadRequest, "bad_request", badProvince)
		return
	}
	if _, err := s.DB.Exec(r.Context(), `
		UPDATE users SET province = $2,
		       offers_consent_at = CASE WHEN $3 THEN COALESCE(offers_consent_at, now()) END
		WHERE id = $1`, sess.UserID, in.Province, in.Offers); err != nil {
		s.internal(w, "save province", err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

type provincePeople struct {
	Province string `json:"province"`
	People   int    `json:"people"`
	Agreed   int    `json:"agreed"` // of those, want offers over LINE
}

// GET /v1/admin/provinces — how many customers told us each province. Counts
// only: who they are does not leave the database.
func (s *Server) adminProvinces(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT province, count(*)::int, count(offers_consent_at)::int FROM users
		WHERE phone_verified_at IS NOT NULL GROUP BY 1`)
	if err != nil {
		s.internal(w, "customer provinces", err)
		return
	}
	out := struct {
		Customers int              `json:"customers"` // with a verified phone, told or not
		Agreed    int              `json:"agreed"`    // of those, want offers over LINE
		Provinces []provincePeople `json:"provinces"`
	}{Provinces: []provincePeople{}}
	var p provincePeople
	if _, err := pgx.ForEachRow(rows, []any{&p.Province, &p.People, &p.Agreed}, func() error {
		out.Customers += p.People
		out.Agreed += p.Agreed
		if p.Province != "" {
			out.Provinces = append(out.Provinces, p)
		}
		return nil
	}); err != nil {
		s.internal(w, "customer provinces", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
