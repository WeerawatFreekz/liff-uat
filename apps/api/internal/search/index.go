package search

import (
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Doc is one live campaign as search sees it.
type Doc struct {
	ID, Title, Description, ImageURL string
	Shop, ShopID, Category           string
	Tags                             []string
	Capacity, Remaining              int
	OpensAt, ClosesAt                time.Time
	Embedding                        []float32 // unit length; nil = not made yet

	title, desc, shop, tags string   // normalized
	fz                      []string // letter pairs of title + shop + tags, in order
	shown, all              string   // compact title+shop+tags; every text with its spaces
}

// Snapshot is everything a search needs, rebuilt every few seconds.
type Snapshot struct {
	Docs     []*Doc
	synonyms [][]string                // normalized groups
	clicks   map[string]map[string]int // search text -> campaign -> clicks
	byID     map[string]*Doc
	vocab    []vocabWord // words to correct typos towards
}

// Categories and the words that point at them (the admin form's list).
var Categories = map[string][]string{
	"food":      {"อาหาร", "ร้านอาหาร", "กิน", "food", "restaurant"},
	"drink":     {"เครื่องดื่ม", "คาเฟ่", "กาแฟ", "ชา", "drink", "cafe", "coffee"},
	"dessert":   {"ขนม", "เบเกอรี่", "ของหวาน", "เค้ก", "dessert", "bakery"},
	"beauty":    {"ความงาม", "สปา", "นวด", "เสริมสวย", "ทำเล็บ", "beauty", "spa"},
	"fashion":   {"แฟชั่น", "เสื้อผ้า", "รองเท้า", "กระเป๋า", "fashion"},
	"travel":    {"ท่องเที่ยว", "เที่ยว", "ที่พัก", "โรงแรม", "travel", "hotel"},
	"lifestyle": {"ไลฟ์สไตล์", "บันเทิง", "หนัง", "ฟิตเนส", "ยิม", "lifestyle"},
	"other":     {},
}

// Fixed order, so a text naming two categories always gives the same one.
var categoryOrder = []string{"beauty", "drink", "dessert", "food", "fashion", "travel", "lifestyle"}

// NewSnapshot prepares docs, synonym groups and click counts for searching.
func NewSnapshot(docs []*Doc, synonyms [][]string, clicks map[string]map[string]int) *Snapshot {
	s := &Snapshot{Docs: docs, clicks: clicks, byID: make(map[string]*Doc, len(docs))}
	for _, d := range docs {
		d.title, d.desc, d.shop = Normalize(d.Title), Normalize(d.Description), Normalize(d.Shop)
		d.tags = Normalize(strings.Join(d.Tags, " "))
		d.fz = pairSeq(d.title + " " + d.shop + " " + d.tags)
		d.shown = compact(d.title + d.shop + d.tags)
		d.all = d.title + " " + d.shop + " " + d.tags + " " + d.desc
		s.byID[d.ID] = d
	}
	for _, g := range synonyms {
		var norm []string
		for _, w := range g {
			if w = Normalize(w); w != "" {
				norm = append(norm, w)
			}
		}
		if len(norm) > 1 {
			s.synonyms = append(s.synonyms, norm)
		}
	}
	if s.clicks == nil {
		s.clicks = map[string]map[string]int{}
	}
	s.vocab = buildVocab(docs, s.synonyms)
	return s
}

func (s *Snapshot) Doc(id string) *Doc { return s.byID[id] }

// Shows: the text is in the title, shop name or tags (as typed, or with
// the keyboard read as Thai), not only somewhere in the description.
func (d *Doc) Shows(text string) bool {
	ct := compact(Normalize(text))
	if conv, ok := FromEnglishKeyboard(text); ok && !strings.Contains(compact(d.title+d.shop+d.tags), ct) {
		ct = compact(conv)
	}
	return ct != "" && strings.Contains(compact(d.title+" "+d.shop+" "+d.tags), ct)
}

// pairSeq: the letter pairs of text, in order. Pairs, not the usual
// triples: Thai tone marks and vowel signs are letters of their own, and a
// missing "ร์" breaks too many triples ("สตาบัค" for "สตาร์บัคส์").
func pairSeq(text string) []string {
	r := []rune(compact(text))
	out := make([]string, 0, len(r))
	for i := 0; i+2 <= len(r); i++ {
		out = append(out, string(r[i:i+2]))
	}
	return out
}

// fuzzy: how close term comes to any stretch of the doc's title, shop or
// tags of about its length, 0..1, by letter pairs in common.
func (d *Doc) fuzzy(term string) float64 {
	tq := pairSeq(term)
	if len(tq) < 2 || len(d.fz) == 0 {
		return 0
	}
	want := make(map[string]struct{}, len(tq))
	for _, t := range tq {
		want[t] = struct{}{}
	}
	best := 0.0
	for size := max(1, len(tq)-1); size <= len(tq)+2; size++ {
		for i := 0; i+size <= len(d.fz) || (i == 0 && size > len(d.fz)); i++ {
			win := d.fz[i:min(i+size, len(d.fz))]
			seen := make(map[string]struct{}, len(win))
			shared := 0
			for _, t := range win {
				if _, dup := seen[t]; dup {
					continue
				}
				seen[t] = struct{}{}
				if _, ok := want[t]; ok {
					shared++
				}
			}
			if j := float64(shared) / float64(len(want)+len(seen)-shared); j > best {
				best = j
			}
			if size > len(d.fz) {
				break
			}
		}
	}
	return best
}

// Interpretation is what Typhoon made of a long search text.
type Interpretation struct {
	Keywords []string `json:"keywords"`
	Related  []string `json:"related"`
	Category string   `json:"category"`
	Phase    string   `json:"phase"`
}

// Personal is what we know of the person searching.
type Personal struct {
	Categories map[string]float64 // share of their recent views per category
	Shops      map[string]bool    // shops they looked at
	Claimed    map[string]bool
	Pop        map[string]float64 // claims of the last days per campaign
}

type Query struct {
	Text     string // as typed
	Category string // filter chosen by the person; "" = any
	Phase    string // filter: "" | open | upcoming
	Hint     *Interpretation
	Vector   []float32 // the text's meaning (unit length); nil = no embedding service
	Personal Personal
	Limit    int
}

type Hit struct {
	Doc   *Doc
	Score float64
}

// Result says what was searched, so the page can show it.
type Result struct {
	Hits     []Hit
	Keyboard string   // the text read as Thai typed on an English keyboard, when only that found something
	Words    []string // words searched for besides the text itself (synonyms, Typhoon)
}

type variant struct {
	text string
	w    float64
	fuzz bool // also try near misses (only for what the person typed)
}

// Meaning. BGE-M3 gives every Thai text some likeness to every other (0.3
// to 0.45 for unrelated ones), so a campaign counts by how far it stands
// above the average campaign for this text. Measured on our campaigns with
// sentences sharing no word with them: the right campaign stood 0.10 to 0.14
// above average; unrelated texts 0.03 to 0.04.
const (
	semAlone   = 0.07 // found by meaning alone from this far above average
	semMinCos  = 0.40
	semFullGap = 0.15 // full meaning bonus from here
	semMax     = 3.0
	semMinDocs = 5 // fewer campaigns than this: the average says nothing
)

func (s *Snapshot) Search(q Query) Result {
	if q.Limit <= 0 {
		q.Limit = 40
	}
	text := Normalize(q.Text)
	var res Result
	groups := s.groups(text, q.Hint, &res)
	// Text typed with the keyboard on English: searched as Thai too, but only
	// used for campaigns the text itself does not find.
	var kbGroups [][]variant
	conv, kb := FromEnglishKeyboard(text)
	if kb && q.Hint == nil {
		var ignore Result
		kbGroups = s.groups(conv, nil, &ignore)
	}
	catHint := ""
	if q.Hint != nil {
		catHint = q.Hint.Category
	}
	if catHint == "" {
		catHint = categoryOf(text)
	}
	// Average likeness of all campaigns to the text, for the gaps below.
	var cos map[string]float64
	var mean float64
	if len(q.Vector) > 0 {
		cos = make(map[string]float64, len(s.Docs))
		for _, d := range s.Docs {
			if len(d.Embedding) == len(q.Vector) {
				c := dot(q.Vector, d.Embedding)
				cos[d.ID] = c
				mean += c
			}
		}
		if len(cos) < semMinDocs {
			cos = nil
		} else {
			mean /= float64(len(cos))
		}
	}
	var maxPop float64
	for _, p := range q.Personal.Pop {
		maxPop = math.Max(maxPop, p)
	}

	for _, d := range s.Docs {
		if q.Category != "" && d.Category != q.Category {
			continue
		}
		phase := "open"
		if time.Now().Before(d.OpensAt) {
			phase = "upcoming"
		}
		if q.Phase != "" && phase != q.Phase {
			continue
		}
		lex := lexical(d, groups)
		if lex == 0 && kbGroups != nil {
			if lex = 0.95 * lexical(d, kbGroups); lex > 0 {
				res.Keyboard = conv
			}
		}
		sem := 0.0
		if c, ok := cos[d.ID]; ok {
			gap := c - mean
			sem = semMax * math.Min(1, math.Max(0, gap/semFullGap))
			if lex == 0 && (gap < semAlone || c < semMinCos) {
				sem = 0
			}
		}
		if text != "" && lex == 0 && sem == 0 {
			continue
		}
		score := lex + sem
		if n := s.clicks[text][d.ID]; n > 0 {
			score += math.Min(1.5, 0.5*math.Log1p(float64(n)))
		}
		if catHint != "" && d.Category == catHint {
			score += 1
		}
		score += 0.8 * q.Personal.Categories[d.Category]
		if q.Personal.Shops[d.ShopID] {
			score += 0.4
		}
		if maxPop > 0 {
			score += 0.6 * q.Personal.Pop[d.ID] / maxPop
		}
		if phase == "open" {
			score += 0.3
		}
		if q.Personal.Claimed[d.ID] {
			score -= 1 // already theirs: still listed, lower down
		}
		res.Hits = append(res.Hits, Hit{Doc: d, Score: score})
	}
	sort.SliceStable(res.Hits, func(i, j int) bool {
		if res.Hits[i].Score != res.Hits[j].Score {
			return res.Hits[i].Score > res.Hits[j].Score
		}
		return res.Hits[i].Doc.ClosesAt.Before(res.Hits[j].Doc.ClosesAt)
	})
	if len(res.Hits) > q.Limit {
		res.Hits = res.Hits[:q.Limit]
	}
	return res
}

// groups: one group per thing asked for (a word of the text, or a keyword
// from Typhoon); each group has the ways it may be written.
func (s *Snapshot) groups(text string, hint *Interpretation, res *Result) [][]variant {
	if text == "" {
		return nil
	}
	var words []string
	if hint != nil && len(hint.Keywords) > 0 {
		words = hint.Keywords
	} else {
		words = strings.Fields(text)
	}
	extra := map[string]bool{}
	var out [][]variant
	for i, w := range words {
		g := []variant{{text: w, w: 1, fuzz: true}}
		if i == 0 && len(words) > 1 {
			g = append(g, variant{text: text, w: 1.2}) // the whole text, as typed
		}
		for _, v := range append([]variant(nil), g...) {
			for _, syn := range s.synonymsOf(v.text) {
				g = append(g, variant{text: syn, w: 0.8 * v.w})
				extra[syn] = true
			}
		}
		out = append(out, g)
		// Two words typed without a space, one of them a known word:
		// "อาหารคลีน" also looks for "คลีน" on its own.
		for _, rest := range s.leftovers(w) {
			out = append(out, []variant{{text: rest, w: 1, fuzz: true}})
		}
	}
	if hint != nil && len(out) > 0 {
		for _, r := range hint.Related {
			out[0] = append(out[0], variant{text: r, w: 0.7})
			extra[r] = true
		}
		for _, k := range hint.Keywords {
			extra[k] = true
		}
	}
	for _, w := range words {
		delete(extra, w)
	}
	delete(extra, text)
	for w := range extra {
		res.Words = append(res.Words, w)
	}
	sort.Strings(res.Words)
	return out
}

// leftovers: what is left of a one-word text around a synonym-group word
// inside it (3+ letters each, like the rule in synonymsOf), so "อาหารคลีน"
// gives "คลีน". Nothing when the text is that word or has spaces.
func (s *Snapshot) leftovers(text string) []string {
	ct := compact(text)
	if ct != Normalize(text) {
		return nil // has spaces: words are already separate
	}
	var best string
	for _, g := range s.synonyms {
		for _, w := range g {
			cw := compact(w)
			if cw != ct && utf8.RuneCountInString(cw) >= 3 && strings.Contains(ct, cw) &&
				utf8.RuneCountInString(cw) > utf8.RuneCountInString(best) {
				best = cw
			}
		}
	}
	if best == "" {
		return nil
	}
	var out []string
	for _, part := range strings.SplitN(ct, best, 2) {
		if utf8.RuneCountInString(part) >= 3 {
			out = append(out, part)
		}
	}
	return out
}

// synonymsOf: the other words of every group with a word the text contains
// (or that contains the text), including that word itself when it is only
// part of the text ("นวดเท้า" -> นวด, สปา, massage, ...).
func (s *Snapshot) synonymsOf(text string) []string {
	ct := compact(text)
	if utf8.RuneCountInString(ct) < 2 {
		return nil
	}
	var out []string
	for _, g := range s.synonyms {
		hit := false
		for _, w := range g {
			cw := compact(w)
			// Inside a longer text only from 3 letters: "ชา" is in "ชาบู" too.
			inText := ct == cw || (utf8.RuneCountInString(cw) >= 3 && strings.Contains(ct, cw))
			if inText || (utf8.RuneCountInString(ct) >= 3 && strings.Contains(cw, ct)) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		for _, w := range g {
			if w != text {
				out = append(out, w)
			}
		}
	}
	return out
}

// lexical: each group scores its best way of being written; groups that
// find nothing lower the total (a search for two things ranks campaigns
// with both first).
func lexical(d *Doc, groups [][]variant) float64 {
	if len(groups) == 0 {
		return 0
	}
	sum, matched := 0.0, 0
	for _, g := range groups {
		best := 0.0
		for _, v := range g {
			best = math.Max(best, v.w*field(d, v))
		}
		if best > 0 {
			matched++
		}
		sum += best
	}
	if matched == 0 {
		return 0
	}
	return sum * (0.4 + 0.6*float64(matched)/float64(len(groups)))
}

func field(d *Doc, v variant) float64 {
	t := v.text
	n := utf8.RuneCountInString(compact(t))
	if n < 2 && !isLatinWord(t) {
		return 0 // one Thai letter matches everything
	}
	ct := compact(t)
	switch {
	case strings.Contains(compact(d.title), ct):
		return 3
	case strings.Contains(compact(d.shop), ct):
		return 2.5
	case strings.Contains(compact(d.tags), ct):
		return 2.5
	case strings.Contains(compact(d.desc), ct):
		return 1.2
	}
	for _, w := range Categories[d.Category] {
		if w == t {
			return 1
		}
	}
	if v.fuzz && n >= 4 {
		if f := d.fuzzy(t); f >= 0.4 {
			return 2.4 * f
		}
	}
	return 0
}

func isLatinWord(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return s != ""
}

// categoryOf: a category the text names ("คาเฟ่" -> drink), or "".
func categoryOf(text string) string {
	ct := compact(text)
	for _, cat := range categoryOrder {
		for _, w := range Categories[cat] {
			if strings.Contains(ct, compact(w)) {
				return cat
			}
		}
	}
	return ""
}

func dot(a, b []float32) float64 {
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return s
}

// Unit scales v to length 1, so a dot product is the cosine.
func Unit(v []float32) []float32 {
	var n float64
	for _, x := range v {
		n += float64(x) * float64(x)
	}
	if n == 0 {
		return v
	}
	n = math.Sqrt(n)
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(float64(x) / n)
	}
	return out
}
