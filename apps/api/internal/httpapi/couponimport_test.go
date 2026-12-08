package httpapi

import (
	"strings"
	"testing"
	"time"
)

func TestImportTime(t *testing.T) {
	for _, c := range []struct {
		in   string
		end  bool
		want string // UTC, or a piece of the message
	}{
		{"2027-01-31T10:00", false, "2027-01-31T03:00:00Z"},
		{"2027-01-31 10:00", false, "2027-01-31T03:00:00Z"},
		{"2027-01-31T10:00:00+07:00", false, "2027-01-31T03:00:00Z"},
		{"2027-01-31T03:00:00Z", false, "2027-01-31T03:00:00Z"},
		{"2027-01-31", false, "2027-01-30T17:00:00Z"},
		{"2027-01-31", true, "2027-01-31T16:59:00Z"},
		{"2570-01-31", false, "ใช้ปี ค.ศ. (2027)"},
		{"", false, "ไม่ได้ระบุ"},
		{"31/01/2027", false, "ไม่ได้ ใช้แบบ"},
		{"2027-02-30", false, "ไม่ได้ ใช้แบบ"},
	} {
		got, msg := importTime(c.in, c.end)
		if msg == "" {
			msg = got.UTC().Format(time.RFC3339)
		}
		if !strings.Contains(msg, c.want) {
			t.Errorf("%q: %s, want %s", c.in, msg, c.want)
		}
	}
}

func TestStrictJSON(t *testing.T) {
	for in, want := range map[string]string{
		`{"title":"a","shop":{"slug":"x"}}`: "",
		`{"title":null}`:                    "",
		`{"titel":"a"}`:                     `"titel"`,
		`{"capacity":"100"}`:                "capacity ต้องเป็นจำนวนเต็ม",
		`{"title":5}`:                       "title ต้องเป็นข้อความ",
		`{"branches":[{"quota":"5"}]}`:      "quota ต้องเป็นจำนวนเต็ม",
		`{"tags":"a"}`:                      "tags ต้องเป็นรายการ",
		`"a"`:                               "object",
	} {
		var c importCoupon
		if got := strictJSON([]byte(in), &c); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
