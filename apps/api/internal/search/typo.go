package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Typo correction for short searches typed in a hurry on a phone: a finger
// on the key next to the right one ("กาปฟ", "หาปฟ" -> กาแฟ), the same key
// with or without shift, letters people mix up (ส/ศ/ษ), a tone mark missed.
// Words are corrected only towards words our campaigns really use, so a
// correction always finds something.

// Where each Thai character sits on the Kedmanee keyboard.
type keyPos struct {
	row, col int
	shift    bool
}

var thaiKeys = func() map[rune]keyPos {
	rows := [][2]string{
		{"`1234567890-=", "~!@#$%^&*()_+"},
		{"qwertyuiop[]\\", "QWERTYUIOP{}|"},
		{"asdfghjkl;'", "ASDFGHJKL:\""},
		{"zxcvbnm,./", "ZXCVBNM<>?"},
	}
	m := map[rune]keyPos{}
	for r, row := range rows {
		for shift, keys := range row {
			for c, k := range keys {
				if t, ok := kedmanee[k]; ok && t >= 0x0E00 && t <= 0x0E7F {
					m[t] = keyPos{r, c, shift == 1}
				}
			}
		}
	}
	return m
}()

// Letters that sound alike or look alike: a spelling slip, not a finger slip.
var lookAlike = func() map[[2]rune]bool {
	m := map[[2]rune]bool{}
	for _, g := range []string{"คฅฆ", "สศษซ", "ทธฑฒ", "นณ", "ลฬ", "ดฎ", "ตฏ", "ยญ", "พภ", "ขฃ", "ชฌ", "หฮ", "ไใ", "ุู", "ิี", "ึื", "่้๊๋", "ะั"} {
		rs := []rune(g)
		for _, a := range rs {
			for _, b := range rs {
				if a != b {
					m[[2]rune{a, b}] = true
				}
			}
		}
	}
	return m
}()

// isMark: Thai vowel and tone marks written above or below a letter; easy to
// miss or add by accident.
func isMark(r rune) bool {
	return unicode.Is(unicode.Mn, r)
}

func subCost(a, b rune) float64 {
	if a == b {
		return 0
	}
	if lookAlike[[2]rune{a, b}] {
		return 0.4
	}
	pa, okA := thaiKeys[a]
	pb, okB := thaiKeys[b]
	if okA && okB {
		if pa.row == pb.row && pa.col == pb.col {
			return 0.3 // same key, shift slipped
		}
		dr, dc := pa.row-pb.row, pa.col-pb.col
		if dr >= -1 && dr <= 1 && dc >= -1 && dc <= 1 {
			return 0.5 // the key next to it
		}
	}
	if isMark(a) && isMark(b) {
		return 0.5
	}
	return 1
}

func gapCost(r rune) float64 {
	if isMark(r) {
		return 0.3
	}
	return 1
}

// typoDistance: weighted edit distance from q to w (swaps of two letters
// cost 0.5). With inside, q may match any part of w: the part is w[start:end].
func typoDistance(q, w []rune, inside bool) (cost float64, start, end int) {
	m, n := len(q), len(w)
	prev2 := make([]float64, n+1)
	prev := make([]float64, n+1)
	cur := make([]float64, n+1)
	startPrev := make([]int, n+1)
	startCur := make([]int, n+1)
	startPrev2 := make([]int, n+1)
	for j := 0; j <= n; j++ {
		startPrev[j] = j
		if inside && j < n && (isMark(w[j]) || (j > 0 && leading(w[j-1]))) {
			prev[j] = 1e9 // a part never starts with a mark cut from its letter, nor after a leading vowel
		}
		if !inside && j > 0 {
			prev[j] = prev[j-1] + gapCost(w[j-1])
			startPrev[j] = 0
		}
	}
	for i := 1; i <= m; i++ {
		cur[0] = prev[0] + gapCost(q[i-1])
		startCur[0] = 0
		for j := 1; j <= n; j++ {
			best, start := prev[j-1]+subCost(q[i-1], w[j-1]), startPrev[j-1]
			if c := prev[j] + gapCost(q[i-1]); c < best {
				best, start = c, startPrev[j]
			}
			if c := cur[j-1] + gapCost(w[j-1]); c < best {
				best, start = c, startCur[j-1]
			}
			if i > 1 && j > 1 && q[i-1] == w[j-2] && q[i-2] == w[j-1] {
				if c := prev2[j-2] + 0.5; c < best {
					best, start = c, startPrev2[j-2]
				}
			}
			cur[j], startCur[j] = best, start
		}
		prev2, prev, cur = prev, cur, prev2
		startPrev2, startPrev, startCur = startPrev, startCur, startPrev2
	}
	if !inside {
		return prev[n], 0, n
	}
	best, end := prev[0], 0
	for j := 1; j <= n; j++ {
		if j < n && (isMark(w[j]) || unfinished(w[j-1])) {
			continue // nor ends before the marks of its last letter, nor mid-syllable ("เด็" of "เด็ก")
		}
		if prev[j] < best {
			best, end = prev[j], j
		}
	}
	return best, startPrev[end], end
}

// leading: เ แ โ ใ ไ, written before the consonant they go with.
func leading(r rune) bool { return r >= 'เ' && r <= 'ไ' }

// unfinished: a syllable cannot end here: a leading vowel, or ั / ็, which
// are always followed by a final consonant.
func unfinished(r rune) bool { return leading(r) || r == 'ั' || r == '็' }

func baseLen(rs []rune) int {
	n := 0
	for _, r := range rs {
		if !isMark(r) {
			n++
		}
	}
	return n
}

// allowedTypo: how far a word of n letters may be from what it means.
func allowedTypo(n int) float64 {
	switch {
	case n < 3:
		return 0
	case n == 3:
		return 0.6
	case n == 4:
		return 1.0
	default:
		return min(2.0, 0.3*float64(n))
	}
}

type vocabWord struct {
	runes   []rune
	trusted bool // a synonym, category word or tag: a whole word
}

// buildVocab: the words campaigns are found by. Titles and shop names are
// split at spaces, digits and signs; Thai runs inside them are matched in
// part (typoDistance inside).
func buildVocab(docs []*Doc, synonyms [][]string) []vocabWord {
	seen := map[string]bool{}
	var out []vocabWord
	add := func(w string, trusted bool) {
		w = compact(Normalize(w))
		if utf8.RuneCountInString(w) < 2 || seen[w] {
			return
		}
		seen[w] = true
		out = append(out, vocabWord{[]rune(w), trusted})
	}
	for _, g := range synonyms {
		for _, w := range g {
			add(w, true)
		}
	}
	for _, ws := range Categories {
		for _, w := range ws {
			add(w, true)
		}
	}
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool {
			return !(unicode.IsLetter(r) || isMark(r))
		})
	}
	for _, d := range docs {
		for _, t := range d.Tags {
			add(t, true)
		}
		for _, w := range split(d.Title + " " + d.Shop + " " + d.Also + " " + d.Places) {
			add(w, false)
		}
	}
	return out
}

// known: 2 = a synonym group or a campaign's title, shop or tags have this
// word; 1 = only some description has it, which may be by chance (Thai has no
// spaces: "สีสันสดใส" holds "นสด"); 0 = nowhere.
func (s *Snapshot) known(w string) int {
	if len(s.synonymsOf(w)) > 0 {
		return 2
	}
	cw := compact(w)
	level := 0
	for _, d := range s.Docs {
		if strings.Contains(d.shown, cw) {
			return 2
		}
		if level == 0 && strings.Contains(d.all, w) {
			level = 1
		}
	}
	return level
}

// Correct fixes typos in a short search (one or two words) that finds
// nothing as typed. ok is false when nothing was changed.
func (s *Snapshot) Correct(raw string) (string, bool) {
	text := Normalize(raw)
	words := strings.Fields(text)
	if len(words) == 0 || len(words) > 2 || utf8.RuneCountInString(compact(text)) > 14 {
		return "", false
	}
	if _, kb := FromEnglishKeyboard(text); kb {
		return "", false // the keyboard was on English: handled by Search
	}
	changed := false
	for i, w := range words {
		limit := allowedTypo(baseLen([]rune(compact(w))))
		wholeOnly := false
		switch s.known(w) {
		case 2:
			continue
		case 1:
			// Some description has it ("น้องหมา" holds "หมา"): it may be a
			// real word. Only a clear one-key slip of a known whole word
			// (a synonym, category or tag) is corrected.
			limit, wholeOnly = min(limit, 0.5), true
		}
		if fix := s.closest(w, limit, wholeOnly); fix != "" {
			words[i], changed = fix, true
		}
	}
	if !changed {
		return "", false
	}
	return strings.Join(words, " "), true
}

// closest: the vocabulary word (or part of a title) nearest to w within the
// typo allowance; ties go to whole words, then to what more campaigns use.
func (s *Snapshot) closest(w string, limit float64, wholeOnly bool) string {
	q := []rune(compact(w))
	n := baseLen(q)
	if limit == 0 {
		return ""
	}
	type cand struct {
		text    string
		cost    float64
		trusted bool
	}
	var best []cand
	bestCost := limit + 0.001
	for _, v := range s.vocab {
		if wholeOnly && !v.trusted {
			continue
		}
		vb := baseLen(v.runes)
		if vb+1 < n || (v.trusted && vb > n+2) {
			continue
		}
		cost, from, to := typoDistance(q, v.runes, !v.trusted)
		text := string(v.runes[from:to])
		if baseLen(v.runes[from:to]) < n-1 {
			continue // too little of it matched
		}
		// A piece of a longer title word: Thai has no spaces, so a piece
		// may be no word at all ("ไอรอน" must not become "อร้อน"). The
		// start or end of the word: up to one full mistake; the middle:
		// only a one-key slip.
		if !v.trusted && (from > 0 || to < len(v.runes)) {
			switch {
			case from == 0 || to == len(v.runes):
				if cost > 1.0 {
					continue
				}
			case cost > 0.6:
				continue
			}
		}
		switch {
		case cost < bestCost-0.001:
			bestCost, best = cost, []cand{{text, cost, v.trusted}}
		case cost <= bestCost+0.001:
			best = append(best, cand{text, cost, v.trusted})
		}
	}
	if len(best) == 0 {
		return ""
	}
	pick, pickScore := "", -1
	for _, c := range best {
		score := 0
		if c.trusted {
			score += 100000
		}
		for _, d := range s.Docs {
			if strings.Contains(d.shown, c.text) {
				score++
			}
		}
		if score > pickScore {
			pick, pickScore = c.text, score
		}
	}
	return pick
}
