// Package reqid gives every request and job a short reference code.
//
// The same code appears in the System log, the Activity log and, on an
// error screen, as "รหัสอ้างอิง", so one code leads to everything that
// happened for that press.
package reqid

import (
	"context"
	"crypto/rand"
	"log/slog"
	"strings"
)

// No 0/O or 1/I/L: people read these codes out over the phone.
const alphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

type key struct{}

// New returns a code such as "R-7F3K2Q9M".
func New() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return "R-" + string(b)
}

// Valid reports whether s looks like a code made by New, so a value carried
// through a queue cannot smuggle anything else into the logs.
func Valid(s string) bool {
	if len(s) != 10 || !strings.HasPrefix(s, "R-") {
		return false
	}
	for _, c := range s[2:] {
		if !strings.ContainsRune(alphabet, c) {
			return false
		}
	}
	return true
}

// With returns ctx carrying id.
func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, key{}, id)
}

// From returns the code in ctx, or "".
func From(ctx context.Context) string {
	id, _ := ctx.Value(key{}).(string)
	return id
}

// Handler adds request_id to every record logged with a context that carries one.
type Handler struct{ slog.Handler }

func (h Handler) Handle(ctx context.Context, r slog.Record) error {
	if id := From(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h Handler) WithAttrs(as []slog.Attr) slog.Handler { return Handler{h.Handler.WithAttrs(as)} }
func (h Handler) WithGroup(n string) slog.Handler       { return Handler{h.Handler.WithGroup(n)} }
