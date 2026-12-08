// Package apptexts holds the texts of the customers' app in Thai, English and
// Chinese, and the Excel file translators work in. texts.json is the one
// list: the app is built with it (apps/liff/src/i18n.js), and what admins change
// is kept apart, in the database.
package apptexts

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Section struct {
	Name  string `json:"name"`
	Sheet int    `json:"sheet"` // in the Excel file: 0 app, 1 regions and provinces
	Texts []Text `json:"texts"`
}

type Text struct {
	Thai  string `json:"th"` // also the key: it stands in the code
	En    string `json:"en"`
	Zh    string `json:"zh"`
	Note  string `json:"note,omitempty"`  // for the translator
	Legal bool   `json:"legal,omitempty"` // consent or privacy
}

// In: the text we wrote in a language.
func (t Text) In(lang string) string {
	switch lang {
	case "th":
		return t.Thai
	case "en":
		return t.En
	}
	return t.Zh
}

// Langs in the order of the file's columns.
var Langs = []string{"th", "en", "zh"}

var LangName = map[string]string{"th": "ไทย", "en": "อังกฤษ", "zh": "จีน"}

//go:embed texts.json
var raw []byte

var (
	Sections []Section
	byThai   = map[string]Text{}
)

func init() {
	if err := json.Unmarshal(raw, &Sections); err != nil {
		panic("texts.json: " + err.Error())
	}
	for _, s := range Sections {
		for _, t := range s.Texts {
			byThai[t.Thai] = t
		}
	}
}

// Find: spaces may have changed on the way through a spreadsheet.
func Find(thai string) (Text, bool) {
	if t, ok := byThai[thai]; ok {
		return t, true
	}
	t, ok := byThai[strings.Join(strings.Fields(thai), " ")]
	return t, ok
}

// Changes: what admins wrote instead of our texts, by language, then by our
// Thai text (also for Thai itself).
type Changes map[string]map[string]string

func NewChanges() Changes {
	c := Changes{}
	for _, l := range Langs {
		c[l] = map[string]string{}
	}
	return c
}

func (c Changes) In(lang string, t Text) string {
	if s := c[lang][t.Thai]; s != "" {
		return s
	}
	return t.In(lang)
}

const maxText = 1000

var (
	varRe    = regexp.MustCompile(`\{\w+\}`)
	pluralRe = regexp.MustCompile(`\[[^|\[\]]+\|[^|\[\]]+\]`)
)

func vars(s string) []string {
	v := varRe.FindAllString(s, -1)
	slices.Sort(v)
	return slices.Compact(v)
}

// Check says what is wrong with a text in a language ("" = nothing): the app fills in
// {…} and picks from [one|more], so those must be whole.
func Check(t Text, lang, s string) string {
	want, got := vars(t.Thai), vars(s)
	for _, v := range want {
		if !slices.Contains(got, v) {
			return "ขาด " + v
		}
	}
	for _, v := range got {
		if !slices.Contains(want, v) {
			return "มี " + v + " ที่ต้นฉบับไม่มี"
		}
	}
	plural := pluralRe.MatchString(s)
	rest := pluralRe.ReplaceAllString(varRe.ReplaceAllString(s, ""), "")
	switch {
	case utf8.RuneCountInString(s) > maxText:
		return "ยาวเกิน 1,000 ตัวอักษร"
	case strings.ContainsAny(rest, "{}"):
		return "เครื่องหมาย { } ไม่ครบคู่หรือพิมพ์ผิด"
	case strings.ContainsAny(rest, "[]"):
		return "รูปแบบ [เอกพจน์|พหูพจน์] ไม่ถูกต้อง"
	case plural && !slices.Contains(want, "{n}"):
		return "ใช้ [เอกพจน์|พหูพจน์] ได้เฉพาะข้อความที่มี {n}"
	case strings.HasPrefix(t.Thai, "‹") && !strings.HasPrefix(s, "‹"):
		return "ต้องขึ้นต้นด้วย ‹ เหมือนต้นฉบับ"
	case lang != "th" && strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Thai, r) }):
		return "มีตัวอักษรไทยปนอยู่"
	case strings.ContainsFunc(s, unicode.IsControl):
		return "ต้องอยู่ในบรรทัดเดียว"
	}
	return ""
}

// TooLong: a short text is a button or a label, with little room.
func TooLong(was, s string) bool {
	a, b := utf8.RuneCountInString(was), utf8.RuneCountInString(s)
	return a <= 24 && b > a+max(4, a/2)
}
