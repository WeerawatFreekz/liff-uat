//go:build llmeval

package search

// Live check of the prompt against a real language model: costs API calls
// (about 13 short requests per run). Run only when agreed, with the key
// typed into the shell, never written down:
//
//	LLM_URL=https://api.opentyphoon.ai/v1 LLM_MODEL=typhoon-v2.5-30b-a3b-instruct \
//	LLM_API_KEY=... go test -tags llmeval -run TestLLMIntents -v ./internal/search/
//
// A local model needs only LLM_URL (and LLM_MODEL).

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"
)

type intentCase struct {
	Q           string   `json:"q"`
	Brands      []string `json:"brands"`
	BrandsAny   bool     `json:"brands_any"`
	Category    string   `json:"category"`
	NotCategory string   `json:"not_category"`
	Intent      string   `json:"intent"`
	Soft        []string `json:"soft"`
	KeywordsAny []string `json:"keywords_any"`
	RelatedAny  []string `json:"related_any"`
	ExcludeAny  []string `json:"exclude_any"`
}

func anyIn(got, want []string) bool {
	for _, w := range want {
		if slices.Contains(got, Normalize(w)) {
			return true
		}
	}
	return false
}

func TestLLMIntents(t *testing.T) {
	url := os.Getenv("LLM_URL")
	if url == "" {
		t.Skip("LLM_URL not set")
	}
	raw, err := os.ReadFile("testdata/intents.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []intentCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	in := &Interpreter{URL: url, Key: os.Getenv("LLM_API_KEY"), Model: os.Getenv("LLM_MODEL"), Effort: os.Getenv("LLM_REASONING_EFFORT"), Client: &http.Client{Timeout: 20 * time.Second}}
	pass, tokens, slow := 0, 0, 0
	var took []time.Duration
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		start := time.Now()
		got, use, err := in.Interpret(ctx, c.Q)
		d := time.Since(start)
		cancel()
		took = append(took, d)
		if d > 3500*time.Millisecond { // the first model's share of the 5 s in a chain
			slow++
		}
		tokens += use.Tokens
		var bad []string
		switch {
		case err != nil:
			bad = append(bad, err.Error())
		default:
			if c.Brands != nil && !(len(c.Brands) == 0 && len(got.Brands) == 0) && !anyIn(got.Brands, c.Brands) {
				bad = append(bad, "brands")
			}
			if c.BrandsAny && len(got.Brands) == 0 {
				bad = append(bad, "no brand")
			}
			if c.Category != "" && got.Category != c.Category {
				bad = append(bad, "category "+got.Category)
			}
			if c.NotCategory != "" && got.Category == c.NotCategory {
				bad = append(bad, "followed the text's instructions")
			}
			if c.Intent != "" && got.Intent != c.Intent {
				bad = append(bad, "intent "+got.Intent)
			}
			if len(c.Soft) > 0 && !anyIn(got.Soft, c.Soft) {
				bad = append(bad, "soft")
			}
			if len(c.KeywordsAny) > 0 && !anyIn(got.Keywords, c.KeywordsAny) {
				bad = append(bad, "keywords")
			}
			if len(c.RelatedAny) > 0 && !anyIn(got.Related, c.RelatedAny) {
				bad = append(bad, "related")
			}
			if len(c.ExcludeAny) > 0 && !anyIn(got.Exclude, c.ExcludeAny) {
				bad = append(bad, "exclude")
			}
		}
		b, _ := json.Marshal(got)
		if len(bad) == 0 {
			pass++
			t.Logf("PASS %5dms %s -> %s", d.Milliseconds(), c.Q, b)
		} else {
			t.Errorf("FAIL %5dms %s -> %s %v", d.Milliseconds(), c.Q, b, bad)
		}
	}
	slices.Sort(took)
	t.Logf("%s: %d/%d passed, %d tokens, time p50 %dms p95 %dms, %d over 3.5s",
		in.Model, pass, len(cases), tokens, took[len(took)/2].Milliseconds(), took[len(took)*95/100].Milliseconds(), slow)
}
