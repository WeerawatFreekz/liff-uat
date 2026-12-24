package httpapi

// Campaign search in LIFF (migration 0009). The search runs in memory over a
// snapshot of the live campaigns (package search); Postgres holds the
// synonyms, tags, embeddings and the totals the admin console reports.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/search"
)

const (
	searchTTL      = 20 * time.Second // snapshot age; admin changes also drop it
	maxSearchRunes = 100
	// Typhoon's free tier allows 200 requests a minute for all our users
	// together: stay under it and search without it beyond that.
	llmPerMinute = 150
	llmTimeout   = 5 * time.Second // gpt-5-mini: p50 1.7 s, p95 2.6 s
)

type searchCache struct {
	mu   sync.Mutex
	snap *search.Snapshot
	at   time.Time

	popular   []popularQuery // top search texts of the last weeks, for suggestions
	popularAt time.Time
}

func (c *searchCache) forget() {
	c.mu.Lock()
	c.snap = nil
	c.mu.Unlock()
}

type popularQuery struct {
	Query    string `json:"query"`
	Searches int    `json:"searches"`
}

// docI18n: a coupon's and its shop's translations, kept on its search.Doc.
type docI18n struct{ coupon, shop translations }

// placeWords: where place p is, as people type it: "เขตพญาไท" (which "พญาไท"
// is in), "BTS อารีย์", a sub-district. A mall's other names are left out:
// "ริมแม่น้ำเจ้าพระยา" would answer "น้ำ".
const placeWords = `
	CASE WHEN p.province = '` + bangkok + `' AND p.district <> '' THEN 'เขต' END || p.district, p.district,
	CASE WHEN p.kind = 'store' THEN array_to_string(array_remove(p.tags, p.district), ' ') END`

func (s *Server) searchSnapshot(ctx context.Context) (*search.Snapshot, error) {
	s.search.mu.Lock()
	defer s.search.mu.Unlock()
	if s.search.snap != nil && time.Since(s.search.at) < searchTTL {
		return s.search.snap, nil
	}
	// Same campaigns as the Homepage: live, listed, seats left. Of a long
	// description only the start: full terms name banks, brands and shops the
	// coupon is not about.
	rows, err := s.DB.Query(ctx, `
		SELECT c.id::text, c.title, left(c.description, 2000), c.image_url, w.name, c.workspace_id::text, c.category, c.tags,
		       c.capacity, c.granted_count, c.opens_at, c.closes_at, c.embedding, c.branch_quota, `+couponI18n+`, w.i18n,
		       (SELECT string_agg(DISTINCT concat_ws(' ', p.name, p.i18n->'en'->>'title', p.i18n->'zh'->>'title',
		            `+placeWords+`), ' ')
		        FROM branches b JOIN places p ON p.id = b.place_id
		        WHERE b.workspace_id = c.workspace_id AND `+nearBranch+`)
		FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id
		WHERE`+cardLive+` AND c.show_on_home AND c.granted_count < c.capacity
		ORDER BY c.closes_at LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	docs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*search.Doc, error) {
		d := &search.Doc{}
		var granted int
		var t docI18n
		var places *string
		err := r.Scan(&d.ID, &d.Title, &d.Description, &d.ImageURL, &d.Shop, &d.ShopID, &d.Category, &d.Tags,
			&d.Capacity, &granted, &d.OpensAt, &d.ClosesAt, &d.Embedding, &d.ByBranch, &t.coupon, &t.shop, &places)
		if places != nil {
			d.Places = *places
		}
		d.Also, d.I18n = strings.TrimSpace(t.coupon.titles()+" "+t.shop.titles()), t
		d.Remaining = max(d.Capacity-granted, 0)
		return d, err
	})
	if err != nil {
		return nil, err
	}
	rows, err = s.DB.Query(ctx, `SELECT words, kind = 'related' FROM search_synonyms`)
	if err != nil {
		return nil, err
	}
	syn, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (search.Group, error) {
		var g search.Group
		return g, r.Scan(&g.Words, &g.Related)
	})
	if err != nil {
		return nil, err
	}
	rows, err = s.DB.Query(ctx, `SELECT name, aliases, sells, category FROM search_brands`)
	if err != nil {
		return nil, err
	}
	brands, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (search.Brand, error) {
		var b search.Brand
		return b, r.Scan(&b.Name, &b.Aliases, &b.Sells, &b.Category)
	})
	if err != nil {
		return nil, err
	}
	syn = append(syn, search.BrandGroups(brands)...)
	rows, err = s.DB.Query(ctx, `
		SELECT query, campaign_id::text, clicks FROM search_clicks
		WHERE last_at > now() - interval '90 days' ORDER BY clicks DESC LIMIT 20000`)
	if err != nil {
		return nil, err
	}
	clicks := map[string]map[string]int{}
	var q, id string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&q, &id, &n}, func() error {
		if clicks[q] == nil {
			clicks[q] = map[string]int{}
		}
		clicks[q][id] = n
		return nil
	}); err != nil {
		return nil, err
	}
	snap := search.NewSnapshotGroups(docs, syn, clicks)
	snap.SetBrands(brands)
	s.search.snap, s.search.at = snap, time.Now()
	return s.search.snap, nil
}

// cleanQuery: the search text as stored and compared, or "" when empty.
func cleanQuery(raw string) string {
	q := search.Normalize(raw)
	if r := []rune(q); len(r) > maxSearchRunes {
		q = strings.TrimSpace(string(r[:maxSearchRunes]))
	}
	return q
}

// A search text that looks like a phone number, an e-mail or a long code is
// not kept in the statistics: it may be someone's personal data.
var personalish = regexp.MustCompile(`\d[\d\s-]{5,}\d|@`)

func storableQuery(q string) bool {
	return q != "" && utf8.RuneCountInString(q) <= 60 && !personalish.MatchString(q)
}

func hashKey(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:12])
}

type searchOut struct {
	SearchID  string             `json:"searchId"` // ties opening and claiming a result to this search (no person)
	Query     string             `json:"query"`
	Keyboard  string             `json:"keyboard,omitempty"` // "ค้นหาเป็น: นวด" (keyboard on English, or a typo)
	Words     []string           `json:"words"`              // also searched for
	Category  string             `json:"category,omitempty"` // a category the language model read from the text
	Excluded  []string           `json:"excluded"`           // "ไม่รวม: บุฟเฟ่ต์"
	Ignored   []string           `json:"ignored"`            // asked for, can't be searched yet ("ไม่เกิน 500")
	Missing   []string           `json:"missing"`            // brands asked for with no campaign here ("ยังไม่มีคูปองของ …")
	Soft      []string           `json:"soft"`               // "cheap": discounts first
	Browse    string             `json:"browse,omitempty"`   // "กินอะไรดี": the best of this category
	Ambiguous []search.Ambiguity `json:"ambiguous"`          // "แมค": หมายถึง …
	Items     []homeCard         `json:"items"`              // match what was asked
	Related   []homeCard         `json:"related"`            // "ใกล้เคียง": part of it, or by meaning
	Fallback  bool               `json:"fallback"`           // nothing at all: items are popular campaigns instead
}

// GET /v1/search?q=&category=&phase=
func (s *Server) searchCampaigns(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	start := time.Now()
	if !s.allow(ctx, "rl:search:"+sess.UserID, 150, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ค้นหาบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	q := cleanQuery(r.URL.Query().Get("q"))
	prev := cleanQuery(r.URL.Query().Get("prev")) // the last search, when it found nothing
	category := r.URL.Query().Get("category")
	if _, ok := search.Categories[category]; !ok {
		category = ""
	}
	phase := r.URL.Query().Get("phase")
	if phase != "open" && phase != "upcoming" {
		phase = ""
	}
	snap, err := s.searchSnapshot(ctx)
	if err != nil {
		s.internal(w, "search snapshot", err)
		return
	}
	personal := s.personal(ctx, sess.UserID, snap)

	res, query, fixed := runSearch(snap, search.Query{Text: q, Category: category, Phase: phase, Personal: personal},
		func(text string, word bool) *search.Interpretation { return s.interpret(ctx, text, word) },
		func(text string) []float32 { return s.queryVector(ctx, text) })
	if res.Keyboard == "" {
		res.Keyboard = fixed // shown as "ค้นหาเป็น …"
	}
	out := searchOut{SearchID: newSearchID(), Query: q, Keyboard: res.Keyboard, Words: res.Words,
		Excluded: res.Excluded, Ignored: res.Ignored, Missing: res.Missing, Soft: res.Soft, Browse: res.Browse,
		Ambiguous: res.Ambiguous, Items: []homeCard{}, Related: []homeCard{}}
	if out.Ambiguous == nil {
		out.Ambiguous = []search.Ambiguity{}
	}
	for _, l := range []*[]string{&out.Words, &out.Excluded, &out.Ignored, &out.Missing, &out.Soft} {
		if *l == nil {
			*l = []string{}
		}
	}
	if query.Hint != nil {
		out.Category = query.Hint.Category
	}
	now, lang, badges := time.Now(), langOf(r), s.badges()
	card := func(h search.Hit) homeCard {
		d := h.Doc
		t, _ := d.I18n.(docI18n)
		c := homeCard{i18n: t.coupon, shopI18n: t.shop, ID: d.ID, Title: d.Title, ImageURL: d.ImageURL, ShopName: d.Shop, Capacity: d.Capacity,
			Remaining: d.Remaining, OpensAt: d.OpensAt, ClosesAt: d.ClosesAt, Category: d.Category, ByBranch: d.ByBranch,
			Claimed: personal.Claimed[d.ID], Badges: slim(badges.coupon(d.ShopID, d.ID))}
		c.Phase = phaseOf(now, c.OpensAt, c.ClosesAt, "open", c.Remaining == 0)
		return c.in(lang)
	}
	for _, h := range res.Hits {
		out.Items = append(out.Items, card(h))
	}
	for _, h := range res.Related {
		out.Related = append(out.Related, card(h))
	}
	found, related := len(out.Items), len(out.Related)
	if found == 0 && related == 0 && q != "" {
		out.Fallback = true
		for _, h := range snap.Search(search.Query{Phase: "open", Personal: personal, Limit: 10}).Hits {
			out.Items = append(out.Items, card(h))
		}
	}
	s.metric(ctx, "searches", 1)
	s.sample(ctx, "search", time.Since(start))
	if storableQuery(q) {
		go s.recordSearch(out.SearchID, q, fixed, found, related, prev)
	}
	writeJSON(w, http.StatusOK, out)
}

// runSearch: the search as customers get it. hint and vector say what a text
// means; the admin console passes ones that never ask the language model.
// fixed is the word a typo was read as, or "".
func runSearch(snap *search.Snapshot, query search.Query, hint func(text string, word bool) *search.Interpretation,
	vector func(text string) []float32) (res search.Result, used search.Query, fixed string) {
	q := query.Text
	// A short text that finds nothing as typed and looks like a slip of
	// the finger ("กาปฟ") is searched as the word it most likely meant.
	if f, ok := snap.Correct(q); ok {
		query.Text, fixed = f, f
	}
	if q != "" {
		query.Hint = hint(query.Text, false)
		query.Vector = vector(query.Text)
	}
	res = snap.Search(query)
	// A short name that finds nothing at all ("สตาบัค", a brand with no
	// campaign here): the model says what kind of shop it is, and campaigns
	// of that kind are shown as related. Cached like sentences.
	if q != "" && query.Hint == nil && len(res.Hits) == 0 && len(res.Related) == 0 && fixed == "" && wordy(query.Text) {
		if h := hint(query.Text, true); h != nil {
			query.Hint, query.Guess = h, true
			res = snap.Search(query)
		}
	}
	return res, query, fixed
}

func newSearchID() string {
	var b [16]byte
	rand.Read(b[:]) //nolint:errcheck // never fails (Go 1.24+)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// recordSearch: daily totals, the search event, and the pair "prev found
// nothing, then q" for the admin console. No person is stored.
func (s *Server) recordSearch(id, q, corrected string, found, related int, prev string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	zero := 0
	if found == 0 {
		zero = 1
	}
	batch := &pgx.Batch{}
	batch.Queue(`
		INSERT INTO search_stats (day, query, searches, zero) VALUES ($1, $2, 1, $3)
		ON CONFLICT (day, query) DO UPDATE SET searches = search_stats.searches + 1, zero = search_stats.zero + $3`,
		time.Now().In(thaiTime).Format("2006-01-02"), q, zero)
	batch.Queue(`INSERT INTO search_events (search_id, kind, query, corrected, found, related) VALUES ($1, 'search', $2, $3, $4, $5)`,
		id, q, corrected, found, related)
	if prev != "" && prev != q && storableQuery(prev) {
		f := 0
		if found > 0 {
			f = 1
		}
		batch.Queue(`
			INSERT INTO search_refines (prev, next, times, found) VALUES ($1, $2, 1, $3)
			ON CONFLICT (prev, next) DO UPDATE SET times = search_refines.times + 1,
				found = search_refines.found + $3, last_at = now()`, prev, q, f)
	}
	if err := s.DB.SendBatch(ctx, batch).Close(); err != nil {
		s.Log.Warn("search stats", "err", err)
	}
}

// personal: the person's interests from what they opened lately, what they
// already won, and what is popular. A Redis failure only makes the order
// less personal.
func (s *Server) personal(ctx context.Context, userID string, snap *search.Snapshot) search.Personal {
	p := search.Personal{Categories: map[string]float64{}, Shops: map[string]bool{}}
	if ids, err := recs.RecentViews(ctx, s.Redis, userID, 20); err == nil && len(ids) > 0 {
		for _, id := range ids {
			if d := snap.Doc(id); d != nil {
				p.Categories[d.Category] += 1 / float64(len(ids))
				p.Shops[d.ShopID] = true
			}
		}
	}
	if claimed, err := s.userClaims(ctx, userID); err == nil {
		p.Claimed = claimed
	}
	if pop, err := recs.Popularity(ctx, s.Redis, time.Now()); err == nil {
		p.Pop = pop
	}
	return p
}

// interpret asks the language models what a long text is after; the answer
// is kept a week, so the same sentence costs one call. The cache key holds
// the prompt version and the chain of models (not which one answered): a new
// prompt or another set of models is asked afresh. nil when not needed or not available (then the text is searched
// as typed).
func (s *Server) interpret(ctx context.Context, q string, word bool) *search.Interpretation {
	if s.Interpreter == nil || (!word && !search.NeedsInterpretation(q)) {
		return nil
	}
	key := s.hintKey(q)
	if v, err := s.Redis.Get(ctx, key).Bytes(); err == nil {
		if len(v) == 0 {
			return nil // failed recently: not asked again for a while
		}
		model, answer := cachedAnswer(v)
		if in, err := search.ParseInterpretation(string(answer)); err == nil {
			s.metric(ctx, "llm_cached", 1)
			go s.recordInterpretation(q, model, answer)
			return &in
		}
	}
	if !s.allow(ctx, "rl:llm", llmPerMinute, time.Minute) {
		s.metric(ctx, "llm_limited", 1)
		return nil
	}
	// People searching the same sentence at once share one call. The call
	// gets its own deadline: it outlives the request that started it.
	v := s.llmFlight.do(key, func() any {
		c, cancel := context.WithTimeout(context.Background(), llmTimeout)
		defer cancel()
		start := time.Now()
		in, use, model, err := s.Interpreter.Interpret(c, q)
		s.sample(c, "llm", time.Since(start))
		s.metric(c, "llm_calls", 1)
		s.metric(c, "llm_tokens", int64(use.Tokens))
		if err == nil && len(s.Interpreter.Models) > 1 && model != s.Interpreter.Models[0].Model {
			s.metric(c, "llm_fallback", 1) // the first model was down or slow
		}
		if err != nil {
			s.metric(c, "llm_failed", 1)
			s.Log.Warn("llm", "err", err) // the text itself is not logged
			s.Redis.Set(c, key, "", 10*time.Minute)
			return (*search.Interpretation)(nil)
		}
		if b, err := json.Marshal(in); err == nil {
			s.Redis.Set(c, key, append([]byte(model+"\n"), b...), 7*24*time.Hour)
			go s.recordInterpretation(q, model, b)
		}
		return &in
	})
	in, _ := v.(*search.Interpretation)
	return in
}

func (s *Server) hintKey(q string) string {
	return "sq:i:" + hashKey("v"+search.PromptVersion+"\x00"+s.Interpreter.Name()+"\x00"+q)
}

// knownHint: what a model already made of the text for a customer, or nil.
// Never asks a model, and counts nothing.
func (s *Server) knownHint(ctx context.Context, q string, word bool) *search.Interpretation {
	if s.Interpreter == nil || (!word && !search.NeedsInterpretation(q)) {
		return nil
	}
	v, err := s.Redis.Get(ctx, s.hintKey(q)).Bytes()
	if err != nil || len(v) == 0 {
		return nil
	}
	_, answer := cachedAnswer(v)
	in, err := search.ParseInterpretation(string(answer))
	if err != nil {
		return nil
	}
	return &in
}

// cachedAnswer: a cached answer is the model's name, a line break, then the
// answer (JSON has no raw line breaks).
func cachedAnswer(v []byte) (model string, answer []byte) {
	if i := bytes.IndexByte(v, '\n'); i >= 0 {
		return string(v[:i]), v[i+1:]
	}
	return "", v
}

// recordInterpretation keeps what the model made of a text, for the admin
// to turn into a word group or a brand (then no model is needed for it).
// Counted each time it answers a search, cached or not. No person in it.
func (s *Server) recordInterpretation(q, model string, result []byte) {
	if !storableQuery(q) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := s.DB.Exec(ctx, `
		INSERT INTO search_interpretations (query, version, model, result) VALUES ($1, $2, $3, $4::jsonb)
		ON CONFLICT (query) DO UPDATE SET times = search_interpretations.times + 1, last_at = now(),
			version = EXCLUDED.version, model = EXCLUDED.model, result = EXCLUDED.result`,
		// As text: through pgbouncer bytes would go as bytea, which is no JSON.
		q, search.PromptVersion, model, string(result)); err != nil {
		s.Log.Warn("record interpretation", "err", err)
	}
}

// wordy: mostly letters. Signs and digits ("50%", "' OR 1=1 --") have no
// meaning to search for.
func wordy(q string) bool {
	letters, all := 0, 0
	for _, r := range q {
		if unicode.IsSpace(r) {
			continue
		}
		all++
		if unicode.IsLetter(r) || unicode.Is(unicode.Mn, r) {
			letters++
		}
	}
	return letters > 0 && letters*2 >= all
}

// queryVector: the text's meaning, from the embeddings service (cached a
// week). nil when there is no service or it is slow: the search goes on
// without meaning.
func (s *Server) queryVector(ctx context.Context, q string) []float32 {
	if s.Embed == nil || !wordy(q) {
		return nil
	}
	if v := s.knownVector(ctx, q); v != nil {
		return v
	}
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	vecs, err := s.Embed.Embed(c, []string{q})
	if err != nil {
		s.Log.Warn("embed query", "err", err)
		return nil
	}
	b := make([]byte, 4*len(vecs[0]))
	for i, x := range vecs[0] {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(x))
	}
	s.Redis.Set(ctx, s.vectorKey(q), b, 7*24*time.Hour)
	return vecs[0]
}

func (s *Server) vectorKey(q string) string { return "sq:e:" + hashKey(s.Embed.Model+"\x00"+q) }

// knownVector: the meaning if the text was searched this week, or nil.
func (s *Server) knownVector(ctx context.Context, q string) []float32 {
	if s.Embed == nil {
		return nil
	}
	b, err := s.Redis.Get(ctx, s.vectorKey(q)).Bytes()
	if err != nil || len(b) == 0 || len(b)%4 != 0 {
		return nil
	}
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return v
}

// GET /v1/search/suggest?q= — while typing: popular search texts and
// campaign titles that contain what was typed. Empty q: what people search.
func (s *Server) searchSuggest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := cleanQuery(r.URL.Query().Get("q"))
	popular, err := s.popularQueries(ctx)
	if err != nil {
		s.internal(w, "popular searches", err)
		return
	}
	out := struct {
		Queries   []string          `json:"queries"`
		Campaigns []suggestCampaign `json:"campaigns"`
	}{Queries: []string{}, Campaigns: []suggestCampaign{}}
	limit := 8
	if q != "" {
		limit = 4
	}
	for _, p := range popular {
		if len(out.Queries) == limit {
			break
		}
		if q == "" || (strings.Contains(p.Query, q) && p.Query != q) {
			out.Queries = append(out.Queries, p.Query)
		}
	}
	if q != "" {
		snap, err := s.searchSnapshot(ctx)
		if err != nil {
			s.internal(w, "search snapshot", err)
			return
		}
		lang := langOf(r)
		// Letters only (fast while typing), and only campaigns whose title,
		// shop or tags hold what was typed: two letters are inside many
		// descriptions ("นว" in "จำนวน").
		text := q
		if f, ok := snap.Correct(q); ok {
			text = f // a typo: suggest the word it most likely meant first
			out.Queries = append([]string{f}, slices.DeleteFunc(out.Queries, func(x string) bool { return x == f })...)
		}
		res := snap.Search(search.Query{Text: text, Limit: 20})
		for _, h := range res.Hits {
			if len(out.Campaigns) == 5 || !h.Doc.Shows(text) {
				continue
			}
			t, _ := h.Doc.I18n.(docI18n)
			out.Campaigns = append(out.Campaigns, suggestCampaign{h.Doc.ID, t.coupon.title(lang, h.Doc.Title), t.shop.title(lang, h.Doc.Shop)})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

type suggestCampaign struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Shop  string `json:"shop"`
}

// popularQueries: search texts of the last two weeks that found something,
// most searched first; refreshed every minute.
func (s *Server) popularQueries(ctx context.Context) ([]popularQuery, error) {
	s.search.mu.Lock()
	defer s.search.mu.Unlock()
	if s.search.popular != nil && time.Since(s.search.popularAt) < time.Minute {
		return s.search.popular, nil
	}
	rows, err := s.DB.Query(ctx, `
		SELECT query, sum(searches)::int FROM search_stats
		WHERE day > current_date - 14
		GROUP BY query HAVING sum(searches) >= 3 AND sum(zero) * 2 < sum(searches)
		ORDER BY 2 DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (popularQuery, error) {
		var p popularQuery
		return p, r.Scan(&p.Query, &p.Searches)
	})
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []popularQuery{}
	}
	s.search.popular, s.search.popularAt = list, time.Now()
	return list, nil
}

// POST /v1/search/click {q, campaignId} — the person opened a result: that
// campaign comes first for this text next time.
func (s *Server) searchClick(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		Q          string `json:"q"`
		CampaignID string `json:"campaignId"`
		SearchID   string `json:"searchId"`
		Kind       string `json:"kind"` // "click" (default) or "claim": a result opened, or claimed after
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	q := cleanQuery(in.Q)
	if in.Kind == "claim" {
		s.searchClaimed(ctx, sess.UserID, in.SearchID, in.CampaignID, q)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if !uuidRe.MatchString(in.CampaignID) || !storableQuery(q) ||
		!s.allow(ctx, "rl:sclick:"+sess.UserID, 60, 10*time.Minute) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) // statistics only: drop quietly
		return
	}
	// One person counts once per text and campaign a day.
	day := time.Now().In(thaiTime).Format("2006-01-02")
	if ok, err := s.Redis.SetNX(ctx, "sc:"+day+":"+hashKey(q+"\x00"+in.CampaignID+"\x00"+sess.UserID), "1", 26*time.Hour).Result(); err != nil || !ok {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO search_clicks (query, campaign_id, clicks) VALUES ($1, $2, 1)
		ON CONFLICT (query, campaign_id) DO UPDATE SET clicks = search_clicks.clicks + 1, last_at = now()`, q, in.CampaignID)
	batch.Queue(`INSERT INTO search_stats (day, query, clicks) VALUES ($1, $2, 1)
		ON CONFLICT (day, query) DO UPDATE SET clicks = search_stats.clicks + 1`, day, q)
	if uuidRe.MatchString(in.SearchID) {
		batch.Queue(`INSERT INTO search_events (search_id, kind, query, campaign_id) VALUES ($1, 'click', $2, $3)`,
			in.SearchID, q, in.CampaignID)
	}
	if err := s.DB.SendBatch(ctx, batch).Close(); err != nil && !isInvalidInput(err) {
		s.Log.Warn("search click", "err", err) // e.g. a campaign deleted meanwhile
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// searchClaimed records "claimed after this search", once per person,
// search and campaign, and only when the person really holds that claim.
func (s *Server) searchClaimed(ctx context.Context, userID, searchID, campaignID, q string) {
	if !uuidRe.MatchString(searchID) || !uuidRe.MatchString(campaignID) || !storableQuery(q) {
		return
	}
	if ok, err := s.Redis.SetNX(ctx, "sk:"+hashKey(searchID+"\x00"+campaignID+"\x00"+userID), "1", 26*time.Hour).Result(); err != nil || !ok {
		return
	}
	claims, err := s.userClaims(ctx, userID)
	if err != nil || !claims[campaignID] {
		return
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO search_events (search_id, kind, query, campaign_id) VALUES ($1, 'claim', $2, $3)`,
		searchID, q, campaignID); err != nil && !isInvalidInput(err) {
		s.Log.Warn("search claim event", "err", err)
	}
}

// ---------------------------------------------------------------------------
// admin

type synonymGroup struct {
	ID    string   `json:"id"`
	Words []string `json:"words"`
	Kind  string   `json:"kind"` // same | related
}

type searchRefine struct {
	Prev  string `json:"prev"`
	Next  string `json:"next"`
	Times int    `json:"times"`
	Found int    `json:"found"`
}

type searchFunnel struct {
	Searches int `json:"searches"`
	Found    int `json:"found"`   // with at least one match
	Clicked  int `json:"clicked"` // a result opened
	Claimed  int `json:"claimed"` // a result claimed
}

type searchStat struct {
	Query    string `json:"query"`
	Searches int    `json:"searches"`
	Zero     int    `json:"zero"`
	Clicks   int    `json:"clicks"`
}

// GET /v1/admin/search — synonyms, and what people searched in 30 days.
func (s *Server) adminSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := struct {
		Synonyms []synonymGroup `json:"synonyms"`
		Brands   []searchBrand  `json:"brands"`
		Interps  []searchInterp `json:"interpretations"` // what the model read, to turn into dictionary entries
		Top      []searchStat   `json:"top"`
		Zero     []searchStat   `json:"zero"`    // searched, nothing found: add synonyms, tags or campaigns
		Refines  []searchRefine `json:"refines"` // searched X, found nothing, then Y: maybe a synonym
		Funnel   searchFunnel   `json:"funnel"`  // last 30 days
		Health   []searchHealth `json:"health"`  // today, yesterday
		Meaning  bool           `json:"meaning"`
		Typhoon  bool           `json:"typhoon"` // a language model reads long texts (name kept for the console)
		LLM      string         `json:"llm"`     // which: host and model
	}{Meaning: s.Embed != nil, Typhoon: s.Interpreter != nil}
	if s.Interpreter != nil {
		out.LLM = s.Interpreter.Name()
	}
	rows, err := s.DB.Query(ctx, `SELECT id::text, words, kind FROM search_synonyms ORDER BY kind DESC, words[1]`)
	if err != nil {
		s.internal(w, "synonyms", err)
		return
	}
	if out.Synonyms, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (synonymGroup, error) {
		var g synonymGroup
		return g, r.Scan(&g.ID, &g.Words, &g.Kind)
	}); err != nil {
		s.internal(w, "synonyms", err)
		return
	}
	stats := func(where, order string) ([]searchStat, error) {
		rows, err := s.DB.Query(ctx, `
			SELECT query, sum(searches)::int, sum(zero)::int, sum(clicks)::int FROM search_stats
			WHERE day > current_date - 30 GROUP BY query HAVING `+where+` ORDER BY `+order+` LIMIT 50`)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, func(r pgx.CollectableRow) (searchStat, error) {
			var st searchStat
			return st, r.Scan(&st.Query, &st.Searches, &st.Zero, &st.Clicks)
		})
	}
	if out.Top, err = stats("sum(searches) > 0", "2 DESC"); err == nil {
		out.Zero, err = stats("sum(zero) > 0", "3 DESC, 2 DESC")
	}
	if err != nil {
		s.internal(w, "search stats", err)
		return
	}
	for _, l := range []*[]searchStat{&out.Top, &out.Zero} {
		if *l == nil {
			*l = []searchStat{}
		}
	}
	rows, err = s.DB.Query(ctx, `
		SELECT prev, next, times, found FROM search_refines
		WHERE last_at > now() - interval '30 days' AND found > 0
		ORDER BY times DESC, last_at DESC LIMIT 50`)
	if err == nil {
		out.Refines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (searchRefine, error) {
			var x searchRefine
			return x, r.Scan(&x.Prev, &x.Next, &x.Times, &x.Found)
		})
	}
	if err == nil {
		err = s.DB.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE kind = 'search'),
			       count(*) FILTER (WHERE kind = 'search' AND found > 0),
			       count(DISTINCT search_id) FILTER (WHERE kind = 'click'),
			       count(DISTINCT search_id) FILTER (WHERE kind = 'claim')
			FROM search_events WHERE at > now() - interval '30 days'`).
			Scan(&out.Funnel.Searches, &out.Funnel.Found, &out.Funnel.Clicked, &out.Funnel.Claimed)
	}
	if err != nil {
		s.internal(w, "search refines", err)
		return
	}
	if out.Refines == nil {
		out.Refines = []searchRefine{}
	}
	out.Health = s.searchHealth(ctx)
	if out.Brands, err = s.adminBrands(r); err == nil {
		out.Interps, err = s.adminInterpretations(r)
	}
	if err != nil {
		s.internal(w, "search dictionary", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func cleanWords(in []string, maxWords int) ([]string, string) {
	var out []string
	seen := map[string]bool{}
	for _, w := range in {
		w = search.Normalize(w)
		if w == "" || seen[w] {
			continue
		}
		if utf8.RuneCountInString(w) > 30 {
			return nil, "คำยาวได้ไม่เกิน 30 ตัวอักษร"
		}
		seen[w] = true
		out = append(out, w)
	}
	if len(out) > maxWords {
		return nil, "ใส่ได้ไม่เกิน " + strconv.Itoa(maxWords) + " คำ"
	}
	return out, ""
}

// POST /v1/admin/search/synonyms {words}, PATCH .../{id} {words}
func (s *Server) adminSaveSynonyms(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Words []string `json:"words"`
		Kind  string   `json:"kind"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Kind == "" {
		in.Kind = "same"
	}
	words, msg := cleanWords(in.Words, 20)
	switch {
	case msg != "":
	case len(words) < 2:
		msg = "ต้องมีอย่างน้อย 2 คำ"
	case in.Kind != "same" && in.Kind != "related":
		msg = "ประเภทต้องเป็น same หรือ related"
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx := r.Context()
	var other []string
	err := s.DB.QueryRow(ctx, `SELECT words FROM search_synonyms WHERE kind = $1 AND words && $2 AND id::text <> $3 LIMIT 1`,
		in.Kind, words, r.PathValue("id")).Scan(&other)
	if err == nil {
		writeErr(w, http.StatusConflict, "exists", "มีกลุ่มคำที่ใช้คำเดียวกันอยู่แล้ว: "+strings.Join(other, ", ")+" ให้เพิ่มคำในกลุ่มนั้นแทน")
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		s.internal(w, "save synonyms", err)
		return
	}
	var g synonymGroup
	if id := r.PathValue("id"); id != "" {
		err = s.DB.QueryRow(ctx, `UPDATE search_synonyms SET words = $2, kind = $3 WHERE id = $1 RETURNING id::text, words, kind`,
			id, words, in.Kind).Scan(&g.ID, &g.Words, &g.Kind)
	} else {
		err = s.DB.QueryRow(ctx, `INSERT INTO search_synonyms (words, kind) VALUES ($1, $2) RETURNING id::text, words, kind`,
			words, in.Kind).Scan(&g.ID, &g.Words, &g.Kind)
	}
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบกลุ่มคำนี้")
		return
	}
	if err != nil {
		s.internal(w, "save synonyms", err)
		return
	}
	s.search.forget()
	s.auditAs(r, "search_synonyms_save", g.ID, map[string]any{"words": g.Words, "kind": g.Kind})
	writeJSON(w, http.StatusOK, g)
}

// DELETE /v1/admin/search/synonyms/{id}
func (s *Server) adminDeleteSynonyms(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM search_synonyms WHERE id = $1`, id)
	if isInvalidInput(err) || (err == nil && tag.RowsAffected() == 0) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบกลุ่มคำนี้")
		return
	}
	if err != nil {
		s.internal(w, "delete synonyms", err)
		return
	}
	s.search.forget()
	s.auditAs(r, "search_synonyms_delete", id, nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
