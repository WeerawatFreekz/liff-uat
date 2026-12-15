package logkeeper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChainAppendVerifyAndTamper(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	c, err := OpenChain(dir)
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return day }
	if err := c.Append([][]byte{[]byte(`{"a":1}`), []byte(`{"a":2}`)}); err != nil {
		t.Fatal(err)
	}
	// The next day, after a restart.
	c, err = OpenChain(dir)
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return day.Add(24 * time.Hour) }
	if err := c.Append([][]byte{[]byte(`{"a":3}`)}); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(dir); err != nil || n != 3 {
		t.Fatalf("Verify = %d, %v; want 3, nil", n, err)
	}

	first := filepath.Join(dir, "2026/12/15.jsonl")
	b, _ := os.ReadFile(first)
	if err := os.WriteFile(first, []byte(strings.Replace(string(b), `{"a":2}`, `{"a":9}`, 1)), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(dir); err == nil || !strings.Contains(err.Error(), "line 2 was changed") {
		t.Fatalf("changed line not found: %v", err)
	}

	lines := strings.SplitAfter(string(b), "\n")
	if err := os.WriteFile(first, []byte(lines[1]), 0o640); err != nil { // line 1 removed
		t.Fatal(err)
	}
	if _, err := Verify(dir); err == nil || !strings.Contains(err.Error(), "follows") {
		t.Fatalf("removed line not found: %v", err)
	}
}

func TestOpenChainDropsCutLine(t *testing.T) {
	dir := t.TempDir()
	c, _ := OpenChain(dir)
	if err := c.Append([][]byte{[]byte(`{"a":1}`)}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, time.Now().UTC().Format("2006/01/02")+".jsonl")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"seq":2,"prev":"ab`) // the power went out here
	f.Close()
	c, err := OpenChain(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Append([][]byte{[]byte(`{"a":2}`)}); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(dir); err != nil || n != 2 {
		t.Fatalf("Verify = %d, %v; want 2, nil", n, err)
	}
}
