package reports

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Schedule is one saved report.
type Schedule struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Spec       Spec       `json:"spec"`
	Every      string     `json:"every"`
	Weekday    int        `json:"weekday"`
	Monthday   int        `json:"monthday"`
	Hour       int        `json:"hour"`
	Recipients []string   `json:"recipients"`
	Enabled    bool       `json:"enabled"`
	NextAt     *time.Time `json:"nextAt"`
	CreatedBy  string     `json:"createdBy"`
	UpdatedBy  string     `json:"updatedBy"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

const scheduleCols = `id::text, name, spec, every, weekday, monthday, hour, recipients, enabled, next_at, created_by, updated_by, updated_at`

func scanSchedule(r pgx.Row) (Schedule, error) {
	var s Schedule
	err := r.Scan(&s.ID, &s.Name, &s.Spec, &s.Every, &s.Weekday, &s.Monthday, &s.Hour, &s.Recipients, &s.Enabled, &s.NextAt,
		&s.CreatedBy, &s.UpdatedBy, &s.UpdatedAt)
	return s, err
}

func Load(ctx context.Context, db *pgxpool.Pool, id string) (Schedule, error) {
	return scanSchedule(db.QueryRow(ctx, `SELECT `+scheduleCols+` FROM report_schedules WHERE id = $1`, id))
}

func List(ctx context.Context, db *pgxpool.Pool) ([]Schedule, error) {
	rows, err := db.Query(ctx, `SELECT `+scheduleCols+` FROM report_schedules ORDER BY lower(name), created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Schedule, error) { return scanSchedule(r) })
}

// LabelsFor names the shops and coupons a spec is filtered to.
func LabelsFor(ctx context.Context, db *pgxpool.Pool, s Spec) (Labels, error) {
	var l Labels
	if len(s.Shops) > 0 {
		if err := db.QueryRow(ctx, `SELECT coalesce(array_agg(name ORDER BY name), '{}') FROM workspaces WHERE id = ANY($1::uuid[])`,
			s.Shops).Scan(&l.Shops); err != nil {
			return l, err
		}
	}
	if len(s.Campaigns) > 0 {
		if err := db.QueryRow(ctx, `SELECT coalesce(array_agg(title ORDER BY title), '{}') FROM campaigns WHERE id = ANY($1::uuid[])`,
			s.Campaigns).Scan(&l.Campaigns); err != nil {
			return l, err
		}
	}
	return l, nil
}

// Sender builds a report and emails it.
type Sender struct {
	DB       *pgxpool.Pool
	Mail     *Resend
	AdminURL string
}

// Deliver sends report sc for the period it covers at "at" to each address,
// and keeps a record of it. A test send goes to the admin who asked.
func (s *Sender) Deliver(ctx context.Context, sc Schedule, to []string, test bool, at time.Time) error {
	p := PeriodFor(sc.Every, at)
	err := s.deliver(ctx, sc, p, to)
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if _, e := s.DB.Exec(context.WithoutCancel(ctx), `
		INSERT INTO report_sends (report_id, period_from, period_to, recipients, test, ok, error) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		sc.ID, p.From.Format("2006-01-02"), p.LastDay().Format("2006-01-02"), to, test, err == nil, msg); e != nil && err == nil {
		err = e
	}
	return err
}

func (s *Sender) deliver(ctx context.Context, sc Schedule, p Period, to []string) error {
	if !s.Mail.Ready() {
		return ErrNoMail
	}
	res, err := Build(ctx, s.DB, sc.Spec, sc.Every, p)
	if err != nil {
		return errors.New("คำนวณรายงานไม่สำเร็จ")
	}
	labels, err := LabelsFor(ctx, s.DB, sc.Spec)
	if err != nil {
		return errors.New("คำนวณรายงานไม่สำเร็จ")
	}
	html, err := res.HTML(sc.Name, labels, s.AdminURL)
	if err != nil {
		return err
	}
	text, subject := res.Text(sc.Name, labels, s.AdminURL), Subject(sc.Name, sc.Every, p)
	var failed []string
	var last error
	for _, addr := range to {
		if err := s.Mail.Send(ctx, addr, subject, html, text); err != nil {
			failed, last = append(failed, addr), err
		}
	}
	if len(failed) > 0 {
		return errors.New("ส่งไม่ถึง " + strings.Join(failed, ", ") + ": " + last.Error())
	}
	return nil
}

// Job sends reports when they are due. Any number of workers may run it: each
// report is taken by one of them.
type Job struct {
	Sender *Sender
	Log    *slog.Logger
}

func (j *Job) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		for j.next(ctx) {
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// next sends one due report; false when none is due.
func (j *Job) next(ctx context.Context) bool {
	now := time.Now()
	tx, err := j.Sender.DB.Begin(ctx)
	if err != nil {
		j.Log.Warn("reports", "err", err)
		return false
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	sc, err := scanSchedule(tx.QueryRow(ctx, `SELECT `+scheduleCols+` FROM report_schedules
		WHERE enabled AND next_at <= $1 ORDER BY next_at LIMIT 1 FOR UPDATE SKIP LOCKED`, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	if err != nil {
		j.Log.Warn("reports", "err", err)
		return false
	}
	// Missed sends (the worker was down) are not caught up: the next one
	// covers the latest period.
	next := NextRun(sc.Every, sc.Weekday, sc.Monthday, sc.Hour, now)
	if _, err := tx.Exec(ctx, `UPDATE report_schedules SET next_at = $2 WHERE id = $1`, sc.ID, next); err != nil {
		j.Log.Warn("reports", "err", err)
		return false
	}
	if err := tx.Commit(ctx); err != nil {
		j.Log.Warn("reports", "err", err)
		return false
	}
	sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := j.Sender.Deliver(sctx, sc, sc.Recipients, false, now); err != nil {
		j.Log.Warn("report not sent", "report", sc.ID, "err", err)
	} else {
		j.Log.Info("report sent", "report", sc.ID, "to", len(sc.Recipients))
	}
	return true
}
