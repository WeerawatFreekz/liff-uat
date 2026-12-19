package httpapi

import (
	"bytes"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
)

func TestShareCard(t *testing.T) {
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 300, 300)), nil); err != nil {
		t.Fatal(err)
	}
	var asked atomic.Int32
	bucket := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.Path != "/i/old.jpg" { // no small copy of this one
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(photo.Bytes())
	}))
	defer bucket.Close()
	s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Images: &images.Store{PublicURL: bucket.URL}}
	plain, _ := images.PlainShareCard()

	card, keep := s.shareCard(bucket.URL + "/i/old.jpg")
	if !keep || len(card) == 0 || bytes.Equal(card, plain) {
		t.Fatalf("no picture in the card: %d bytes, keep %v", len(card), keep)
	}
	n := asked.Load()
	if again, _ := s.shareCard(bucket.URL + "/i/old.jpg"); !bytes.Equal(again, card) || asked.Load() != n {
		t.Error("made twice")
	}
	// A picture that cannot be had now: the plain ticket, to be tried again soon.
	if card, keep = s.shareCard(bucket.URL + "/i/gone.jpg"); keep || !bytes.Equal(card, plain) {
		t.Error("gone: not the plain ticket")
	}
	// Never an address that is not ours.
	n = asked.Load()
	if card, _ = s.shareCard(bucket.URL + "/a/someone.jpg"); !bytes.Equal(card, plain) || asked.Load() != n {
		t.Error("fetched a picture that is not a coupon's")
	}
	// Uploads switched off.
	if card, _ = (&Server{Log: s.Log}).shareCard("https://example.com/x.jpg"); !bytes.Equal(card, plain) {
		t.Error("no store: not the plain ticket")
	}
}
