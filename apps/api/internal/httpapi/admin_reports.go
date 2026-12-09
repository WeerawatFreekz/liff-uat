package httpapi

// Admin, รายงานทางอีเมล: reports admins build and send by email every day,
// week or month. Counts only. Recipients can be any address, so every change
// is in admin_audit, and scripts (ADMIN_TOKEN) cannot touch them.

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reports"
)

type reportSend struct {
	At         time.Time `json:"at"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	Recipients []string  `json:"recipients"`
	Test       bool      `json:"test"`
	OK         bool      `json:"ok"`
	Error      string    `json:"error"`
}

type reportOut struct {
	reports.Schedule
	Last *reportSend `json:"last"`
}

// GET /v1/admin/reports
func (s *Server) adminReports(w http.ResponseWriter, r *http.Request) {
	list, err := reports.List(r.Context(), s.DB)
	if err != nil {
		s.Log.Error("reports", "err", err)
		writeErr(w, http.StatusInternalServerError, "server_error", "โหลดรายงานไม่สำเร็จ")
		return
	}
	last := map[string]*reportSend{}
	rows, err := s.DB.Query(r.Context(), `
		SELECT DISTINCT ON (report_id) report_id::text, at, period_from::text, period_to::text, recipients, test, ok, error
		FROM report_sends ORDER BY report_id, at DESC`)
	if err == nil {
		var id string
		var x reportSend
		_, err = pgx.ForEachRow(rows, []any{&id, &x.At, &x.From, &x.To, &x.Recipients, &x.Test, &x.OK, &x.Error}, func() error {
			c := x
			last[id] = &c
			return nil
		})
	}
	if err != nil {
		s.Log.Error("reports", "err", err)
	}
	out := make([]reportOut, 0, len(list))
	for _, sc := range list {
		out = append(out, reportOut{sc, last[sc.ID]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": out, "mailReady": s.Reports.Mail.Ready()})
}

// GET /v1/admin/reports/{id}/sends: the last 30.
func (s *Server) adminReportSends(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT at, period_from::text, period_to::text, recipients, test, ok, error
		FROM report_sends WHERE report_id = $1 ORDER BY at DESC LIMIT 30`, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายงานนี้")
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reportSend, error) {
		var x reportSend
		return x, row.Scan(&x.At, &x.From, &x.To, &x.Recipients, &x.Test, &x.OK, &x.Error)
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายงานนี้")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sends": out})
}

type reportOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Shop     string `json:"shop,omitempty"`
	ShopID   string `json:"shopId,omitempty"`
	Category string `json:"category,omitempty"`
	Ended    bool   `json:"ended,omitempty"`
}

// GET /v1/admin/reports/options: shops and coupons to filter by.
func (s *Server) adminReportOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.DB.Query(ctx, `SELECT id::text, name FROM workspaces ORDER BY lower(name)`)
	var shops, camps []reportOption
	if err == nil {
		shops, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (reportOption, error) {
			var o reportOption
			return o, row.Scan(&o.ID, &o.Name)
		})
	}
	if err == nil {
		rows, err = s.DB.Query(ctx, `
			SELECT c.id::text, c.title, w.name, w.id::text, c.category, c.status = 'closed' OR c.closes_at <= now()
			FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id ORDER BY c.closes_at <= now(), lower(c.title)`)
	}
	if err == nil {
		camps, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (reportOption, error) {
			var o reportOption
			return o, row.Scan(&o.ID, &o.Name, &o.Shop, &o.ShopID, &o.Category, &o.Ended)
		})
	}
	if err != nil {
		s.Log.Error("report options", "err", err)
		writeErr(w, http.StatusInternalServerError, "server_error", "โหลดตัวเลือกไม่สำเร็จ")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shops": shops, "campaigns": camps})
}

type reportInput struct {
	Name       string       `json:"name"`
	Spec       reports.Spec `json:"spec"`
	Every      string       `json:"every"`
	Weekday    int          `json:"weekday"`
	Monthday   int          `json:"monthday"`
	Hour       int          `json:"hour"`
	Recipients []string     `json:"recipients"`
	Enabled    bool         `json:"enabled"`
}

func (in *reportInput) clean(full bool) error {
	in.Name = strings.TrimSpace(in.Name)
	if !slices.Contains(reports.Everys, in.Every) {
		return errors.New("เลือกรอบการส่ง")
	}
	if err := in.Spec.Clean(); err != nil {
		return err
	}
	if !full {
		return nil
	}
	if n := len([]rune(in.Name)); n < 1 || n > 120 {
		return errors.New("ตั้งชื่อรายงาน (ไม่เกิน 120 ตัวอักษร)")
	}
	if in.Weekday < 1 || in.Weekday > 7 || in.Monthday < 1 || in.Monthday > 28 || in.Hour < 0 || in.Hour > 23 {
		return errors.New("วันหรือเวลาที่ส่งไม่ถูกต้อง")
	}
	to, err := reports.CleanRecipients(in.Recipients)
	if err != nil {
		return err
	}
	in.Recipients = to
	return nil
}

// specJSON: PgBouncer runs queries without asking Postgres for the types, so
// jsonb goes as text.
func (in *reportInput) specJSON() string {
	b, _ := json.Marshal(in.Spec)
	return string(b)
}

func (in *reportInput) nextAt() *time.Time {
	if !in.Enabled {
		return nil
	}
	t := reports.NextRun(in.Every, in.Weekday, in.Monthday, in.Hour, time.Now())
	return &t
}

// POST /v1/admin/reports/preview: the email as it would be sent now.
func (s *Server) adminReportPreview(w http.ResponseWriter, r *http.Request) {
	var in reportInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := in.clean(false); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	if !s.allow(r.Context(), "rl:report:preview:"+adminFrom(r).ID, 120, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ดูตัวอย่างบ่อยเกินไป รอสักครู่")
		return
	}
	name := in.Name
	if name == "" {
		name = "รายงานใหม่"
	}
	p := reports.PeriodFor(in.Every, time.Now())
	res, err := reports.Build(r.Context(), s.DB, in.Spec, in.Every, p)
	if err != nil {
		s.Log.Error("report preview", "err", err)
		writeErr(w, http.StatusInternalServerError, "server_error", "คำนวณรายงานไม่สำเร็จ")
		return
	}
	labels, err := reports.LabelsFor(r.Context(), s.DB, in.Spec)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "server_error", "คำนวณรายงานไม่สำเร็จ")
		return
	}
	html, err := res.HTML(name, labels, s.Reports.AdminURL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "server_error", "คำนวณรายงานไม่สำเร็จ")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"html": html, "subject": reports.Subject(name, in.Every, p), "period": reports.PeriodLabel(in.Every, p),
	})
}

// POST /v1/admin/reports
func (s *Server) adminReportCreate(w http.ResponseWriter, r *http.Request) {
	var in reportInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := in.clean(true); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	var n int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM report_schedules`).Scan(&n); err == nil && n >= 200 {
		writeErr(w, http.StatusBadRequest, "too_many", "มีรายงานครบ 200 รายการแล้ว ลบรายงานที่ไม่ใช้ก่อน")
		return
	}
	who := adminFrom(r).Email
	var id string
	if err := s.DB.QueryRow(r.Context(), `
		INSERT INTO report_schedules (name, spec, every, weekday, monthday, hour, recipients, enabled, next_at, created_by, updated_by)
		VALUES ($1, $2::jsonb, $3, $4, $5, $6, $7, $8, $9, $10, $10) RETURNING id::text`,
		in.Name, in.specJSON(), in.Every, in.Weekday, in.Monthday, in.Hour, in.Recipients, in.Enabled, in.nextAt(), who).Scan(&id); err != nil {
		s.Log.Error("report create", "err", err)
		writeErr(w, http.StatusInternalServerError, "server_error", "บันทึกรายงานไม่สำเร็จ")
		return
	}
	s.auditAs(r, "report_create", id, map[string]any{"name": in.Name, "every": in.Every, "recipients": in.Recipients, "enabled": in.Enabled})
	sc, _ := reports.Load(r.Context(), s.DB, id)
	writeJSON(w, http.StatusCreated, sc)
}

// PUT /v1/admin/reports/{id}
func (s *Server) adminReportUpdate(w http.ResponseWriter, r *http.Request) {
	var in reportInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := in.clean(true); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	id := r.PathValue("id")
	old, err := reports.Load(r.Context(), s.DB, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายงานนี้")
		return
	}
	tag, err := s.DB.Exec(r.Context(), `
		UPDATE report_schedules SET name = $2, spec = $3::jsonb, every = $4, weekday = $5, monthday = $6, hour = $7,
			recipients = $8, enabled = $9, next_at = $10, updated_by = $11, updated_at = now()
		WHERE id = $1`,
		id, in.Name, in.specJSON(), in.Every, in.Weekday, in.Monthday, in.Hour, in.Recipients, in.Enabled, in.nextAt(), adminFrom(r).Email)
	if err != nil || tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายงานนี้")
		return
	}
	detail := map[string]any{"name": in.Name, "every": in.Every, "enabled": in.Enabled}
	var added, removed []string
	for _, e := range in.Recipients {
		if !slices.Contains(old.Recipients, e) {
			added = append(added, e)
		}
	}
	for _, e := range old.Recipients {
		if !slices.Contains(in.Recipients, e) {
			removed = append(removed, e)
		}
	}
	if len(added) > 0 {
		detail["added"] = added
	}
	if len(removed) > 0 {
		detail["removed"] = removed
	}
	s.auditAs(r, "report_update", id, detail)
	sc, _ := reports.Load(r.Context(), s.DB, id)
	writeJSON(w, http.StatusOK, sc)
}

// DELETE /v1/admin/reports/{id}
func (s *Server) adminReportDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var name string
	if err := s.DB.QueryRow(r.Context(), `DELETE FROM report_schedules WHERE id = $1 RETURNING name`, id).Scan(&name); err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายงานนี้")
		return
	}
	s.auditAs(r, "report_delete", id, map[string]any{"name": name})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /v1/admin/reports/{id}/test: sends the saved report now, only to the
// admin who asked.
func (s *Server) adminReportTest(w http.ResponseWriter, r *http.Request) {
	a := adminFrom(r)
	sc, err := reports.Load(r.Context(), s.DB, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบรายงานนี้")
		return
	}
	if !s.Reports.Mail.Ready() {
		writeErr(w, http.StatusServiceUnavailable, "mail_off", reports.ErrNoMail.Error())
		return
	}
	if !s.allow(r.Context(), "rl:report:test:"+a.ID, 10, time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ส่งทดสอบได้ชั่วโมงละ 10 ครั้ง")
		return
	}
	s.auditAs(r, "report_test", sc.ID, map[string]any{"name": sc.Name})
	if err := s.Reports.Deliver(r.Context(), sc, []string{a.Email}, true, time.Now()); err != nil {
		s.Log.Warn("report test", "report", sc.ID, "err", err)
		writeErr(w, http.StatusBadGateway, "send_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"to": a.Email})
}
