package httpapi

import (
	"testing"
	"time"
)

func TestAccountMonth(t *testing.T) {
	// 18:30 UTC on 31 December is already January in Bangkok.
	now := time.Date(2026, 12, 31, 18, 30, 0, 0, time.UTC)
	for q, want := range map[string]string{
		"": "2027-01", "2026-12": "2026-12", "2026-02": "2026-02",
		"2026-01": "2027-01", "2027-02": "2027-01", "x": "2027-01",
	} {
		from, to := accountMonth(q, now)
		if got := from.Format("2006-01"); got != want {
			t.Errorf("%q: %s, want %s", q, got, want)
		}
		if !to.Equal(from.AddDate(0, 1, 0)) || from.UTC().Hour() != 17 {
			t.Errorf("%q: %v to %v", q, from, to)
		}
	}
}
