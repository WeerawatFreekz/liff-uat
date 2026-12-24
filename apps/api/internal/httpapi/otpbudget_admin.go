package httpapi

// The OTP ceilings in Admin: everyone with system.view sees what is used and
// left; changing them is a Super Admin's, with their 6-digit code, and both
// the old and the new values go to the Activity log.

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// otpCeilingMax keeps a slip of the finger from meaning "no ceiling".
const otpCeilingMax = 10_000_000

type budgetRow struct {
	Span  string `json:"span"` // hour | day | month
	Limit int    `json:"limit"`
	Used  int    `json:"used"`
	Left  int    `json:"left"`
}

type budgetView struct {
	Rows      []budgetRow `json:"rows"`
	Limits    otpLimits   `json:"limits"`
	Alerts    []int       `json:"alerts"`
	ChangedBy string      `json:"changedBy"` // "" = the values in .env
	ChangedAt *time.Time  `json:"changedAt"`
}

func (s *Server) budgetView(ctx context.Context) (budgetView, error) {
	b, err := s.otpBudget(ctx)
	if err != nil {
		return budgetView{}, err
	}
	spans := budgetSpans(b.otpLimits, time.Now())
	used, err := s.budgetUsed(ctx, spans[:])
	if err != nil {
		return budgetView{}, err
	}
	v := budgetView{Limits: b.otpLimits, Alerts: budgetAlerts, ChangedBy: b.ChangedBy, ChangedAt: b.ChangedAt}
	for i, x := range spans {
		v.Rows = append(v.Rows, budgetRow{x.name, x.limit, used[i], max(x.limit-used[i], 0)})
	}
	return v, nil
}

// GET /v1/admin/system/otp-budget
func (s *Server) adminOTPBudget(w http.ResponseWriter, r *http.Request) {
	v, err := s.budgetView(r.Context())
	if err != nil {
		s.internal(w, "otp budget", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// PUT /v1/admin/system/otp-budget {hour, day, month, reason, code}
func (s *Server) adminSetOTPBudget(w http.ResponseWriter, r *http.Request) {
	var in struct {
		otpLimits
		Reason string `json:"reason"`
		Code   string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	for _, n := range []int{in.Hour, in.Day, in.Month} {
		if n < 1 || n > otpCeilingMax {
			writeErr(w, http.StatusBadRequest, "bad_request", "เพดานต้องเป็นตัวเลข 1 ถึง 10,000,000")
			return
		}
	}
	if utf8.RuneCountInString(in.Reason) > 200 {
		writeErr(w, http.StatusBadRequest, "bad_request", "เหตุผลยาวได้ไม่เกิน 200 ตัวอักษร")
		return
	}
	if !s.confirmCode(w, r, in.Code) {
		return
	}
	ctx := context.WithoutCancel(r.Context())
	was, err := s.otpBudget(ctx)
	if err != nil {
		s.internal(w, "otp budget", err)
		return
	}
	if _, err := s.DB.Exec(ctx, `
		INSERT INTO otp_budget (per_hour, per_day, per_month, changed_by) VALUES ($1, $2, $3, $4)
		ON CONFLICT (one) DO UPDATE SET per_hour = $1, per_day = $2, per_month = $3, changed_by = $4, changed_at = now()`,
		in.Hour, in.Day, in.Month, adminFrom(r).Email); err != nil {
		s.internal(w, "set otp budget", err)
		return
	}
	s.auditAs(r, "otp_budget_set", "", map[string]any{"from": was.otpLimits, "to": in.otpLimits, "reason": in.Reason})
	s.adminOTPBudget(w, r.WithContext(ctx))
}
