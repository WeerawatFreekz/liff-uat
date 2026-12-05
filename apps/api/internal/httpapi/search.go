package httpapi

// Campaign search in LIFF (migration 0009). The search runs in memory over a
// snapshot of the live campaigns (package search); Postgres holds the
// synonyms, tags, embeddings and the totals the admin console reports.

import (
	"context"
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
	typhoonPerMinute = 150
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

func (s *Server) searchSnapshot(ctx context.Context) (*search.Snapshot, error) {
	s.search.mu.Lock()
	defer s.search.mu.Unlock()
	if s.search.snap != nil && time.Since(s.search.at) < searchTTL {
		return s.search.snap, nil
	}
	// Same campaigns as the Homepage: live, listed, seats left.
	rows, err := s.DB.Query(ctx, `
		SELECT c.id::text, c.title, c.description, c.image_url, w.name, c.workspace_id::text, c.category, c.tags,
		       c.capacity, c.granted_count, c.opens_at, c.closes_at, c.embedding
		FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id
		WHERE`+cardLive+` AND c.show_on_home AND c.granted_count < c.capacity
		ORDER BY c.closes_at LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	docs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*search.Doc, error) {
		d := &search.Doc{}
		var granted int
		err := r.Scan(&d.ID, &d.Title, &d.Description, &d.ImageURL, &d.Shop, &d.ShopID, &d.Category, &d.Tags,
			&d.Capacity, &granted, &d.OpensAt, &d.ClosesAt, &d.Embedding)
		d.Remaining = max(d.Capacity-granted, 0)
		return d, err
	})
	if err != nil {
		return nil, err
	}
	rows, err = s.DB.Query(ctx, `SELECT words FROM search_synonyms`)
	if err != nil {
		return nil, err
	}
	syn, err := pgx.CollectRows(rows, pgx.RowTo[[]string])
	if err != nil {
		return nil, err
	}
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
	s.search.snap, s.search.at = search.NewSnapshot(docs, syn, clicks), time.Now()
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
	Query    string     `json:"query"`
	Keyboard string     `json:"keyboard,omitempty"` // "ค้นหาเป็น: นวด" (typed with the keyboard on English)
	Words    []string   `json:"words"`              // also searched for
	Category string     `json:"category,omitempty"` // a category Typhoon read from the text
	Items    []homeCard `json:"items"`
	Fallback bool       `json:"fallback"` // nothing found: these are popular campaigns instead
}

// GET /v1/search?q=&category=&phase=
func (s *Server) searchCampaigns(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	if !s.allow(ctx, "rl:search:"+sess.UserID, 150, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ค้นหาบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	q := cleanQuery(r.URL.Query().Get("q"))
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

	// A short text that finds nothing as typed and looks like a slip of
	// the finger ("กาปฟ") is searched as the word it most likely meant.
	text, fixed := q, ""
	if f, ok := snap.Correct(q); ok {
		text, fixed = f, f
	}
	query := search.Query{Text: text, Category: category, Phase: phase, Personal: personal}
	if q != "" {
		query.Hint = s.interpret(ctx, text)
		query.Vector = s.queryVector(ctx, text)
	}
	res := snap.Search(query)
	if res.Keyboard == "" {
		res.Keyboard = fixed // shown as "ค้นหาเป็น …"
	}
	out := searchOut{Query: q, Keyboard: res.Keyboard, Words: res.Words, Items: []homeCard{}}
	if out.Words == nil {
		out.Words = []string{}
	}
	if query.Hint != nil {
		out.Category = query.Hint.Category
	}
	if len(res.Hits) == 0 && q != "" {
		out.Fallback = true
		res = snap.Search(search.Query{Phase: "open", Personal: personal, Limit: 10})
	}
	now := time.Now()
	for _, h := range res.Hits {
		d := h.Doc
		c := homeCard{ID: d.ID, Title: d.Title, ImageURL: d.ImageURL, ShopName: d.Shop, Capacity: d.Capacity,
			Remaining: d.Remaining, OpensAt: d.OpensAt, ClosesAt: d.ClosesAt, Category: d.Category,
			Claimed: personal.Claimed[d.ID]}
		c.Phase = phaseOf(now, c.OpensAt, c.ClosesAt, "open", c.Remaining == 0)
		out.Items = append(out.Items, c)
	}
	if storableQuery(q) {
		found := !out.Fallback
		go s.countSearch(q, found)
	}
	writeJSON(w, http.StatusOK, out)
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

// interpret asks Typhoon what a long text is after; the answer is kept a
// week, so the same sentence costs one call. nil when not needed or not
// available (then the text is searched as typed).
func (s *Server) interpret(ctx context.Context, q string) *search.Interpretation {
	if s.Interpreter == nil || !search.NeedsInterpretation(q) {
		return nil
	}
	key := "sq:i:" + hashKey(s.Interpreter.Model+"\x00"+q)
	if v, err := s.Redis.Get(ctx, key).Bytes(); err == nil {
		if len(v) == 0 {
			return nil // failed recently: not asked again for a while
		}
		if in, err := search.ParseInterpretation(string(v)); err == nil {
			return &in
		}
	}
	if !s.allow(ctx, "rl:typhoon", typhoonPerMinute, time.Minute) {
		return nil
	}
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	in, err := s.Interpreter.Interpret(c, q)
	if err != nil {
		s.Log.Warn("typhoon", "err", err) // the text itself is not logged
		s.Redis.Set(ctx, key, "", 10*time.Minute)
		return nil
	}
	if b, err := json.Marshal(in); err == nil {
		s.Redis.Set(ctx, key, b, 7*24*time.Hour)
	}
	return &in
}

// queryVector: the text's meaning, from the embeddings service (cached a
// week). nil when there is no service or it is slow: the search goes on
// without meaning.
func (s *Server) queryVector(ctx context.Context, q string) []float32 {
	if s.Embed == nil {
		return nil
	}
	key := "sq:e:" + hashKey(s.Embed.Model+"\x00"+q)
	if b, err := s.Redis.Get(ctx, key).Bytes(); err == nil && len(b) > 0 && len(b)%4 == 0 {
		v := make([]float32, len(b)/4)
		for i := range v {
			v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
		}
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
	s.Redis.Set(ctx, key, b, 7*24*time.Hour)
	return vecs[0]
}

func (s *Server) countSearch(q string, found bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	zero := 0
	if !found {
		zero = 1
	}
	if _, err := s.DB.Exec(ctx, `
		INSERT INTO search_stats (day, query, searches, zero) VALUES ($1, $2, 1, $3)
		ON CONFLICT (day, query) DO UPDATE SET searches = search_stats.searches + 1, zero = search_stats.zero + $3`,
		time.Now().In(thaiTime).Format("2006-01-02"), q, zero); err != nil {
		s.Log.Warn("search stats", "err", err)
	}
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
			out.Campaigns = append(out.Campaigns, suggestCampaign{h.Doc.ID, h.Doc.Title, h.Doc.Shop})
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
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	q := cleanQuery(in.Q)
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
	if err := s.DB.SendBatch(ctx, batch).Close(); err != nil && !isInvalidInput(err) {
		s.Log.Warn("search click", "err", err) // e.g. a campaign deleted meanwhile
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// admin

type synonymGroup struct {
	ID    string   `json:"id"`
	Words []string `json:"words"`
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
		Top      []searchStat   `json:"top"`
		Zero     []searchStat   `json:"zero"` // searched, nothing found: add synonyms, tags or campaigns
		Meaning  bool           `json:"meaning"`
		Typhoon  bool           `json:"typhoon"`
	}{Meaning: s.Embed != nil, Typhoon: s.Interpreter != nil}
	rows, err := s.DB.Query(ctx, `SELECT id::text, words FROM search_synonyms ORDER BY words[1]`)
	if err != nil {
		s.internal(w, "synonyms", err)
		return
	}
	if out.Synonyms, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (synonymGroup, error) {
		var g synonymGroup
		return g, r.Scan(&g.ID, &g.Words)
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
	}
	if !readJSON(w, r, &in) {
		return
	}
	words, msg := cleanWords(in.Words, 20)
	if msg == "" && len(words) < 2 {
		msg = "ต้องมีอย่างน้อย 2 คำที่ความหมายเหมือนกัน"
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx := r.Context()
	var g synonymGroup
	var err error
	if id := r.PathValue("id"); id != "" {
		err = s.DB.QueryRow(ctx, `UPDATE search_synonyms SET words = $2 WHERE id = $1 RETURNING id::text, words`,
			id, words).Scan(&g.ID, &g.Words)
	} else {
		err = s.DB.QueryRow(ctx, `INSERT INTO search_synonyms (words) VALUES ($1) RETURNING id::text, words`,
			words).Scan(&g.ID, &g.Words)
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
	s.auditAs(r, "search_synonyms_save", g.ID, map[string]any{"words": g.Words})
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
