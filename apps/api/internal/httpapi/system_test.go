package httpapi

import (
	"testing"
	"time"
)

func TestSystemParts(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		what string
		got  systemPart
		want string
	}{
		{"redis with room", redisPart("r", time.Millisecond, 10<<20, 100<<20), partOK},
		{"redis without a limit", redisPart("r", time.Millisecond, 10<<30, 0), partOK},
		{"redis filling up", redisPart("r", time.Millisecond, 80<<20, 100<<20), partWarn},
		{"redis full", redisPart("r", time.Millisecond, 99<<20, 100<<20), partDown},
		{"nobody waits", queuePart("q", 0, 0), partOK},
		{"many, moving", queuePart("q", 50000, 10*time.Second), partOK},
		{"slow", queuePart("q", 3, time.Minute), partWarn},
		{"stuck", queuePart("q", 1, time.Hour), partDown},
		{"sms never used", smsPart("s", 0, time.Time{}, now), partOK},
		{"sms fine", smsPart("s", 0, now.Add(-time.Hour), now), partOK},
		{"sms failed once", smsPart("s", 1, now, now), partWarn},
		{"sms keeps failing", smsPart("s", 3, time.Time{}, now), partDown},
	} {
		if c.got.State != c.want {
			t.Errorf("%s: %+v, want %s", c.what, c.got, c.want)
		}
		if (c.got.State == partOK) != (c.got.Todo == "") {
			t.Errorf("%s: a fault says what to do, and only a fault: %+v", c.what, c.got)
		}
	}
}

func TestSystemUnits(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second: "0 วินาที", 59 * time.Second: "59 วินาที", 90 * time.Second: "1 นาที", 26 * time.Hour: "26 ชั่วโมง", 72 * time.Hour: "3 วัน",
	} {
		if got := ago(d); got != want {
			t.Errorf("ago(%s) = %q, want %q", d, got, want)
		}
	}
	for n, want := range map[int64]string{0: "1 MB", 35 << 20: "35 MB", 35<<20 + 600<<10: "36 MB", 3 << 29: "1.5 GB"} {
		if got := megabytes(n); got != want {
			t.Errorf("megabytes(%d) = %q, want %q", n, got, want)
		}
	}
	if n := infoInt("# Memory\r\nused_memory:123\r\nused_memory_human:1K\r\nmaxmemory:456\r\n", "maxmemory"); n != 456 {
		t.Errorf("infoInt = %d", n)
	}
}
