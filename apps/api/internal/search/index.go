package search

import (
	"maps"
	"math"
	"slices"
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
	ByBranch                         bool // seats per branch
	OpensAt, ClosesAt                time.Time
	Also                             string    // title and shop in other languages: found by them like by tags
	Places                           string    // the places where it can be used: names in every language, districts and stations
	I18n                             any       // the caller's: not used here
	Embedding                        []float32 // unit length; nil = not made yet

	title, desc, shop, tags string   // normalized
	places                  string   // normalized
	fz                      []string // letter pairs of title + shop + tags, in order
	shown, all              string   // compact title+shop+tags; every text with its spaces
}

// Snapshot is everything a search needs, rebuilt every few seconds.
type Snapshot struct {
	Docs     []*Doc
	synonyms [][]string                // normalized groups
	related  []bool                    // per group: related words, not the same thing ("ปิ้งย่าง", "หมูกระทะ")
	clicks   map[string]map[string]int // search text -> campaign -> clicks
	byID     map[string]*Doc
	vocab    []vocabWord // words to correct typos towards
	brands   []brandNames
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

// Group is a set of words from the admin console: the same thing (names,
// aliases, spellings, languages) or, with Related, things that go together.
type Group struct {
	Words   []string
	Related bool
}

// NewSnapshot prepares docs, groups of same-meaning words and click counts.
func NewSnapshot(docs []*Doc, synonyms [][]string, clicks map[string]map[string]int) *Snapshot {
	groups := make([]Group, len(synonyms))
	for i, g := range synonyms {
		groups[i] = Group{Words: g}
	}
	return NewSnapshotGroups(docs, groups, clicks)
}

// NewSnapshotGroups prepares docs, word groups and click counts for searching.
func NewSnapshotGroups(docs []*Doc, synonyms []Group, clicks map[string]map[string]int) *Snapshot {
	s := &Snapshot{Docs: docs, clicks: clicks, byID: make(map[string]*Doc, len(docs))}
	for _, d := range docs {
		d.prepare()
		s.byID[d.ID] = d
	}
	for _, g := range synonyms {
		var norm []string
		for _, w := range g.Words {
			if w = Normalize(w); w != "" {
				norm = append(norm, w)
			}
		}
		if len(norm) > 1 {
			s.synonyms = append(s.synonyms, norm)
			s.related = append(s.related, g.Related)
		}
	}
	if s.clicks == nil {
		s.clicks = map[string]map[string]int{}
	}
	s.vocab = buildVocab(docs, s.synonyms)
	return s
}

func (d *Doc) prepare() {
	d.title, d.desc, d.shop = Normalize(d.Title), Normalize(d.Description), Normalize(d.Shop)
	d.tags = Normalize(strings.Join(d.Tags, " ") + " " + d.Also)
	d.places = Normalize(d.Places)
	d.fz = pairSeq(d.title + " " + d.shop + " " + d.tags)
	d.shown = compact(d.title + d.shop + d.tags + d.places)
	d.all = d.title + " " + d.shop + " " + d.tags + " " + d.places + " " + d.desc
}

func (s *Snapshot) Doc(id string) *Doc { return s.byID[id] }

// WithTags is the snapshot as it would be if the campaign had these tags, to
// show an admin what a word would do. s itself is shared and stays as it is.
func (s *Snapshot) WithTags(id string, tags []string) *Snapshot {
	old := s.byID[id]
	if old == nil {
		return s
	}
	d := *old
	d.Tags = tags
	d.prepare()
	c := *s
	c.Docs = slices.Clone(s.Docs)
	c.Docs[slices.Index(c.Docs, old)] = &d
	c.byID = maps.Clone(s.byID)
	c.byID[id] = &d
	c.vocab = buildVocab(c.Docs, c.synonyms)
	return &c
}

// Near: the campaigns close in meaning to a text. Looser than finding one by
// a short word: an admin looks at each before anything is done with it.
func (s *Snapshot) Near(vector []float32) map[string]bool {
	cos := map[string]float64{}
	mean := 0.0
	for _, d := range s.Docs {
		if len(vector) > 0 && len(d.Embedding) == len(vector) {
			c := dot(vector, d.Embedding)
			cos[d.ID] = c
			mean += c
		}
	}
	out := map[string]bool{}
	if len(cos) < semMinDocs {
		return out
	}
	mean /= float64(len(cos))
	for id, c := range cos {
		if c-mean >= semAlone && c >= semMinCos {
			out[id] = true
		}
	}
	return out
}

// offers: the campaign gives what a preference asks for.
func (d *Doc) offers(pref string) bool {
	switch pref {
	case "cheap":
		return strings.ContainsAny(d.title, "%") || strings.Contains(d.all, "ส่วนลด") ||
			strings.Contains(d.title, "ลด") || strings.Contains(d.all, "แถม") || strings.Contains(d.all, "ราคาพิเศษ")
	case "free":
		return strings.Contains(d.all, "ฟรี") || strings.Contains(d.all, "free")
	}
	return false
}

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

// Interpretation is what the language model made of a long search text.
type Interpretation struct {
	Keywords  []string    `json:"keywords"`
	Brands    []string    `json:"brands,omitempty"` // of the keywords, the brand or shop names
	Related   []string    `json:"related"`
	Exclude   []string    `json:"exclude,omitempty"`
	Category  string      `json:"category"`
	Phase     string      `json:"phase"`
	Intent    string      `json:"intent,omitempty"`    // "browse": nothing named, show the best ("กินอะไรดี")
	Soft      []string    `json:"soft,omitempty"`      // "cheap", "free": order, never filter
	Ambiguous []Ambiguity `json:"ambiguous,omitempty"` // "แมค": McDonald's or Mac
}

// Ambiguity: a word that can mean different things; the page offers them.
type Ambiguity struct {
	Text    string   `json:"text"`
	Options []string `json:"options"`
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
	Guess    bool      // the hint says what an unknown name is ("สตาบัค" = coffee): everything found is only related
	Vector   []float32 // the text's meaning (unit length); nil = no embedding service
	Personal Personal
	Limit    int
}

type Hit struct {
	Doc   *Doc
	Score float64
	Tier  int // 3 = every word, in the title, shop or tags as typed; 2 = every word some way; 1 = related
}

// Result says what was searched, so the page can show it.
type Result struct {
	Hits      []Hit    // match what was asked: every word (some way), or clearly the meaning of a sentence
	Related   []Hit    // match part of it, or only by meaning: shown apart as "ใกล้เคียง"
	Keyboard  string   // the text read as Thai typed on an English keyboard, when only that found something
	Words     []string // words searched for besides the text itself (synonyms, the language model)
	Excluded  []string // words the person said they don't want
	Ignored   []string // asked for but not searchable yet (a price limit)
	Missing   []string // brands asked for that have no campaign here: what was found is the same kind of thing
	Soft      []string // preferences used to order: "cheap", "free"
	Browse    string   // a category shown at its best, for "กินอะไรดี"
	Ambiguous []Ambiguity
}

type variant struct {
	text    string
	w       float64
	fuzz    bool // also try near misses (only for what the person typed)
	direct  bool // what the person typed (or the model read from it), not a synonym
	related bool // from a "related" word group: goes with it, is not it
}

// maxRelated: related campaigns shown under the matches.
const maxRelated = 10

// Meaning. BGE-M3 gives every Thai text some likeness to every other (0.3
// to 0.45 for unrelated ones), so a campaign counts by how far it stands
// above the average campaign for this text. Measured on our campaigns with
// sentences sharing no word with them: the right campaign stood 0.10 to 0.14
// above average; unrelated texts 0.03 to 0.04.
const (
	semAlone   = 0.07 // found by meaning alone from this far above average
	semMinCos  = 0.40
	semFullGap = 0.15 // full meaning bonus from here
	// A word or two (not a sentence) found by meaning alone: measured on
	// BGE-M3, brand names the model does not know stay below these.
	semShortGap = 0.12
	semShortCos = 0.47
	semMax      = 3.0
	semMinDocs  = 5 // fewer campaigns than this: the average says nothing
)

func (s *Snapshot) Search(q Query) Result {
	if q.Limit <= 0 {
		q.Limit = 40
	}
	text := Normalize(q.Text)
	var res Result
	p := parseQuery(text)
	res.Ignored = p.ignored
	exclude := p.exclude
	if q.Hint != nil {
		for _, w := range q.Hint.Exclude { // the text and the model often name the same
			if !slices.Contains(exclude, w) {
				exclude = append(exclude, w)
			}
		}
	}
	res.Excluded = exclude
	soft := p.soft
	browse := p.browse
	if q.Hint != nil {
		soft = append(soft, q.Hint.Soft...)
		res.Ambiguous = q.Hint.Ambiguous
		if q.Hint.Intent == "browse" && q.Hint.Category != "" {
			browse = q.Hint.Category
		}
	}
	res.Soft = soft
	if browse != "" {
		res.Browse = browse
		p.alts = nil
		if q.Category == "" {
			q.Category = browse
		}
	}
	brands := s.mentioned(text, q.Hint)

	// Each alternative ("กาแฟหรือชา": กาแฟ, ชา) is searched on its own; a
	// campaign counts by the one it matches best. The model's keywords,
	// when there are any, stand for the whole text.
	type alt struct{ groups, kb [][]variant }
	var alts []alt
	var conv string
	if browse != "" {
		// nothing to match: the category's best
	} else if q.Hint != nil && len(q.Hint.Keywords) > 0 {
		alts = append(alts, alt{groups: s.groups(text, q.Hint, &res)})
	} else {
		for _, a := range p.alts {
			al := alt{groups: s.groups(a, nil, &res)}
			// Text typed with the keyboard on English: searched as Thai too,
			// but only used for campaigns the text itself does not find.
			// A word people search ("bogo") is not Thai on the wrong keyboard.
			if c, kb := FromEnglishKeyboard(a); kb && !s.inGroup(a) {
				var ignore Result
				al.kb, conv = s.groups(c, nil, &ignore), c
			}
			alts = append(alts, al)
		}
	}
	searched := len(alts) > 0
	// A sentence, not a list of short names ("kfc หรือ mc" is two words).
	sentence := false
	for _, a := range p.alts {
		sentence = sentence || NeedsInterpretation(a)
	}
	if q.Hint != nil && len(q.Hint.Keywords) > 0 {
		sentence = NeedsInterpretation(text)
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
	unwanted := s.expand(exclude)

	var hits []Hit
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
		if d.mentions(unwanted) {
			continue
		}
		var lx lexMatch
		for _, a := range alts {
			m := lexical(d, a.groups)
			if m.score == 0 && a.kb != nil {
				if m = lexical(d, a.kb); m.score > 0 {
					m.score *= 0.95
					res.Keyboard = conv
				}
			}
			if m.better(lx) {
				lx = m
			}
		}
		sem, gap := 0.0, 0.0
		if c, ok := cos[d.ID]; ok {
			gap = c - mean
			sem = semMax * math.Min(1, math.Max(0, gap/semFullGap))
			// Meaning alone: a short word must stand out more. A name the
			// model does not know ("สตาบัค" cos 0.40, "kfc" no clear
			// winner) is near anything; "ของหวาน" (0.51) or "ปวดหลัง"
			// (0.53) is near what it means.
			alone, minCos := semAlone, semMinCos
			if !sentence {
				alone, minCos = semShortGap, semShortCos
			}
			if lx.score == 0 && (gap < alone || c < minCos) {
				sem = 0
			}
		}
		if searched && lx.score == 0 && sem == 0 {
			continue
		}

		// How well it matches what was asked; popularity and the person's
		// taste only order campaigns within the same tier.
		tier := 1
		switch {
		case q.Guess:
			// stays related: not what was asked for, the same kind of thing
		case !searched:
			tier = 2
		case lx.coverage >= 1 && lx.direct:
			tier = 3
		case lx.coverage >= 1:
			tier = 2
		case q.Hint != nil && lx.coverage >= 0.5:
			tier = 2 // the model's keywords: the main ones are enough
		case sentence && gap >= semAlone+0.03:
			tier = 2 // a sentence clearly about this campaign
		}

		score := lx.score + sem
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
		for _, p := range soft {
			if d.offers(p) {
				score += 0.8
			}
		}
		hits = append(hits, Hit{Doc: d, Score: score, Tier: tier})
	}
	// A brand asked for that has no campaign here: say so, and what was
	// found stands for it ("สตาบัค": other coffee).
	for _, b := range brands {
		owned := false
		for _, d := range s.Docs {
			if d.ownedBy(b) {
				owned = true
				break
			}
		}
		if !owned {
			res.Missing = append(res.Missing, b.name)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Tier != hits[j].Tier {
			return hits[i].Tier > hits[j].Tier
		}
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Doc.ClosesAt.Before(hits[j].Doc.ClosesAt)
	})
	for _, h := range hits {
		switch {
		case h.Tier >= 2 && len(res.Hits) < q.Limit:
			res.Hits = append(res.Hits, h)
		case h.Tier == 1 && len(res.Related) < maxRelated:
			res.Related = append(res.Related, h)
		}
	}
	return res
}

// expand: the words and every same-meaning word of their groups.
func (s *Snapshot) expand(words []string) []string {
	var out []string
	for _, w := range words {
		if w = Normalize(w); utf8.RuneCountInString(compact(w)) < 2 {
			continue
		}
		out = append(out, compact(w))
		for _, syn := range s.synonymsOf(w) {
			if !syn.related {
				out = append(out, compact(syn.text))
			}
		}
	}
	return out
}

// mentions: the campaign has one of these (compact) words anywhere.
func (d *Doc) mentions(words []string) bool {
	if len(words) == 0 {
		return false
	}
	all := compact(d.all)
	for _, w := range words {
		if strings.Contains(all, w) {
			return true
		}
	}
	return false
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
		// Letters spelled out one by one ("b r e w") are one word.
		if spelled(words) {
			words = []string{compact(text)}
		}
	}
	extra := map[string]bool{}
	var out [][]variant
	for i, w := range words {
		// A word some campaign shows as typed is not a typo: no near misses
		// ("เคเอฟซี" is KFC, not "เอสเอฟ ซีเนม่า").
		g := []variant{{text: w, w: 1, fuzz: !s.shown(w), direct: true}}
		if i == 0 && len(words) > 1 {
			g = append(g, variant{text: text, w: 1.2, direct: true}) // the whole text, as typed
		}
		for _, v := range append([]variant(nil), g...) {
			for _, syn := range s.synonymsOf(v.text) {
				f := 0.8
				if syn.related {
					f = 0.4 // goes with it, is not it: below the real thing
				}
				g = append(g, variant{text: syn.text, w: f * v.w, related: syn.related})
				extra[syn.text] = true
			}
		}
		out = append(out, g)
		// Two words typed without a space, one of them a known word:
		// "อาหารคลีน" also looks for "คลีน" on its own.
		for _, rest := range s.leftovers(w) {
			out = append(out, []variant{{text: rest, w: 1, fuzz: true, direct: true}})
		}
	}
	if hint != nil && len(out) > 0 {
		for _, r := range hint.Related {
			// With a brand named, the related words are what it sells:
			// another shop's coffee is not the brand.
			out[0] = append(out[0], variant{text: r, w: 0.7, related: len(hint.Brands) > 0})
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

// shown: some campaign has w in its title, shop, tags or places, as typed.
func (s *Snapshot) shown(w string) bool {
	cw := compact(Normalize(w))
	if utf8.RuneCountInString(cw) < 2 {
		return false
	}
	for _, d := range s.Docs {
		if strings.Contains(d.shown, cw) {
			return true
		}
	}
	return false
}

// inGroup: the text is a word of a synonym group as it stands.
func (s *Snapshot) inGroup(text string) bool {
	ct := compact(Normalize(text))
	for _, g := range s.synonyms {
		for _, w := range g {
			if compact(w) == ct {
				return true
			}
		}
	}
	return false
}

// leftovers: what is left of a one-word text around a synonym-group word
// inside it (3+ letters each, like the rule in synonymsOf), so "อาหารคลีน"
// gives "คลีน". Nothing when the text is that word or has spaces.
func (s *Snapshot) leftovers(text string) []string {
	ct := compact(text)
	if ct != Normalize(text) {
		return nil // has spaces: words are already separate
	}
	if s.inGroup(text) {
		return nil // the text is a word of its own ("โรงหนัง"), not two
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

type synonym struct {
	text    string
	related bool
}

// synonymsOf: the other words of every group with a word the text contains
// (or that contains the text), including that word itself when it is only
// part of the text ("นวดเท้า" -> นวด, สปา, massage, ...).
func (s *Snapshot) synonymsOf(text string) []synonym {
	ct := compact(text)
	if utf8.RuneCountInString(ct) < 2 {
		return nil
	}
	var out []synonym
	for gi, g := range s.synonyms {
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
				out = append(out, synonym{w, s.related[gi]})
			}
		}
	}
	return out
}

// lexMatch is how a campaign matches the words of a search.
type lexMatch struct {
	score    float64
	coverage float64 // share of the words found (some way)
	direct   bool    // every word found as typed in the title, shop or tags
}

func (m lexMatch) better(o lexMatch) bool {
	if m.coverage != o.coverage {
		return m.coverage > o.coverage
	}
	return m.score > o.score
}

// lexical: each group scores its best way of being written; groups that
// find nothing lower the total (a search for two things ranks campaigns
// with both first).
func lexical(d *Doc, groups [][]variant) lexMatch {
	if len(groups) == 0 {
		return lexMatch{}
	}
	sum, matched, direct := 0.0, 0, 0
	for _, g := range groups {
		best, bestDirect, bestBroad := 0.0, false, false
		for _, v := range g {
			f, fuzzy := field(d, v)
			if sc := v.w * f; sc > best {
				// Another word for it found only in a description ("ขนม" in
				// a dog groomer's text) is not a match of what was typed.
				best, bestDirect, bestBroad = sc, v.direct && !fuzzy && f >= 2.5, f == categoryScore || v.related || (!v.direct && f == descScore)
			}
		}
		// Only the campaign's category ("ทำเล็บ" is beauty, so is a
		// massage) or a related word (สตาบัค ~ กาแฟ): scored, but not a
		// match of the word.
		if best > 0 && !bestBroad {
			matched++
			if bestDirect {
				direct++
			}
		}
		sum += best
	}
	if sum == 0 {
		return lexMatch{}
	}
	cov := float64(matched) / float64(len(groups))
	return lexMatch{score: sum * (0.4 + 0.6*cov), coverage: cov, direct: direct == len(groups)}
}

// inside: w is in s, but not as the tail of another syllable: a Thai
// consonant right after a leading vowel belongs to it ("หมา" is not in
// "เหมาะ", "นา" not in "เนา").
func inside(s, w string) bool {
	first, _ := utf8.DecodeRuneInString(w)
	if first < 'ก' || first > 'ฮ' {
		return strings.Contains(s, w)
	}
	for from := 0; ; {
		i := strings.Index(s[from:], w)
		if i < 0 {
			return false
		}
		i += from
		prev, _ := utf8.DecodeLastRuneInString(s[:i])
		if prev < 'เ' || prev > 'ไ' { // เ แ โ ใ ไ
			return true
		}
		from = i + len(w)
	}
}

// latinIn: w starts a word of s ("tea" is in "tea time" and "teatime",
// not in "steamed").
func latinIn(s, w string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], w)
		if i < 0 {
			return false
		}
		i += from
		prev, _ := utf8.DecodeLastRuneInString(s[:i])
		if i == 0 || !(prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9') {
			return true
		}
		from = i + len(w)
	}
}

// categoryScore: the word only names the campaign's category.
const categoryScore = 1.0

// placeScore: the word names a place where the campaign can be used.
// descScore: the word is only in its description.
const (
	placeScore = 2.0
	descScore  = 1.2
)

// field: where v is in the campaign, as a score; fuzzy says it was a near miss.
func field(d *Doc, v variant) (float64, bool) {
	t := v.text
	n := utf8.RuneCountInString(compact(t))
	if n < 2 && !isLatinWord(t) {
		return 0, false // one Thai letter matches everything
	}
	ct := compact(t)
	// A two-letter Thai synonym ("ชา") is in too many other words ("ชาบู",
	// "ชาม"): only a tag that is exactly it counts.
	if !v.direct && n < 3 && !isLatinWord(t) {
		for _, tag := range d.Tags {
			if compact(Normalize(tag)) == ct {
				return 2.5, false
			}
		}
		return 0, false
	}
	in := func(s string) bool { return inside(compact(s), ct) }
	if !v.direct && isLatinWord(t) {
		// An English word for it starts a word: "tea" is not in "steamed".
		in = func(s string) bool { return latinIn(s, Normalize(t)) }
	}
	switch {
	case in(d.title):
		return 3, false
	case in(d.shop):
		return 2.5, false
	case in(d.tags):
		return 2.5, false
	case in(d.places):
		return placeScore, false
	case in(d.desc):
		return descScore, false
	}
	for _, w := range Categories[d.Category] {
		if w == t {
			return categoryScore, false
		}
	}
	// Near misses only for words long enough to tell apart: a short one
	// shares its few letters with too much ("แอร์" with "แคร์", "ชาไทย"
	// with "ทั่วไทย").
	if v.fuzz && n >= 5 {
		need := 0.4
		if n == 5 {
			need = 0.6
		}
		if f := d.fuzzy(t); f >= need {
			return 2.4 * f, true
		}
	}
	return 0, false
}

func spelled(words []string) bool {
	if len(words) < 2 {
		return false
	}
	for _, w := range words {
		if utf8.RuneCountInString(w) != 1 {
			return false
		}
	}
	return true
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
