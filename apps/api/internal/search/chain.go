package search

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

// ErrUnavailable: the model could not be reached or refused (down, slow,
// out of credit, rate limited). The chain then rests it a while.
var ErrUnavailable = errors.New("llm: unavailable")

// Chain asks language models in order: the first that answers wins. One
// that is unavailable is skipped for a minute, so people do not each wait
// for it; the next in line answers meanwhile. Any mix works: a model on
// our own machines first and a hosted API behind it, or two APIs.
type Chain struct {
	Models []*Interpreter
	Rest   time.Duration // how long a failed model is skipped; 0 = a minute
	// OnFail hears of each model that did not answer, even when the next
	// did (for the log: why the backup answered). Never the text.
	OnFail func(model string, err error)

	mu   sync.Mutex
	down map[int]time.Time
}

// NewChain: nil when there is no model (search goes on without one).
func NewChain(models ...*Interpreter) *Chain {
	var c Chain
	for _, m := range models {
		if m != nil {
			c.Models = append(c.Models, m)
		}
	}
	if len(c.Models) == 0 {
		return nil
	}
	return &c
}

// Name: the models in order, for the console and the cache key (answers
// are kept whichever model in the chain gave them).
func (c *Chain) Name() string {
	var names []string
	for _, m := range c.Models {
		names = append(names, m.Model)
	}
	return strings.Join(names, " → ")
}

func (c *Chain) resting(i int, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return now.Before(c.down[i])
}

// Resting: the models skipped now because they did not answer.
func (c *Chain) Resting() []string {
	now := time.Now()
	var out []string
	for i, m := range c.Models {
		if c.resting(i, now) {
			out = append(out, m.Model)
		}
	}
	return out
}

func (c *Chain) rest(i int, now time.Time) {
	d := c.Rest
	if d == 0 {
		d = time.Minute
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down == nil {
		c.down = map[int]time.Time{}
	}
	c.down[i] = now.Add(d)
}

// Interpret asks the first model that is not resting (all resting: all of
// them, in order). A model that is not the last gets 70% of the time left,
// so the next can still answer. It reports which model answered and how
// many it tried.
func (c *Chain) Interpret(ctx context.Context, text string) (Interpretation, Usage, string, error) {
	now := time.Now()
	var order []int
	for i := range c.Models {
		if !c.resting(i, now) {
			order = append(order, i)
		}
	}
	if len(order) == 0 {
		for i := range c.Models {
			order = append(order, i)
		}
	}
	var total Usage
	var last error
	for n, i := range order {
		m := c.Models[i]
		try := ctx
		cancel := func() {}
		if n < len(order)-1 {
			if dl, ok := ctx.Deadline(); ok {
				try, cancel = context.WithDeadline(ctx, time.Now().Add(time.Until(dl)*7/10))
			}
		}
		in, use, err := m.Interpret(try, text)
		cancel()
		total.Tokens += use.Tokens
		if err == nil {
			return in, total, m.Model, nil
		}
		last = err
		if c.OnFail != nil {
			c.OnFail(m.Model, err)
		}
		if errors.Is(err, ErrUnavailable) {
			c.rest(i, time.Now())
		}
		if ctx.Err() != nil {
			break
		}
	}
	return Interpretation{}, total, "", last
}
