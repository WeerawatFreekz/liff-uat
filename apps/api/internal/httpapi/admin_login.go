package httpapi

// Console, "การเข้าสู่ระบบของลูกค้า": how long a sign-in lasts, the youngest
// age, the links next to the consent box, and how many SMS were sent a day.
// Owners only: these are security settings.

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type loginSettings struct {
	WebIdleMinutes  int    `json:"webIdleMinutes"`
	WebMaxDays      int    `json:"webMaxDays"`
	WebShortMinutes int    `json:"webShortMinutes"`
	LineMaxDays     int    `json:"lineMaxDays"`
	MinAge          int    `json:"minAge"`
	TermsURL        string `json:"termsUrl"`
	PrivacyURL      string `json:"privacyUrl"`
}

type smsDay struct {
	Day  string `json:"day"`
	Sent int    `json:"sent"`
}

// GET /v1/admin/login
func (s *Server) adminLoginSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var out struct {
		loginSettings
		UpdatedBy string    `json:"updatedBy"`
		UpdatedAt time.Time `json:"updatedAt"`
		SMS       []smsDay  `json:"sms"` // the last 14 days, newest first
	}
	err := s.DB.QueryRow(ctx, `SELECT web_idle_minutes, web_max_days, web_short_minutes, line_max_days, min_age, terms_url, privacy_url,
		updated_by, updated_at FROM login_settings`).Scan(&out.WebIdleMinutes, &out.WebMaxDays, &out.WebShortMinutes, &out.LineMaxDays,
		&out.MinAge, &out.TermsURL, &out.PrivacyURL, &out.UpdatedBy, &out.UpdatedAt)
	if err != nil {
		s.internal(w, "login settings", err)
		return
	}
	now := time.Now()
	keys := make([]string, 14)
	for i := range keys {
		keys[i] = smsDayKey(now.AddDate(0, 0, -i))
	}
	vals, _ := s.Redis.MGet(ctx, keys...).Result()
	for i, k := range keys {
		d := smsDay{Day: strings.TrimPrefix(k, "sms:day:")}
		if i < len(vals) {
			if v, ok := vals[i].(string); ok {
				d.Sent, _ = strconv.Atoi(v)
			}
		}
		out.SMS = append(out.SMS, d)
	}
	writeJSON(w, http.StatusOK, out)
}

// validLoginSettings says what is wrong, in Thai, or "".
func validLoginSettings(in *loginSettings) string {
	in.TermsURL, in.PrivacyURL = strings.TrimSpace(in.TermsURL), strings.TrimSpace(in.PrivacyURL)
	switch {
	case in.WebIdleMinutes < 5 || in.WebIdleMinutes > 43200:
		return "เว็บ (จดจำเครื่องนี้): ไม่ได้ใช้งานได้ 5 นาที ถึง 30 วัน"
	case in.WebMaxDays < 1 || in.WebMaxDays > 365:
		return "เว็บ: อายุสูงสุด 1 ถึง 365 วัน"
	case in.WebIdleMinutes > in.WebMaxDays*24*60:
		return "เว็บ: เวลาที่ไม่ได้ใช้งานต้องไม่เกินอายุสูงสุด"
	case in.WebShortMinutes < 5 || in.WebShortMinutes > 1440:
		return "เว็บ (ไม่จดจำเครื่อง): 5 นาที ถึง 24 ชั่วโมง"
	case in.LineMaxDays < 1 || in.LineMaxDays > 365:
		return "LINE: อายุสูงสุด 1 ถึง 365 วัน"
	case in.MinAge < 0 || in.MinAge > 25:
		return "อายุขั้นต่ำ 0 ถึง 25 ปี (0 = ไม่จำกัด)"
	}
	for _, u := range []string{in.TermsURL, in.PrivacyURL} {
		if u == "" {
			continue
		}
		p, err := url.Parse(u)
		if err != nil || p.Scheme != "https" || p.Host == "" || len(u) > 500 {
			return "ลิงก์ต้องขึ้นต้นด้วย https://"
		}
	}
	return ""
}

// PUT /v1/admin/login
func (s *Server) adminSaveLogin(w http.ResponseWriter, r *http.Request) {
	var in loginSettings
	if !readJSON(w, r, &in) {
		return
	}
	if msg := validLoginSettings(&in); msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	a := adminFrom(r)
	if _, err := s.DB.Exec(r.Context(), `UPDATE login_settings SET web_idle_minutes = $1, web_max_days = $2, web_short_minutes = $3,
		line_max_days = $4, min_age = $5, terms_url = $6, privacy_url = $7, updated_by = $8, updated_at = now()`,
		in.WebIdleMinutes, in.WebMaxDays, in.WebShortMinutes, in.LineMaxDays, in.MinAge, in.TermsURL, in.PrivacyURL, a.Email); err != nil {
		s.internal(w, "save login settings", err)
		return
	}
	s.forgetLoginRules()
	s.auditAs(r, "login_settings", "", map[string]any{
		"webIdleMinutes": in.WebIdleMinutes, "webMaxDays": in.WebMaxDays, "webShortMinutes": in.WebShortMinutes,
		"lineMaxDays": in.LineMaxDays, "minAge": in.MinAge, "termsUrl": in.TermsURL, "privacyUrl": in.PrivacyURL,
	})
	s.adminLoginSettings(w, r)
}
