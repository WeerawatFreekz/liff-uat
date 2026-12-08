package httpapi

// One shop's coupons for the admin console: are people taking and using
// them, which search words lead to each, which words people search without
// finding the shop, and adding such a word to a coupon (a campaign tag).
//
// Where a word puts a coupon is worked out with the customers' own search,
// without a person and without asking the language model.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/recs"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/search"
)

const (
	maxTags      = 10
	shopWords    = 300             // most searched texts looked at
	wantedWords  = 500             // texts that most often found nothing
	shopWordTime = 4 * time.Second // and no longer than this
	soonDays     = 3               // "expires soon"
)

// place: where a search puts a coupon. Pos counts from 1; 0 = not shown.
type place struct {
	Pos     int  `json:"pos"`
	Related bool `json:"related"` // under "ที่ใกล้เคียง", not among the matches
}

func places(res search.Result) map[string]place {
	out := make(map[string]place, len(res.Hits)+len(res.Related))
	for i, h := range res.Hits {
		out[h.Doc.ID] = place{Pos: i + 1}
	}
	for i, h := range res.Related {
		out[h.Doc.ID] = place{Pos: i + 1, Related: true}
	}
	return out
}

// searchedWord: a text people searched in a period, and what it finds now.
type searchedWord struct {
	word           string
	means          string // what a typo or the wrong keyboard was read as; else word
	searches, zero int
	places         map[string]place
	near           map[string]bool // close in meaning

	was     int       // searches in the period before
	last    time.Time // the last day it was searched
	found   bool      // at least one coupon matches
	brands  []string  // brands asked for that have no coupon here
	related []triedCoupon
}

// searchedWords is the same for every shop, so it is worked out once.
// misses: the texts that most often found nothing, instead of the most searched.
func (s *Server) searchedWords(days int, misses bool, limit int) ([]searchedWord, error) {
	key, order := "searched words", "2"
	if misses {
		key, order = fmt.Sprint("missed words ", days), "3"
	}
	v, err := s.dash.get(key, dashPeriodTTL, func(ctx context.Context) (any, error) {
		snap, err := s.searchSnapshot(ctx)
		if err != nil {
			return nil, err
		}
		// Once is a slip or one person's own matter.
		rows, err := s.DB.Query(ctx, `
			SELECT query, sum(searches) FILTER (WHERE day > d)::int, coalesce(sum(zero) FILTER (WHERE day > d), 0)::int,
			       coalesce(sum(searches) FILTER (WHERE day <= d), 0)::int, max(day) FILTER (WHERE searches > 0)
			FROM search_stats, (SELECT current_date - $1::int AS d) x
			WHERE day > d - $1::int GROUP BY query HAVING sum(searches) FILTER (WHERE day > d) >= 2
			ORDER BY `+order+` DESC, 2 DESC, 1 LIMIT $2`, days, limit)
		if err != nil {
			return nil, err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (searchedWord, error) {
			var w searchedWord
			return w, r.Scan(&w.word, &w.searches, &w.zero, &w.was, &w.last)
		})
		if err != nil {
			return nil, err
		}
		who := s.anyone(ctx)
		start := time.Now()
		for i := range list {
			if time.Since(start) > shopWordTime {
				s.Log.Warn("shop words: out of time", "done", i, "of", len(list))
				list = list[:i]
				break
			}
			res, used, fixed := runSearch(snap, search.Query{Text: list[i].word, Personal: who},
				func(t string, short bool) *search.Interpretation { return s.knownHint(ctx, t, short) },
				func(t string) []float32 { return s.knownVector(ctx, t) })
			list[i].places, list[i].near = places(res), snap.Near(used.Vector)
			list[i].means = cmp.Or(fixed, res.Keyboard, list[i].word)
			list[i].found, list[i].brands = len(res.Hits) > 0, res.Missing
			for _, h := range res.Related[:min(len(res.Related), 3)] {
				list[i].related = append(list[i].related, triedCoupon{h.Doc.ID, h.Doc.Title, h.Doc.Shop})
			}
		}
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]searchedWord), nil
}

// anyone: a customer we know nothing about.
func (s *Server) anyone(ctx context.Context) search.Personal {
	pop, _ := recs.Popularity(ctx, s.Redis, time.Now()) // without it only the order within a tier differs
	return search.Personal{Pop: pop}
}

type couponWord struct {
	Word     string `json:"word"`
	Tag      bool   `json:"tag"` // added to this coupon: can be taken off
	Searches int    `json:"searches"`
	Opened   int    `json:"opened"`
	Claimed  int    `json:"claimed"`
	place           // pos 0: not worked out (searched once or never), or no longer shown
}

type shopCoupon struct {
	ID         string        `json:"id"`
	ShopID     string        `json:"shopId"`
	Shop       string        `json:"shop"`
	Category   string        `json:"category"`
	OpensAt    time.Time     `json:"opensAt"`
	Title      string        `json:"title"`
	ImageURL   string        `json:"imageUrl"`
	Phase      string        `json:"phase"`
	Capacity   int           `json:"capacity"`
	ClosesAt   time.Time     `json:"closesAt"`
	Tags       []string      `json:"tags"`
	Searchable bool          `json:"searchable"` // in the customers' search now
	ShowOnHome bool          `json:"showOnHome"`
	Taken      int           `json:"taken"`
	Used       int           `json:"used"`
	Waiting    int           `json:"waiting"` // taken, can still be used
	Soon       int           `json:"soon"`    // of those, how many expire within soonDays
	Lapsed     int           `json:"lapsed"`  // expired unused
	Words      []*couponWord `json:"words"`
	Series     string        `json:"series"`
	Provinces  []string      `json:"provinces"` // where it can be used; empty = everywhere
	// Coupons per province: taken by customers who live there, and used there.
	// Only where the province is known, so they can add up to less than Taken and Used.
	TakenBy map[string]int `json:"takenBy"`
	UsedIn  map[string]int `json:"usedIn"`
}

type missedWord struct {
	Word       string `json:"word"`
	Searches   int    `json:"searches"`
	Nobody     bool   `json:"nobody"`     // most searches found no coupon of any shop
	CampaignID string `json:"campaignId"` // this shop's coupon closest to it; "" = none is close
}

type shopCouponsOut struct {
	SoonDays int           `json:"soonDays"`
	MaxTags  int           `json:"maxTags"`
	Coupons  []*shopCoupon `json:"coupons"`
	Missed   []missedWord  `json:"missed"` // likely ones first
}

// GET /v1/admin/workspaces/{ws}/coupons?all=1 — all: also drafts and those
// closed longer ago.
func (s *Server) adminShopCoupons(w http.ResponseWriter, r *http.Request) {
	ctx, ws := r.Context(), r.PathValue("ws")
	if !uuidRe.MatchString(ws) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบร้านนี้")
		return
	}
	snap, err := s.searchSnapshot(ctx)
	if err != nil {
		s.internal(w, "search snapshot", err)
		return
	}
	out := shopCouponsOut{SoonDays: soonDays, MaxTags: maxTags}
	if out.Coupons, err = s.loadCoupons(ctx, snap, ws, r.URL.Query().Get("all") == "1"); err != nil {
		s.internal(w, "shop coupons", err)
		return
	}
	words, err := s.searchedWords(30, false, shopWords)
	if err == nil {
		err = s.couponWords(ctx, out.Coupons, words)
	}
	if err != nil {
		s.internal(w, "shop words", err)
		return
	}
	out.Missed = missedWords(out.Coupons, words)
	writeJSON(w, http.StatusOK, out)
}

// GET /v1/admin/coupons — every coupon of every shop, drafts and closed ones
// too. words: only those people opened it from in 30 days, the best three.
func (s *Server) adminAllCoupons(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	snap, err := s.searchSnapshot(ctx)
	if err != nil {
		s.internal(w, "search snapshot", err)
		return
	}
	shops, err := s.listWorkspaces(ctx)
	if err != nil {
		s.internal(w, "list workspaces", err)
		return
	}
	out := struct {
		SoonDays int           `json:"soonDays"`
		Coupons  []*shopCoupon `json:"coupons"`
	}{soonDays, []*shopCoupon{}}
	for _, ws := range shops {
		list, err := s.loadCoupons(ctx, snap, ws.ID, true)
		if err != nil {
			s.internal(w, "all coupons", err)
			return
		}
		for _, c := range list {
			c.Shop, c.ImageURL = ws.Name, "" // pictures can be large, and the table shows none
		}
		out.Coupons = append(out.Coupons, list...)
	}
	if err := s.couponWords(ctx, out.Coupons, nil); err != nil {
		s.internal(w, "coupon words", err)
		return
	}
	for _, c := range out.Coupons {
		c.Words = slices.DeleteFunc(c.Words, func(x *couponWord) bool { return x.Opened == 0 })
		slices.SortStableFunc(c.Words, func(a, b *couponWord) int { return cmp.Or(b.Claimed-a.Claimed, b.Opened-a.Opened) })
		c.Words = c.Words[:min(len(c.Words), 3)]
	}
	writeJSON(w, http.StatusOK, out)
}

// loadCoupons: one shop's coupons and what became of them, without words.
func (s *Server) loadCoupons(ctx context.Context, snap *search.Snapshot, ws string, all bool) (out []*shopCoupon, err error) {
	now := time.Now()
	err = platform.WithWorkspace(ctx, s.DB, ws, func(tx pgx.Tx) error {
		// Closed ones stay a month, and as long as a coupon can still be used.
		rows, err := tx.Query(ctx, `
			SELECT * FROM (
				SELECT c.id::text, c.category, c.title, c.image_url, c.status, c.capacity, c.granted_count, c.opens_at, c.closes_at AS closes,
				       c.tags, c.show_on_home, c.series, c.provinces, n.taken, n.used, n.waiting, n.soon, n.taken - n.used - n.waiting
				FROM campaigns c CROSS JOIN LATERAL (
					SELECT count(*)::int AS taken, count(x.redeemed_at)::int AS used,
					       (count(*) FILTER (WHERE x.redeemed_at IS NULL AND x.ends > now()))::int AS waiting,
					       (count(*) FILTER (WHERE x.redeemed_at IS NULL AND x.ends > now()
					                         AND x.ends <= now() + make_interval(days => $2)))::int AS soon
					FROM (SELECT cl.redeemed_at, `+expiresSQL+` AS ends FROM claims cl
					      WHERE cl.campaign_id = c.id AND cl.workspace_id = $1 AND cl.status = 'granted') x) n
				WHERE c.workspace_id = $1
				  AND ($3 OR c.status <> 'draft' AND (c.closes_at > now() - interval '30 days' OR n.waiting > 0))
			) y ORDER BY closes > now() DESC, abs(extract(epoch FROM closes - now())) LIMIT 200`, ws, soonDays, all)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (*shopCoupon, error) {
			c := &shopCoupon{ShopID: ws, Words: []*couponWord{}, TakenBy: map[string]int{}, UsedIn: map[string]int{}}
			var status string
			var granted int
			err := r.Scan(&c.ID, &c.Category, &c.Title, &c.ImageURL, &status, &c.Capacity, &granted, &c.OpensAt, &c.ClosesAt,
				&c.Tags, &c.ShowOnHome, &c.Series, &c.Provinces, &c.Taken, &c.Used, &c.Waiting, &c.Soon, &c.Lapsed)
			c.Phase = phaseOf(now, c.OpensAt, c.ClosesAt, status, granted >= c.Capacity)
			if status == "draft" {
				c.Phase = "draft"
			}
			c.Searchable = snap.Doc(c.ID) != nil
			return c, err
		})
		if err != nil || len(out) == 0 {
			return err
		}
		by := make(map[string]*shopCoupon, len(out))
		for _, c := range out {
			by[c.ID] = c
		}
		if rows, err = tx.Query(ctx, `
			SELECT cl.campaign_id::text, u.province, cl.used_province, count(*)::int
			FROM claims cl JOIN users u ON u.id = cl.user_id
			WHERE cl.workspace_id = $1 AND cl.status = 'granted' AND (u.province <> '' OR cl.used_province <> '')
			GROUP BY 1, 2, 3`, ws); err != nil {
			return err
		}
		var id, home, used string
		var n int
		_, err = pgx.ForEachRow(rows, []any{&id, &home, &used, &n}, func() error {
			c := by[id]
			if c == nil {
				return nil
			}
			if home != "" {
				c.TakenBy[home] += n
			}
			if used != "" {
				c.UsedIn[used] += n
			}
			return nil
		})
		return err
	})
	if out == nil {
		out = []*shopCoupon{}
	}
	return out, err
}

// couponWords fills in the words of each coupon: those that find it now,
// those people opened it from in 30 days, and those added to it.
func (s *Server) couponWords(ctx context.Context, coupons []*shopCoupon, words []searchedWord) error {
	if len(coupons) == 0 {
		return nil
	}
	by := map[string]map[string]*couponWord{}
	at := func(id, word string) *couponWord {
		if by[id][word] == nil {
			by[id][word] = &couponWord{Word: word}
		}
		return by[id][word]
	}
	ids := make([]string, len(coupons))
	for i, c := range coupons {
		ids[i], by[c.ID] = c.ID, map[string]*couponWord{}
		for _, t := range c.Tags {
			at(c.ID, t).Tag = true
		}
		for _, w := range words {
			p, ok := w.places[c.ID]
			if ok && (!p.Related && w.means == w.word || slices.Contains(c.Tags, w.word)) {
				at(c.ID, w.word).place = p
			}
		}
	}
	rows, err := s.DB.Query(ctx, `
		SELECT campaign_id::text, query, count(DISTINCT search_id) FILTER (WHERE kind = 'click'),
		       count(DISTINCT search_id) FILTER (WHERE kind = 'claim')
		FROM search_events WHERE campaign_id = ANY($1::uuid[]) AND at > now() - interval '30 days' GROUP BY 1, 2`, ids)
	if err != nil {
		return err
	}
	var id, q string
	var opened, claimed int
	if _, err := pgx.ForEachRow(rows, []any{&id, &q, &opened, &claimed}, func() error {
		x := at(id, q)
		x.Opened, x.Claimed = opened, claimed
		return nil
	}); err != nil {
		return err
	}
	var all []string
	for _, m := range by {
		for q := range m {
			all = append(all, q)
		}
	}
	rows, err = s.DB.Query(ctx, `SELECT query, sum(searches)::int FROM search_stats
		WHERE day > current_date - 30 AND query = ANY($1::text[]) GROUP BY 1`, all)
	if err != nil {
		return err
	}
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&q, &n}, func() error {
		for _, m := range by {
			if m[q] != nil {
				m[q].Searches = n
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, c := range coupons {
		var tags int
		for _, x := range by[c.ID] {
			c.Words = append(c.Words, x)
			if x.Tag {
				tags++
			}
		}
		sort.Slice(c.Words, func(i, j int) bool {
			a, b := c.Words[i], c.Words[j]
			switch {
			case a.Tag != b.Tag:
				return a.Tag
			case a.Claimed != b.Claimed:
				return a.Claimed > b.Claimed
			case a.Opened != b.Opened:
				return a.Opened > b.Opened
			case a.Searches != b.Searches:
				return a.Searches > b.Searches
			}
			return a.Word < b.Word
		})
		c.Words = c.Words[:min(len(c.Words), tags+40)]
	}
	return nil
}

// mergeTypos: one entry per word meant, most searched first.
func mergeTypos(typed []searchedWord) []searchedWord {
	var words []searchedWord
	at := map[string]int{}
	for _, w := range typed {
		if i, ok := at[w.means]; ok {
			x := &words[i]
			x.searches += w.searches
			x.zero += w.zero
			x.was += w.was
			if w.last.After(x.last) {
				x.last = w.last
			}
			continue
		}
		at[w.means] = len(words)
		w.word = w.means
		words = append(words, w)
	}
	sort.SliceStable(words, func(i, j int) bool { return words[i].searches > words[j].searches })
	return words
}

type wantedCoupon struct {
	Word     string        `json:"word"`
	Searches int           `json:"searches"`
	Was      int           `json:"was"`     // in the period before
	Last     string        `json:"last"`    // day, "2026-12-07"
	Brands   []string      `json:"brands"`  // the brand asked for, when we know it
	Related  []triedCoupon `json:"related"` // what customers are shown instead
	Next     []string      `json:"next"`    // searched right after
}

// wantedCoupons: what people searched that no shop has a coupon for now.
//
// What a text means is remembered for a week. Without it an older text may
// look unfound though customers did find something, so such a text counts
// only if most of its searches really found nothing.
func wantedCoupons(typed []searchedWord, now time.Time) []wantedCoupon {
	out := []wantedCoupon{}
	week := now.AddDate(0, 0, -6)
	for _, w := range mergeTypos(typed) {
		if !wordy(w.word) || w.found && len(w.brands) == 0 || w.zero*2 <= w.searches && w.last.Before(week) {
			continue
		}
		c := wantedCoupon{Word: w.word, Searches: w.searches, Was: w.was, Last: w.last.Format("2006-01-02"),
			Brands: append([]string{}, w.brands...), Related: append([]triedCoupon{}, w.related...), Next: []string{}}
		out = append(out, c)
	}
	return out
}

// GET /v1/admin/search/wanted?days=30 (7 | 30 | 90)
func (s *Server) adminWanted(w http.ResponseWriter, r *http.Request) {
	days := map[string]int{"7": 7, "90": 90}[r.URL.Query().Get("days")]
	if days == 0 {
		days = 30
	}
	typed, err := s.searchedWords(days, true, wantedWords)
	if err != nil {
		s.internal(w, "wanted coupons", err)
		return
	}
	out := wantedCoupons(typed, time.Now())
	at := map[string]int{}
	words := make([]string, len(out))
	for i, c := range out {
		at[c.Word], words[i] = i, c.Word
	}
	rows, err := s.DB.Query(r.Context(), `SELECT prev, next FROM search_refines
		WHERE prev = ANY($1::text[]) AND times >= 2 AND last_at > now() - make_interval(days => $2) ORDER BY times DESC, next`, words, days)
	if err == nil {
		var prev, next string
		_, err = pgx.ForEachRow(rows, []any{&prev, &next}, func() error {
			if c := &out[at[prev]]; len(c.Next) < 3 {
				c.Next = append(c.Next, next)
			}
			return nil
		})
	}
	if err != nil {
		s.internal(w, "wanted coupons", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// missedWords: searched, but none of the shop's coupons in the search is
// among the matches. Words close to one of them come first. Typos count for
// the word they were read as: the search handles them already.
func missedWords(coupons []*shopCoupon, typed []searchedWord) []missedWord {
	var likely, other []missedWord
	words := mergeTypos(typed)
	live := false
	for _, w := range words {
		if utf8.RuneCountInString(w.word) > 30 || !wordy(w.word) {
			continue // a sentence cannot be a tag
		}
		found, best, bestPos := false, "", 0
		for _, c := range coupons {
			if !c.Searchable {
				continue
			}
			live = true
			p, shown := w.places[c.ID]
			if shown && !p.Related || slices.Contains(c.Tags, w.word) {
				found = true
				break
			}
			switch {
			case shown && (bestPos == 0 || p.Pos < bestPos):
				best, bestPos = c.ID, p.Pos
			case w.near[c.ID] && best == "":
				best = c.ID
			}
		}
		if found {
			continue
		}
		m := missedWord{Word: w.word, Searches: w.searches, Nobody: w.zero*2 > w.searches, CampaignID: best}
		if best != "" {
			likely = append(likely, m)
		} else {
			other = append(other, m)
		}
	}
	if !live {
		return []missedWord{} // nothing to find: every word would be "missed"
	}
	out := append([]missedWord{}, likely[:min(len(likely), 40)]...)
	return append(out, other[:min(len(other), 60)]...)
}

// tagWord: one word as it is kept, or why it cannot be.
func tagWord(raw string) (word, msg string) {
	words, msg := cleanWords([]string{raw}, 1)
	switch {
	case msg != "":
		return "", msg
	case len(words) == 0 || utf8.RuneCountInString(words[0]) < 2 || !storableQuery(words[0]):
		return "", "กรุณาใส่คำที่ลูกค้าจะค้น อย่างน้อย 2 ตัวอักษร"
	}
	return words[0], ""
}

type triedCoupon struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Shop  string `json:"shop"`
}

// GET /v1/admin/workspaces/{ws}/campaigns/{id}/word?q= — where the coupon
// stands for this word now, and where it would with the word added.
func (s *Server) adminTryWord(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), r.PathValue("id")
	word, msg := tagWord(r.URL.Query().Get("q"))
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	snap, err := s.searchSnapshot(ctx)
	if err != nil {
		s.internal(w, "search snapshot", err)
		return
	}
	out := struct {
		Word       string        `json:"word"`
		Searchable bool          `json:"searchable"`
		Before     place         `json:"before"`
		After      place         `json:"after"`
		Top        []triedCoupon `json:"top"` // the first results with the word added
	}{Word: word, Top: []triedCoupon{}}
	if d := snap.Doc(id); d != nil && d.ShopID == r.PathValue("ws") {
		out.Searchable = true
		who := s.anyone(ctx)
		run := func(snap *search.Snapshot) search.Result {
			res, _, _ := runSearch(snap, search.Query{Text: out.Word, Personal: who},
				func(t string, short bool) *search.Interpretation { return s.knownHint(ctx, t, short) },
				func(t string) []float32 { return s.queryVector(ctx, t) })
			return res
		}
		out.Before = places(run(snap))[id]
		tags := d.Tags
		if !slices.Contains(tags, out.Word) {
			tags = append(slices.Clone(tags), out.Word)
		}
		res := run(snap.WithTags(id, tags))
		out.After = places(res)[id]
		for _, h := range res.Hits[:min(len(res.Hits), 5)] {
			out.Top = append(out.Top, triedCoupon{h.Doc.ID, h.Doc.Title, h.Doc.Shop})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

var errTags = errors.New("too many tags")

// POST /v1/admin/workspaces/{ws}/campaigns/{id}/words {word, remove} — one
// word at a time, so two admins working at once lose nothing.
func (s *Server) adminChangeWord(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Word   string `json:"word"`
		Remove bool   `json:"remove"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	word, msg := tagWord(in.Word)
	if in.Remove {
		word, msg = search.Normalize(in.Word), ""
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	ctx, ws, id := r.Context(), r.PathValue("ws"), r.PathValue("id")
	var tags []string
	changed := false
	err := platform.WithWorkspace(ctx, s.DB, ws, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT tags FROM campaigns WHERE id = $1 AND workspace_id = $2 FOR UPDATE`, id, ws).Scan(&tags); err != nil {
			return err
		}
		has := slices.Contains(tags, word)
		if has != in.Remove {
			return nil // already so
		}
		if in.Remove {
			tags = slices.DeleteFunc(tags, func(t string) bool { return t == word })
		} else if tags = append(tags, word); len(tags) > maxTags {
			return errTags
		}
		changed = true
		_, err := tx.Exec(ctx, `UPDATE campaigns SET tags = $3 WHERE id = $1 AND workspace_id = $2`, id, ws, tags)
		return err
	})
	switch {
	case errors.Is(err, errTags):
		writeErr(w, http.StatusConflict, "too_many", "คูปองนี้มีครบ 10 คำแล้ว เอาคำที่ไม่ค่อยมีคนค้นออกก่อน")
		return
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบแคมเปญนี้")
		return
	case err != nil:
		s.internal(w, "change word", err)
		return
	}
	if changed {
		s.search.forget()
		s.dash.forget("searched words")
		s.auditAs(r, "campaign_word", id, map[string]any{"word": word, "remove": in.Remove})
	}
	writeJSON(w, http.StatusOK, map[string][]string{"tags": tags})
}
