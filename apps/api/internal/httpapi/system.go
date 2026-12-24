package httpapi

// The console's status page: is each part of the platform working, and the
// switch that stops every new claim when something is wrong.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
)

// ---- stop new claims ----

const pauseEvery = 2 * time.Second

const claimsPausedText = "หยุดรับคูปองชั่วคราว กรุณาลองใหม่ภายหลัง คูปองที่รับไว้แล้วยังใช้ได้ตามปกติ"

type claimsPause struct {
	Paused    bool      `json:"paused"`
	Reason    string    `json:"reason"` // for other admins; customers do not see it
	ChangedBy string    `json:"changedBy"`
	ChangedAt time.Time `json:"changedAt"`
}

func (s *Server) loadPause(ctx context.Context) (p claimsPause, err error) {
	err = s.DB.QueryRow(ctx, `SELECT paused, reason, changed_by, changed_at FROM claims_pause`).
		Scan(&p.Paused, &p.Reason, &p.ChangedBy, &p.ChangedAt)
	return p, err
}

// WatchPause keeps s.paused as the database has it: a claim must not wait for
// a query. Every API instance follows within pauseEvery. While the database
// cannot be read the last answer stands. It returns after the first look, so
// a restart does not let claims through, and goes on until ctx ends.
func (s *Server) WatchPause(ctx context.Context) {
	failing := false
	look := func() {
		c, cancel := context.WithTimeout(ctx, pauseEvery)
		defer cancel()
		seen := s.pauseSeq.Load()
		p, err := s.loadPause(c)
		switch {
		case err == nil:
			failing = false
			// Read before a change made here meanwhile: the next look has it.
			if s.pauseSeq.Load() == seen {
				s.paused.Store(p.Paused)
			}
		case !failing && ctx.Err() == nil:
			failing = true
			s.Log.Error("claims pause", "err", err)
		}
	}
	look()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pauseEvery):
				look()
			}
		}
	}()
}

// GET /v1/admin/system/claims
func (s *Server) adminPause(w http.ResponseWriter, r *http.Request) {
	p, err := s.loadPause(r.Context())
	if err != nil {
		s.internal(w, "claims pause", err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// PUT /v1/admin/system/claims {paused, reason, code}: owners, with a fresh code.
func (s *Server) adminSetPause(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Paused *bool  `json:"paused"`
		Reason string `json:"reason"`
		Code   string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Paused == nil || utf8.RuneCountInString(in.Reason) > 200 {
		writeErr(w, http.StatusBadRequest, "bad_request", "เหตุผลยาวได้ไม่เกิน 200 ตัวอักษร")
		return
	}
	if !s.confirmCode(w, r, in.Code) {
		return
	}
	if !*in.Paused {
		in.Reason = ""
	}
	ctx := context.WithoutCancel(r.Context())
	p := claimsPause{Paused: *in.Paused, Reason: in.Reason, ChangedBy: adminFrom(r).Email}
	err := s.DB.QueryRow(ctx, `
		UPDATE claims_pause SET paused = $1, reason = $2, changed_by = $3, changed_at = now() RETURNING changed_at`,
		p.Paused, p.Reason, p.ChangedBy).Scan(&p.ChangedAt)
	if err != nil {
		s.internal(w, "set claims pause", err)
		return
	}
	s.pauseSeq.Add(1)
	s.paused.Store(p.Paused)
	action := "claims_resume"
	if p.Paused {
		action = "claims_pause"
	}
	s.auditAs(r, action, "", map[string]any{"reason": p.Reason})
	writeJSON(w, http.StatusOK, p)
}

// ---- status ----

// What a part can be. "off" is a choice, not a fault.
const (
	partOK   = "ok"
	partWarn = "warn"
	partDown = "down"
	partOff  = "off"
)

type systemPart struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Text  string `json:"text"`           // what was measured
	Todo  string `json:"todo,omitempty"` // what it means, or what to do about it
}

// GET /v1/admin/system: every part asked at once. Nothing here costs money:
// SMS and the language models are judged by what happened to real requests.
func (s *Server) adminSystem(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	checks := []func(context.Context) systemPart{
		s.checkDB, s.checkRedis, s.checkWorker, s.checkQueue, s.checkSMS, s.checkEmbed, s.checkLLM, s.checkBackup, s.checkRestore,
	}
	parts := make([]systemPart, len(checks))
	var wg sync.WaitGroup
	for i, check := range checks {
		wg.Go(func() { parts[i] = check(ctx) })
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, map[string]any{"at": time.Now(), "parts": parts})
}

// broken: the part could not be asked. Why is in the log, not on the page.
func (s *Server) broken(name, text, todo string, err error) systemPart {
	s.Log.Error("system check", "part", name, "err", err)
	return systemPart{name, partDown, text, todo}
}

func (s *Server) checkDB(ctx context.Context) systemPart {
	const name = "ฐานข้อมูล"
	start := time.Now()
	var one int
	if err := s.DB.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
		return s.broken(name, "ไม่ตอบ", "ดู log ของ postgres และ pgbouncer บน server", err)
	}
	took := time.Since(start)
	var size int64
	if err := s.DB.QueryRow(ctx, `SELECT pg_database_size(current_database())`).Scan(&size); err != nil {
		return s.broken(name, "อ่านขนาดข้อมูลไม่ได้", "ดู log ของ postgres และ pgbouncer บน server", err)
	}
	p := systemPart{Name: name, State: partOK, Text: fmt.Sprintf("ตอบใน %s ข้อมูล %s", millis(took), megabytes(size))}
	if took > 500*time.Millisecond {
		p.State, p.Todo = partWarn, "ตอบช้ากว่าปกติ"
	}
	return p
}

func (s *Server) checkRedis(ctx context.Context) systemPart {
	const name = "Redis (คิวและ cache)"
	start := time.Now()
	if err := s.Redis.Ping(ctx).Err(); err != nil {
		return s.broken(name, "ไม่ตอบ", "ลูกค้ารับคูปองไม่ได้ ดู log ของ redis บน server", err)
	}
	took := time.Since(start)
	info, err := s.Redis.Info(ctx, "memory").Result()
	if err != nil {
		return s.broken(name, "อ่านหน่วยความจำไม่ได้", "ดู log ของ redis บน server", err)
	}
	return redisPart(name, took, infoInt(info, "used_memory"), infoInt(info, "maxmemory"))
}

// redisPart: ours refuses writes when full (queue data is never dropped), so
// nobody could claim.
func redisPart(name string, took time.Duration, used, limit int64) systemPart {
	p := systemPart{Name: name, State: partOK, Text: fmt.Sprintf("ตอบใน %s ใช้หน่วยความจำ %s", millis(took), megabytes(used))}
	if limit > 0 {
		pct := used * 100 / limit
		p.Text += fmt.Sprintf(" จาก %s (%d%%)", megabytes(limit), pct)
		const todo = "ถ้าเต็ม ลูกค้าจะรับคูปองไม่ได้ เพิ่ม REDIS_MAXMEMORY ใน .env"
		if pct >= 95 {
			p.State, p.Todo = partDown, todo
		} else if pct >= 75 {
			p.State, p.Todo = partWarn, todo
		}
	}
	return p
}

func infoInt(info, key string) int64 {
	for line := range strings.Lines(info) {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return n
		}
	}
	return 0
}

func (s *Server) checkWorker(ctx context.Context) systemPart {
	const name = "Worker (จัดสรรสิทธิ์)"
	now := time.Now()
	n, last, err := s.Queue.Workers(ctx, now.Add(-time.Minute))
	if err != nil {
		return s.broken(name, "ตรวจไม่ได้ เพราะอ่าน Redis ไม่ได้", "", err)
	}
	if n > 0 {
		return systemPart{Name: name, State: partOK, Text: "ทำงานอยู่"}
	}
	p := systemPart{name, partDown, "ไม่พบการทำงาน", "คนที่กดรับคูปองแบบคิวจะค้างรอ ดู log ของ worker บน server"}
	if !last.IsZero() {
		p.Text = "หยุดไป " + ago(now.Sub(last))
	}
	return p
}

func (s *Server) checkQueue(ctx context.Context) systemPart {
	const name = "คิวรับคูปอง"
	n, oldest, err := s.Queue.Waiting(ctx)
	if err != nil {
		return s.broken(name, "ตรวจไม่ได้ เพราะอ่าน Redis ไม่ได้", "", err)
	}
	var wait time.Duration
	if !oldest.IsZero() {
		wait = time.Since(oldest)
	}
	return queuePart(name, n, wait)
}

// queuePart: a long queue is normal in a big drop; a long wait is not.
func queuePart(name string, n int64, wait time.Duration) systemPart {
	if n == 0 {
		return systemPart{Name: name, State: partOK, Text: "ไม่มีคนรอ"}
	}
	p := systemPart{Name: name, State: partOK, Text: fmt.Sprintf("รออยู่ %d คน นานสุด %s", n, ago(wait))}
	switch {
	case wait > 5*time.Minute:
		p.State, p.Todo = partDown, "คิวไม่เดิน ดู worker และฐานข้อมูล ระหว่างแก้ควรหยุดรับคูปองชั่วคราว"
	case wait > 30*time.Second:
		p.State, p.Todo = partWarn, "รอนานกว่าปกติ"
	}
	return p
}

// How sending OTPs went: one hash, so the page needs no test SMS.
const smsHealthKey = "health:sms"

// smsDayKey counts the messages sent on a day (Thai time), for the cost.
func smsDayKey(t time.Time) string { return "sms:day:" + t.In(ict).Format("2006-01-02") }

// smsResult remembers whether the provider took a message. A number that asks
// too often is that number's doing, not the provider's.
func (s *Server) smsResult(ctx context.Context, err error) {
	if errors.Is(err, phone.ErrRateLimited) {
		return
	}
	ctx = context.WithoutCancel(ctx)
	pipe := s.Redis.Pipeline()
	if err == nil {
		pipe.HSet(ctx, smsHealthKey, "ok", time.Now().Unix(), "fails", 0)
		day := smsDayKey(time.Now())
		pipe.Incr(ctx, day)
		pipe.Expire(ctx, day, 40*24*time.Hour)
	} else {
		pipe.HIncrBy(ctx, smsHealthKey, "fails", 1)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		s.Log.Warn("sms health", "err", err)
	}
}

func (s *Server) checkSMS(ctx context.Context) systemPart {
	const name = "SMS (ส่งรหัส OTP)"
	if s.OTPFixedCode != "" {
		return systemPart{name, partWarn, "โหมดทดสอบ ใช้รหัส OTP ตายตัว", "ห้ามใช้ใน Production ลบ OTP_FIXED_CODE ออกจาก .env"}
	}
	if _, ok := s.OTP.SMS.(phone.ConsoleSender); ok {
		return systemPart{name, partWarn, "ยังไม่ส่ง SMS จริง", "ตั้ง OTP_PROVIDER ใน .env"}
	}
	v, err := s.Redis.HGetAll(ctx, smsHealthKey).Result()
	if err != nil {
		return s.broken(name, "ตรวจไม่ได้ เพราะอ่าน Redis ไม่ได้", "", err)
	}
	fails, _ := strconv.Atoi(v["fails"])
	var last time.Time
	if n, _ := strconv.ParseInt(v["ok"], 10, 64); n > 0 {
		last = time.Unix(n, 0)
	}
	p := smsPart(name, fails, last, time.Now())
	if n, err := s.Redis.Get(ctx, smsDayKey(time.Now())).Int(); err == nil && n > 0 {
		p.Text += fmt.Sprintf(" · วันนี้ส่ง %d ข้อความ", n)
	}
	return s.budgetPart(ctx, p, time.Now())
}

func smsPart(name string, fails int, last, now time.Time) systemPart {
	sent := "ยังไม่เคยส่งสำเร็จ"
	if !last.IsZero() {
		sent = "ส่งสำเร็จล่าสุด " + ago(now.Sub(last)) + "ที่แล้ว"
	}
	switch {
	case fails >= 3:
		return systemPart{name, partDown, fmt.Sprintf("ส่งไม่สำเร็จ %d ครั้งติดกัน %s", fails, sent), "ลูกค้าใหม่ยืนยันเบอร์ไม่ได้ ตรวจเครดิตและสถานะของผู้ให้บริการ SMS"}
	case fails > 0:
		return systemPart{name, partWarn, fmt.Sprintf("ครั้งล่าสุดส่งไม่สำเร็จ %s", sent), "ถ้าเกิดซ้ำ ตรวจเครดิตของผู้ให้บริการ SMS"}
	case last.IsZero():
		return systemPart{Name: name, State: partOK, Text: "ตั้งค่าแล้ว ยังไม่มีการส่ง"}
	}
	return systemPart{Name: name, State: partOK, Text: sent}
}

func (s *Server) checkEmbed(ctx context.Context) systemPart {
	const name = "ค้นหาตามความหมาย (embed)"
	if s.Embed == nil {
		return systemPart{Name: name, State: partOff, Text: "ปิดอยู่ ค้นด้วยคำได้ตามปกติ"}
	}
	start := time.Now()
	if _, err := s.Embed.Embed(ctx, []string{"คูปอง"}); err != nil {
		p := s.broken(name, "ไม่ตอบ", "ค้นด้วยคำยังใช้ได้ ดู log ของ embed บน server", err)
		p.State = partWarn
		return p
	}
	return systemPart{Name: name, State: partOK, Text: "ตอบใน " + millis(time.Since(start))}
}

func (s *Server) checkLLM(context.Context) systemPart {
	const name = "AI อ่านคำค้นยาว"
	if s.Interpreter == nil {
		return systemPart{Name: name, State: partOff, Text: "ปิดอยู่ ค้นหาได้ตามปกติ"}
	}
	if down := s.Interpreter.Resting(); len(down) > 0 {
		return systemPart{name, partWarn, "เพิ่งเรียกไม่สำเร็จ: " + strings.Join(down, ", "), "ค้นหายังใช้ได้ ตรวจเครดิตหรือ API key ถ้าเกิดซ้ำ"}
	}
	return systemPart{Name: name, State: partOK, Text: "เปิดอยู่ ไม่พบปัญหาในนาทีที่ผ่านมา"}
}

func (s *Server) checkBackup(ctx context.Context) systemPart {
	return s.jobPart(ctx, "Backup ฐานข้อมูล", "backup", 26*time.Hour, "ตั้ง cron ตาม docs/deploy-vps.md หรือดู /var/log/platform-backup.log")
}

func (s *Server) checkRestore(ctx context.Context) systemPart {
	p := s.jobPart(ctx, "ทดสอบกู้คืน backup", "restore_test", 8*24*time.Hour, "backup ที่ไม่เคยลองกู้คืน ยังไม่แน่ว่าใช้ได้ รัน scripts/db-restore-test.sh")
	if p.State == partDown {
		p.State = partWarn
	}
	return p
}

func (s *Server) jobPart(ctx context.Context, name, job string, within time.Duration, todo string) systemPart {
	var at time.Time
	var detail string
	err := s.DB.QueryRow(ctx, `SELECT ok_at, detail FROM system_jobs WHERE name = $1`, job).Scan(&at, &detail)
	if errors.Is(err, pgx.ErrNoRows) {
		return systemPart{name, partDown, "ยังไม่มีบันทึกว่าเคยทำสำเร็จ", todo}
	}
	if err != nil {
		return s.broken(name, "ตรวจไม่ได้ เพราะอ่านฐานข้อมูลไม่ได้", "", err)
	}
	age := time.Since(at)
	p := systemPart{Name: name, State: partOK, Text: "สำเร็จล่าสุด " + ago(age) + "ที่แล้ว"}
	if detail != "" {
		p.Text += " (" + detail + ")"
	}
	if age > within {
		p.State, p.Todo = partDown, todo
	}
	return p
}

func millis(d time.Duration) string { return fmt.Sprintf("%d ms", max(d.Milliseconds(), 1)) }

func megabytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", max((n+1<<19)>>20, 1))
}

// ago: a length of time in its largest unit.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d วินาที", max(int(d.Seconds()), 0))
	case d < time.Hour:
		return fmt.Sprintf("%d นาที", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d ชั่วโมง", int(d.Hours()))
	}
	return fmt.Sprintf("%d วัน", int(d.Hours()/24))
}
