package reports

import (
	"strings"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, Thai)
	if err != nil {
		panic(err)
	}
	return t
}

func TestNextRun(t *testing.T) {
	cases := []struct {
		every        string
		wd, md, hour int
		after, want  string
	}{
		{"day", 1, 1, 8, "2026-12-09 07:59", "2026-12-09 08:00"},
		{"day", 1, 1, 8, "2026-12-09 08:00", "2026-12-10 08:00"},
		{"week", 1, 1, 9, "2026-12-09 10:00", "2026-12-14 09:00"}, // Wed -> Mon
		{"week", 7, 1, 0, "2026-12-13 00:00", "2026-12-20 00:00"}, // Sunday midnight, already passed
		{"month", 1, 1, 8, "2026-12-09 10:00", "2027-01-01 08:00"},
		{"month", 1, 28, 23, "2027-02-01 00:00", "2027-02-28 23:00"},
	}
	for _, c := range cases {
		got := NextRun(c.every, c.wd, c.md, c.hour, at(c.after))
		if !got.Equal(at(c.want)) {
			t.Errorf("%s after %s: got %s, want %s", c.every, c.after, got.In(Thai).Format("2006-01-02 15:04"), c.want)
		}
	}
}

func TestPeriodFor(t *testing.T) {
	now := at("2026-12-09 08:00")
	check := func(p Period, from, to string) {
		t.Helper()
		if !p.From.Equal(at(from+" 00:00")) || !p.To.Equal(at(to+" 00:00")) {
			t.Errorf("got %s – %s, want %s – %s", p.From, p.To, from, to)
		}
	}
	check(PeriodFor("day", now), "2026-12-08", "2026-12-09")
	check(PeriodFor("week", now), "2026-12-02", "2026-12-09")
	check(PeriodFor("month", now), "2026-11-01", "2026-12-01")
	check(PeriodFor("month", now).Before("month"), "2026-10-01", "2026-11-01")
	check(PeriodFor("week", now).Before("week"), "2026-11-25", "2026-12-02")
	// Just after midnight UTC is still the Thai day before 07:00.
	check(PeriodFor("day", time.Date(2026, 12, 9, 0, 30, 0, 0, time.UTC)), "2026-12-08", "2026-12-09")
	if got := PeriodLabel("month", PeriodFor("month", now)); got != "พฤศจิกายน 2569" {
		t.Errorf("month label %q", got)
	}
}

func TestCleanRecipients(t *testing.T) {
	got, err := CleanRecipients([]string{" A@Example.com ", "a@example.com", "", "b@shop.co.th"})
	if err != nil || strings.Join(got, ",") != "a@example.com,b@shop.co.th" {
		t.Fatalf("got %v %v", got, err)
	}
	for _, bad := range []string{"nope", "a@b", "Name <a@b.com>", "a@b.com, c@d.com"} {
		if _, err := CleanRecipients([]string{bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := CleanRecipients(nil); err == nil {
		t.Error("no recipients accepted")
	}
}

func TestSpecClean(t *testing.T) {
	s := Spec{Metrics: []string{"used", "used", "claims"}, GroupBy: "shop"}
	if err := s.Clean(); err != nil || len(s.Metrics) != 2 || s.Top != 20 {
		t.Fatalf("%v %+v", err, s)
	}
	for _, bad := range []Spec{
		{Metrics: nil},
		{Metrics: []string{"x"}},
		{Metrics: []string{"used"}, GroupBy: "user"},
		{Metrics: []string{"used"}, Shops: []string{"1; drop"}},
		{Metrics: []string{"used"}, Sources: []string{"x"}},
	} {
		if err := bad.Clean(); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}
