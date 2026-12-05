// Package search finds live campaigns for what a person types in LIFF.
//
// Thai is written without spaces between words, so matching works on
// letters, not words: a search text is found inside a title, a shop name, a
// tag or the description; near misses ("สตาบัค" for "สตาร์บัคส์") count by
// how many three-letter pieces they share. On top of that:
//
//   - text typed with the keyboard still on English ("o;f" = "นวด") is read
//     as Thai too
//   - synonym groups the admin keeps (นวด / สปา / massage) widen the search
//   - with an embedding service, campaigns are also found by meaning
//     ("อยากผ่อนคลาย" finds a massage campaign)
//   - with Typhoon, a long sentence is turned into words and a category first
//   - the person's own interests, popularity and past clicks order the results
package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Normalize lowers the case, joins runs of spaces and fixes the two ways of
// typing sara am, so the same text always compares equal.
func Normalize(s string) string {
	s = strings.ReplaceAll(s, "ํา", "ำ") // ํ + า = ำ
	s = strings.ToLower(s)
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == '​' // zero-width space, common in pasted Thai
	}), " ")
	return squeeze(s)
}

// squeeze: a letter typed three times or more for emphasis counts once
// ("ถูกกก" -> "ถูก", "นวดดดด" -> "นวด"). Twice stays ("coffee"), and digits
// stay ("555", "1000").
func squeeze(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && rs[j] == rs[i] {
			j++
		}
		if j-i >= 3 && (unicode.IsLetter(rs[i]) || unicode.Is(unicode.Mn, rs[i])) {
			b.WriteRune(rs[i])
		} else {
			b.WriteString(string(rs[i:j]))
		}
		i = j
	}
	return b.String()
}

// compact drops the spaces: Thai words are matched letter by letter.
func compact(s string) string { return strings.ReplaceAll(s, " ", "") }

// Thai Kedmanee keyboard: the Thai letter on each key of a US layout.
var kedmanee = map[rune]rune{
	'`': '_', '1': 'ๅ', '2': '/', '3': '-', '4': 'ภ', '5': 'ถ', '6': 'ุ', '7': 'ึ', '8': 'ค', '9': 'ต', '0': 'จ', '-': 'ข', '=': 'ช',
	'q': 'ๆ', 'w': 'ไ', 'e': 'ำ', 'r': 'พ', 't': 'ะ', 'y': 'ั', 'u': 'ี', 'i': 'ร', 'o': 'น', 'p': 'ย', '[': 'บ', ']': 'ล', '\\': 'ฃ',
	'a': 'ฟ', 's': 'ห', 'd': 'ก', 'f': 'ด', 'g': 'เ', 'h': '้', 'j': '่', 'k': 'า', 'l': 'ส', ';': 'ว', '\'': 'ง',
	'z': 'ผ', 'x': 'ป', 'c': 'แ', 'v': 'อ', 'b': 'ิ', 'n': 'ื', 'm': 'ท', ',': 'ม', '.': 'ใ', '/': 'ฝ',
	'~': '%', '!': '+', '@': '๑', '#': '๒', '$': '๓', '%': '๔', '^': 'ู', '&': '฿', '*': '๕', '(': '๖', ')': '๗', '_': '๘', '+': '๙',
	'Q': '๐', 'W': '"', 'E': 'ฎ', 'R': 'ฑ', 'T': 'ธ', 'Y': 'ํ', 'U': '๊', 'I': 'ณ', 'O': 'ฯ', 'P': 'ญ', '{': 'ฐ', '}': ',', '|': 'ฅ',
	'A': 'ฤ', 'S': 'ฆ', 'D': 'ฏ', 'F': 'โ', 'G': 'ฌ', 'H': '็', 'J': '๋', 'K': 'ษ', 'L': 'ศ', ':': 'ซ', '"': '.',
	'Z': '(', 'X': ')', 'C': 'ฉ', 'V': 'ฮ', 'B': 'ฺ', 'N': '์', 'M': '?', '<': 'ฒ', '>': 'ฬ', '?': 'ฦ',
}

// FromEnglishKeyboard reads text typed with the keyboard left on English
// as the Thai it was meant to be ("o;f" -> "นวด"). ok is false when the text
// is not plain keyboard characters or gives too few Thai letters. An English
// word may still convert ("coffee"): Search uses the Thai only when the text
// itself finds nothing.
func FromEnglishKeyboard(raw string) (string, bool) {
	var b strings.Builder
	thai, letters, keys := 0, 0, 0
	for _, r := range raw {
		if r == ' ' {
			b.WriteRune(r)
			continue
		}
		t, found := kedmanee[r]
		if !found {
			return "", false
		}
		keys++
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			letters++
		}
		if t >= 'ก' && t <= 'ฮ' {
			thai++
		}
		b.WriteRune(t)
	}
	// Mostly letters: signs and digits alone ("' OR 1=1 --", "50%") are what
	// they look like, not Thai typed on the wrong keyboard.
	return Normalize(b.String()), thai > 0 && thai*2 >= utf8.RuneCountInString(compact(raw)) && letters*2 >= keys
}
