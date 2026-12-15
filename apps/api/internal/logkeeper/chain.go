// Package logkeeper is the logs container: it moves Activity log lines out of
// the database into append-only, hash-chained files, and copies the System
// log of every container in the stack next to them. See docs/roles-and-logs.md.
package logkeeper

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Line is one line of an Activity log file. Hash covers Seq, Prev and Entry,
// and Prev is the Hash of the line before, so removing, changing or
// reordering any line breaks every hash after it.
type Line struct {
	Seq   int64           `json:"seq"`
	Prev  string          `json:"prev"`
	Entry json.RawMessage `json:"entry"`
	Hash  string          `json:"hash"`
}

func hashOf(seq int64, prev string, entry []byte) string {
	h := sha256.New()
	fmt.Fprintf(h, "%d\n%s\n", seq, prev)
	h.Write(entry)
	return hex.EncodeToString(h.Sum(nil))
}

// Chain appends to the Activity log files under dir: dir/YYYY/MM/DD.jsonl (UTC).
type Chain struct {
	dir  string
	seq  int64
	prev string
	now  func() time.Time
}

// OpenChain finds where the chain ends. A line cut short by a crash is removed:
// it was never acknowledged, so its rows are still waiting in the database.
func OpenChain(dir string) (*Chain, error) {
	c := &Chain{dir: dir, now: time.Now}
	files, err := chainFiles(dir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return c, nil
	}
	last := files[len(files)-1]
	b, err := os.ReadFile(last)
	if err != nil {
		return nil, err
	}
	if i := bytes.LastIndexByte(b, '\n'); i != len(b)-1 {
		if err := os.Truncate(last, int64(i+1)); err != nil {
			return nil, err
		}
		b = b[:i+1]
	}
	lines := bytes.Split(bytes.TrimRight(b, "\n"), []byte("\n"))
	if len(lines) == 0 || len(lines[0]) == 0 {
		return nil, fmt.Errorf("%s is empty", last)
	}
	var l Line
	if err := json.Unmarshal(lines[len(lines)-1], &l); err != nil {
		return nil, fmt.Errorf("%s: last line: %w", last, err)
	}
	c.seq, c.prev = l.Seq, l.Hash
	return c, nil
}

// Append writes the entries in order and flushes them to disk before it
// returns, so the caller may then forget them.
func (c *Chain) Append(entries [][]byte) error {
	if len(entries) == 0 {
		return nil
	}
	path := filepath.Join(c.dir, c.now().UTC().Format("2006/01/02")+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer f.Close()
	var buf bytes.Buffer
	seq, prev := c.seq, c.prev
	for _, e := range entries {
		seq++
		l := Line{Seq: seq, Prev: prev, Entry: e, Hash: hashOf(seq, prev, e)}
		b, err := json.Marshal(l)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
		prev = l.Hash
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	c.seq, c.prev = seq, prev
	return nil
}

// Verify reads every file under dir in order and checks the chain. It returns
// how many lines it checked and, on a break, where it is.
func Verify(dir string) (int64, error) {
	files, err := chainFiles(dir)
	if err != nil {
		return 0, err
	}
	var n int64
	prev := ""
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			return n, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		row := 0
		for sc.Scan() {
			row++
			var l Line
			if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
				f.Close()
				return n, fmt.Errorf("%s:%d: not a log line: %w", path, row, err)
			}
			switch {
			case l.Seq != n+1:
				f.Close()
				return n, fmt.Errorf("%s:%d: line %d follows %d (lines missing or moved)", path, row, l.Seq, n)
			case l.Prev != prev:
				f.Close()
				return n, fmt.Errorf("%s:%d: line %d does not follow the one before it", path, row, l.Seq)
			case hashOf(l.Seq, l.Prev, l.Entry) != l.Hash:
				f.Close()
				return n, fmt.Errorf("%s:%d: line %d was changed", path, row, l.Seq)
			}
			n, prev = l.Seq, l.Hash
		}
		err = sc.Err()
		f.Close()
		if err != nil {
			return n, fmt.Errorf("%s: %w", path, err)
		}
	}
	return n, nil
}

// chainFiles lists dir/YYYY/MM/DD.jsonl oldest first.
func chainFiles(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == dir {
				return filepath.SkipAll
			}
			return err
		}
		if !d.IsDir() && filepath.Ext(p) == ".jsonl" {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}
