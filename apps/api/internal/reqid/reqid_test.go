package reqid

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestNewIsValid(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := New()
		if !Valid(id) {
			t.Fatalf("New() = %q is not Valid", id)
		}
		seen[id] = true
	}
	if len(seen) < 999 {
		t.Fatalf("only %d different codes in 1000", len(seen))
	}
	for _, bad := range []string{"", "R-", "R-0000000O", "X-7F3K2Q9M", "R-7F3K2Q9M\n", "R-7f3k2q9m"} {
		if Valid(bad) {
			t.Errorf("Valid(%q) = true", bad)
		}
	}
}

func TestHandlerAddsID(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(Handler{slog.NewJSONHandler(&buf, nil)})
	log.InfoContext(With(context.Background(), "R-ABCDEFGH"), "x")
	log.Info("y")
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if !strings.Contains(lines[0], `"request_id":"R-ABCDEFGH"`) {
		t.Errorf("first line has no request id: %s", lines[0])
	}
	if strings.Contains(lines[1], "request_id") {
		t.Errorf("second line should have none: %s", lines[1])
	}
}
