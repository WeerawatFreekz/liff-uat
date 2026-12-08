package apptexts

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestOurTexts(t *testing.T) {
	n := 0
	for _, s := range Sections {
		for _, x := range s.Texts {
			n++
			for _, l := range Langs {
				if bad := Check(x, x.In(l)); x.In(l) == "" || bad != "" {
					t.Errorf("%s (%s): %s", x.Thai, l, bad)
				}
			}
			for _, v := range vars(x.Thai) {
				if varNames[v] == "" {
					t.Errorf("%s: %s has no explanation", x.Thai, v)
				}
			}
		}
	}
	if n != len(byThai) {
		t.Errorf("%d texts, %d different ones", n, len(byThai))
	}
}

func TestCheck(t *testing.T) {
	tries, _ := Find("เหลือ {n} ครั้ง")
	back, _ := Find("‹ กลับ")
	for _, c := range []struct {
		text Text
		s    string
		ok   bool
	}{
		{tries, "{n} [attempt|attempts] left", true},
		{tries, "{n} left", true},
		{tries, "left", false},
		{tries, "{N} left", false},
		{tries, "{n left", false},
		{tries, "{n} {date}", false},
		{tries, "{n} [attempt|attempts left", false},
		{tries, "{n} [attempts] left", false},
		{tries, "{n} ครั้ง", false},
		{tries, "{n}\nleft", false},
		{back, "‹ Go back", true},
		{back, "Go back", false},
		{back, "‹ [a|b]", false},
	} {
		if bad := Check(c.text, c.s); (bad == "") != c.ok {
			t.Errorf("%q: %q", c.s, bad)
		}
	}
}

func TestExcelRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	now := Changes{"en": {"ปิด": "Shut"}}
	if err := Write(&buf, now); err != nil {
		t.Fatal(err)
	}
	rows, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil || len(rows) != 0 {
		t.Fatalf("untouched: %v %v", rows, err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := f.GetRows(sheets[0])
	for i, r := range list {
		if len(r) > 3 && r[2] == "ปิด" {
			if r[3] != "Shut" {
				t.Errorf("shows %q, not what customers read", r[3])
			}
			cell, _ := excelize.CoordinatesToCellName(7, i+1)
			f.SetCellStr(sheets[0], cell, " 关 ")
		}
	}
	f.SetCellStr(sheets[1], "I2", "why?")
	buf.Reset()
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	rows, err = Read(&buf)
	if err != nil || len(rows) != 2 || rows[0].Thai != "ปิด" || rows[0].New["zh"] != "关" || len(rows[0].New) != 1 || rows[1].Comment != "why?" {
		t.Errorf("%+v %v", rows, err)
	}
}

func TestReadOther(t *testing.T) {
	if _, err := Read(bytes.NewReader([]byte("hello"))); !errors.Is(err, ErrNotExcel) {
		t.Error(err)
	}
	var buf bytes.Buffer
	if err := excelize.NewFile().Write(&buf); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(&buf); !errors.Is(err, ErrNoTable) {
		t.Error(err)
	}
}

// For looking at the file: WRITE_XLSX=path go test -run TestWriteFile
func TestWriteFile(t *testing.T) {
	path := os.Getenv("WRITE_XLSX")
	if path == "" {
		t.Skip()
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := Write(f, nil); err != nil {
		t.Fatal(err)
	}
}
