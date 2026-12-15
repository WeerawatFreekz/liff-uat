package logkeeper

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// System copies the System log of the stack's containers from Docker's own
// files (json-file driver, read only) to dir/<service>/YYYY/MM/DD.jsonl, so it
// outlives Docker's small rotation. It needs no access to Docker itself.
type System struct {
	Containers string // Docker's containers folder, mounted read only
	Project    string // compose project: only its containers are copied
	Dir        string
	offsets    map[string]int64
}

type dockerLine struct {
	Log    string    `json:"log"`
	Stream string    `json:"stream"`
	Time   time.Time `json:"time"`
}

// SysLine is one System log line as kept.
type SysLine struct {
	Time      time.Time       `json:"time"`
	Service   string          `json:"service"`
	Container string          `json:"container"`
	Stream    string          `json:"stream"`
	JSON      json.RawMessage `json:"json,omitempty"` // the program's own structured line
	Text      string          `json:"text,omitempty"` // or its plain text
}

func (s *System) offsetsPath() string { return filepath.Join(s.Dir, "offsets.json") }

func (s *System) load() {
	if s.offsets != nil {
		return
	}
	s.offsets = map[string]int64{}
	if b, err := os.ReadFile(s.offsetsPath()); err == nil {
		_ = json.Unmarshal(b, &s.offsets)
	}
}

func (s *System) save() error {
	b, _ := json.Marshal(s.offsets)
	tmp := s.offsetsPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, s.offsetsPath())
}

// Copy reads what each container wrote since last time. It returns how many
// lines it copied.
func (s *System) Copy() (int, error) {
	s.load()
	dirs, err := os.ReadDir(s.Containers)
	if err != nil {
		return 0, err
	}
	total := 0
	seen := map[string]bool{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		id := d.Name()
		service, name, ok := s.container(id)
		if !ok {
			continue
		}
		seen[id] = true
		n, err := s.copyOne(id, service, name)
		total += n
		if err != nil {
			return total, err
		}
	}
	for id := range s.offsets { // removed containers
		if !seen[id] {
			delete(s.offsets, id)
		}
	}
	return total, s.save()
}

// container reads the compose service and name from Docker's config file.
func (s *System) container(id string) (service, name string, ok bool) {
	b, err := os.ReadFile(filepath.Join(s.Containers, id, "config.v2.json"))
	if err != nil {
		return "", "", false
	}
	var c struct {
		Name   string
		Config struct{ Labels map[string]string }
	}
	if json.Unmarshal(b, &c) != nil {
		return "", "", false
	}
	if c.Config.Labels["com.docker.compose.project"] != s.Project {
		return "", "", false
	}
	service = c.Config.Labels["com.docker.compose.service"]
	return service, strings.TrimPrefix(c.Name, "/"), service != ""
}

func (s *System) copyOne(id, service, name string) (int, error) {
	logPath := filepath.Join(s.Containers, id, id+"-json.log")
	st, err := os.Stat(logPath)
	if err != nil {
		return 0, nil // not started yet, or another log driver
	}
	off := s.offsets[id]
	var out []SysLine
	if st.Size() < off { // Docker rotated the file: finish the old one first
		lines, _, err := readFrom(logPath+".1", off, service, name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
		out = append(out, lines...)
		off = 0
	}
	lines, next, err := readFrom(logPath, off, service, name)
	if err != nil {
		return 0, err
	}
	out = append(out, lines...)
	if err := s.write(service, out); err != nil {
		return 0, err
	}
	s.offsets[id] = next
	return len(out), nil
}

// readFrom reads whole lines from off and says where the next read starts.
func readFrom(path string, off int64, service, name string) ([]SysLine, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, off, err
	}
	defer f.Close()
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return nil, off, err
	}
	r := bufio.NewReaderSize(f, 64*1024)
	var out []SysLine
	for len(out) < 20000 { // the rest next time
		b, err := r.ReadBytes('\n')
		if err != nil { // io.EOF: a line still being written stays for next time
			break
		}
		off += int64(len(b))
		var d dockerLine
		if json.Unmarshal(b, &d) != nil {
			continue
		}
		out = append(out, toSysLine(d, service, name))
	}
	return out, off, nil
}

func toSysLine(d dockerLine, service, name string) SysLine {
	l := SysLine{Time: d.Time.UTC(), Service: service, Container: name, Stream: d.Stream}
	text := Scrub(strings.TrimRight(d.Log, "\r\n"))
	if t := strings.TrimSpace(text); strings.HasPrefix(t, "{") && json.Valid([]byte(t)) {
		var buf bytes.Buffer
		if json.Compact(&buf, []byte(t)) == nil {
			l.JSON = buf.Bytes()
			return l
		}
	}
	l.Text = text
	return l
}

func (s *System) write(service string, lines []SysLine) error {
	files := map[string]*bytes.Buffer{}
	for _, l := range lines {
		path := filepath.Join(s.Dir, safeName(service), l.Time.Format("2006/01/02")+".jsonl")
		if files[path] == nil {
			files[path] = &bytes.Buffer{}
		}
		b, _ := json.Marshal(l)
		files[path].Write(b)
		files[path].WriteByte('\n')
	}
	for path, buf := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
		if err != nil {
			return err
		}
		_, err = f.Write(buf.Bytes())
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, strings.ToLower(s))
}

var (
	phoneRe  = regexp.MustCompile(`(?:\+66|\b0)[689]\d{8}\b`)
	bearerRe = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]+`)
	lineIDRe = regexp.MustCompile(`\bU[0-9a-f]{32}\b`)
)

// Scrub hides what must never sit in a log, in case a program printed it:
// phone numbers, bearer tokens and LINE user IDs.
func Scrub(s string) string {
	s = phoneRe.ReplaceAllStringFunc(s, func(p string) string { return "[phone…" + p[len(p)-4:] + "]" })
	s = bearerRe.ReplaceAllString(s, "${1}[removed]")
	return lineIDRe.ReplaceAllString(s, "[line-id]")
}
