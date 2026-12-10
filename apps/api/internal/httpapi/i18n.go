package httpapi

// What customers read, in their language. Content only: the app has the texts
// of its own screens, and translates our error messages by their Thai text
// (package apptexts).

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"
)

// languages besides Thai.
var languages = map[string]string{"en": "อังกฤษ", "zh": "จีน"}

// langOf: the language the app shows; "" = Thai.
func langOf(r *http.Request) string {
	lang := r.Header.Get("X-Lang")
	if languages[lang] == "" {
		return ""
	}
	return lang
}

type words struct {
	Title       string `json:"title,omitempty"` // or name
	Description string `json:"description,omitempty"`
	Conditions  string `json:"conditions,omitempty"` // a coupon's conditions
	ImageURL    string `json:"imageUrl,omitempty"`   // a picture with its text in this language
}

// translations by language (an i18n column).
type translations map[string]words

func or(s, thai string) string {
	if s == "" {
		return thai
	}
	return s
}

func (t translations) title(lang, thai string) string       { return or(t[lang].Title, thai) }
func (t translations) description(lang, thai string) string { return or(t[lang].Description, thai) }
func (t translations) conditions(lang, thai string) string  { return or(t[lang].Conditions, thai) }
func (t translations) image(lang, thai string) string       { return or(t[lang].ImageURL, thai) }

// titles: every translated title, to be found by in search.
func (t translations) titles() string { return strings.TrimSpace(t["en"].Title + " " + t["zh"].Title) }

// Value: as text, which Postgres reads as jsonb. nil = NULL, "unchanged".
func (t translations) Value() (driver.Value, error) {
	if t == nil {
		return nil, nil
	}
	b, err := json.Marshal(map[string]words(t))
	return string(b), err
}

// maxI18nTitle: names. English needs about twice the letters of Thai.
const maxI18nTitle = 200

// couponI18n: a coupon's (c) translations without the long texts.
const couponI18n = `jsonb_build_object('en', (c.i18n->'en') - 'description' - 'conditions', 'zh', (c.i18n->'zh') - 'description' - 'conditions')`

// cleanI18n drops what is empty; it returns a message for the admin.
func (s *Server) cleanI18n(t translations, maxTitle, maxText int) string {
	for lang, w := range t {
		name := languages[lang]
		w.Title, w.Description, w.Conditions = strings.TrimSpace(w.Title), strings.TrimSpace(w.Description), strings.TrimSpace(w.Conditions)
		switch {
		case name == "":
			return "ไม่รู้จักภาษานี้"
		case utf8.RuneCountInString(w.Title) > maxTitle:
			return "ชื่อภาษา" + name + "ยาวเกินไป"
		case utf8.RuneCountInString(w.Description) > maxText:
			return "รายละเอียดภาษา" + name + "ยาวเกินไป"
		case utf8.RuneCountInString(w.Conditions) > maxText:
			return "เงื่อนไขภาษา" + name + "ยาวเกินไป"
		case !s.validImageURL(w.ImageURL):
			return s.imageURLMessage()
		}
		if w == (words{}) {
			delete(t, lang)
		} else {
			t[lang] = w
		}
	}
	return ""
}

// branchLabel: "สาขา" and its name, as one says it in the language.
func branchLabel(lang, name string) string {
	switch lang {
	case "en":
		return name + " branch"
	case "zh":
		return name + "分店"
	}
	return "สาขา" + name
}
