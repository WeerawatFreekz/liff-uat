package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLinePictureURL(t *testing.T) {
	for _, c := range []struct {
		url string
		ok  bool
	}{
		{"https://profile.line-scdn.net/0hAbc", true},
		{"https://obs.line-scdn.net/abc", true},
		{"http://profile.line-scdn.net/0hAbc", false},
		{"https://profile.line-scdn.net.evil.com/x", false},
		{"https://evil.com/line-scdn.net", false},
		{"https://user@profile.line-scdn.net/x", false},
		{"https://profile.line-scdn.net:8443/x", false},
		{"https://10.0.0.1/x", false},
		{"", false},
	} {
		if got := linePictureURL(c.url); got != c.ok {
			t.Errorf("%q: %v, want %v", c.url, got, c.ok)
		}
	}
}

func TestFetchLinePicture(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 800, 600))); err != nil {
		t.Fatal(err)
	}
	pic := buf.Bytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write(pic)
		case "/away":
			http.Redirect(w, r, "/ok", http.StatusFound)
		default:
			w.Write([]byte("not a picture"))
		}
	}))
	defer srv.Close()
	s := &Server{}

	img, err := s.fetchLinePicture(context.Background(), srv.URL+"/ok")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(img.Key, "a/") || img.Width > 512 || img.Height > 512 {
		t.Errorf("got key %q, %dx%d", img.Key, img.Width, img.Height)
	}
	if _, err := s.fetchLinePicture(context.Background(), srv.URL+"/away"); err == nil {
		t.Error("a redirect was followed")
	}
	if _, err := s.fetchLinePicture(context.Background(), srv.URL+"/text"); err == nil {
		t.Error("not a picture was accepted")
	}
}
