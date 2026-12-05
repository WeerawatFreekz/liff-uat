package search

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func modelServer(t *testing.T, status int, calls *atomic.Int32, delay time.Duration) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if status != http.StatusOK {
			http.Error(w, "no", status)
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"keywords\":[\"กาแฟ\"]}"}}],"usage":{"total_tokens":10}}`)) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestChainFallsBackAndRests(t *testing.T) {
	var first, second atomic.Int32
	down := modelServer(t, http.StatusServiceUnavailable, &first, 0)
	up := modelServer(t, http.StatusOK, &second, 0)
	c := NewChain(
		&Interpreter{URL: down.URL, Model: "local", Client: down.Client()},
		&Interpreter{URL: up.URL, Model: "gpt-5-nano", Client: up.Client()},
	)
	var failed []string
	c.OnFail = func(model string, err error) { failed = append(failed, model) }
	if c.Name() != "local → gpt-5-nano" {
		t.Errorf("name %q", c.Name())
	}
	in, _, model, err := c.Interpret(context.Background(), "อยากกินกาแฟ")
	if err != nil || model != "gpt-5-nano" || in.Keywords[0] != "กาแฟ" {
		t.Fatalf("model %q in %+v err %v", model, in, err)
	}
	// The first is resting: the next search goes straight to the second.
	if _, _, model, _ = c.Interpret(context.Background(), "อยากกินกาแฟ"); model != "gpt-5-nano" || first.Load() != 1 || second.Load() != 2 {
		t.Errorf("model %q, first asked %d, second %d", model, first.Load(), second.Load())
	}
	if len(failed) != 1 || failed[0] != "local" {
		t.Errorf("failures heard: %v", failed)
	}
}

func TestChainSlowFirstLeavesTime(t *testing.T) {
	var first, second atomic.Int32
	slow := modelServer(t, http.StatusOK, &first, 3*time.Second)
	up := modelServer(t, http.StatusOK, &second, 0)
	c := NewChain(
		&Interpreter{URL: slow.URL, Model: "slow", Client: slow.Client()},
		&Interpreter{URL: up.URL, Model: "fast", Client: up.Client()},
	)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, _, model, err := c.Interpret(ctx, "อยากกินกาแฟ"); err != nil || model != "fast" {
		t.Fatalf("model %q err %v", model, err)
	}
}

func TestChainAllDown(t *testing.T) {
	var n atomic.Int32
	down := modelServer(t, http.StatusTooManyRequests, &n, 0)
	c := NewChain(&Interpreter{URL: down.URL, Model: "a", Client: down.Client()})
	for range 2 { // resting, but the only one: still asked
		if _, _, _, err := c.Interpret(context.Background(), "x"); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("err %v", err)
		}
	}
	if n.Load() != 2 {
		t.Errorf("asked %d times", n.Load())
	}
	if NewChain() != nil || NewChain(nil) != nil {
		t.Error("an empty chain is not nil")
	}
}

func TestReasoningRequest(t *testing.T) {
	for _, c := range []struct {
		model, effort string
		reasoning     bool
		sent          any
	}{
		{"typhoon-v2.5-30b-a3b-instruct", "", false, nil},
		{"gpt-5-nano", "", true, "minimal"},
		{"gpt-5-nano", "low", true, "low"},
		{"gpt-5-nano", "default", true, nil},
		{"gpt-4.1-nano", "", false, nil},
	} {
		req := (&Interpreter{Model: c.model, Effort: c.effort}).request("x")
		b, _ := json.Marshal(req)
		var m map[string]any
		json.Unmarshal(b, &m) //nolint:errcheck
		_, temp := m["temperature"]
		_, maxOld := m["max_tokens"]
		_, maxNew := m["max_completion_tokens"]
		if Reasoning(c.model) != c.reasoning || temp == c.reasoning || maxOld == c.reasoning || maxNew != c.reasoning || m["reasoning_effort"] != c.sent {
			t.Errorf("%s/%s: %s", c.model, c.effort, b)
		}
	}
}
