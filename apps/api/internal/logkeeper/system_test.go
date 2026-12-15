package logkeeper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScrub(t *testing.T) {
	in := `sent to 0812345678 and +66912345678, Authorization: Bearer abc.DEF-123 from U0123456789abcdef0123456789abcdef; order 102812345678`
	got := Scrub(in)
	for _, leak := range []string{"0812345678", "912345678", "abc.DEF-123", "U0123456789abcdef"} {
		if strings.Contains(got, leak) {
			t.Errorf("%s leaked: %s", leak, got)
		}
	}
	if !strings.Contains(got, "[phone…5678]") || !strings.Contains(got, "102812345678") {
		t.Errorf("unexpected: %s", got)
	}
}

func TestSystemCopyFollowsRotation(t *testing.T) {
	root := t.TempDir()
	ctr := filepath.Join(root, "containers")
	id := "abc123"
	os.MkdirAll(filepath.Join(ctr, id), 0o755)
	os.MkdirAll(filepath.Join(ctr, "other"), 0o755)
	cfg := `{"Name":"/platform-api-1","Config":{"Labels":{"com.docker.compose.project":"platform","com.docker.compose.service":"api"}}}`
	os.WriteFile(filepath.Join(ctr, id, "config.v2.json"), []byte(cfg), 0o644)
	os.WriteFile(filepath.Join(ctr, "other", "config.v2.json"), []byte(`{"Name":"/apices","Config":{"Labels":{"com.docker.compose.project":"apices","com.docker.compose.service":"x"}}}`), 0o644)
	os.WriteFile(filepath.Join(ctr, "other", "other-json.log"), []byte(`{"log":"not ours\n","stream":"stdout","time":"2026-12-15T01:00:00Z"}`+"\n"), 0o644)

	logf := filepath.Join(ctr, id, id+"-json.log")
	line := func(msg string) string {
		return `{"log":"` + msg + `\n","stream":"stdout","time":"2026-12-15T01:00:00Z"}` + "\n"
	}
	os.WriteFile(logf, []byte(line(`{\"msg\":\"a\"}`)+line("plain b")), 0o644)
	s := &System{Containers: ctr, Project: "platform", Dir: filepath.Join(root, "out")}
	if n, err := s.Copy(); err != nil || n != 2 {
		t.Fatalf("first copy = %d, %v", n, err)
	}
	// One more line, then Docker rotates and starts a short new file.
	f, _ := os.OpenFile(logf, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(line("c"))
	f.Close()
	os.Rename(logf, logf+".1")
	os.WriteFile(logf, []byte(line("d")), 0o644)
	if n, err := s.Copy(); err != nil || n != 2 {
		t.Fatalf("second copy = %d, %v", n, err)
	}
	b, err := os.ReadFile(filepath.Join(root, "out", "api", "2026", "12", "15.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{`"json":{"msg":"a"}`, `"text":"plain b"`, `"text":"c"`, `"text":"d"`, `"container":"platform-api-1"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if strings.Contains(got, "not ours") || strings.Count(got, "\n") != 4 {
		t.Errorf("wrong lines:\n%s", got)
	}
}
