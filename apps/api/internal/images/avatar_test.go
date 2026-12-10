package images

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProcessAvatar(t *testing.T) {
	img, err := ProcessAvatar(encodeJPEG(t, 3000, 2000))
	if err != nil {
		t.Fatal(err)
	}
	if img.Width != AvatarSide || img.Height != 341 || !strings.HasPrefix(img.Key, AvatarPrefix) {
		t.Fatalf("%dx%d %s", img.Width, img.Height, img.Key)
	}
	s := &Store{PublicURL: "https://img.example.com"}
	if !s.OwnsAvatar(s.URL(img.Key)) || s.OwnsAvatar("https://img.example.com/i/x.jpg") || (*Store)(nil).OwnsAvatar(s.URL(img.Key)) {
		t.Fatal("OwnsAvatar")
	}
}

func TestDelete(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path
		if !strings.Contains(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=ak/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/gone.jpg") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	s := &Store{Endpoint: srv.URL, Bucket: "b", AccessKey: "ak", SecretKey: "sk"}
	if err := s.Delete(context.Background(), "a/x.jpg"); err != nil || got != "DELETE /b/a/x.jpg" {
		t.Fatal(err, got)
	}
	if err := s.Delete(context.Background(), "a/gone.jpg"); err != nil {
		t.Fatal("missing key is fine:", err)
	}
}
