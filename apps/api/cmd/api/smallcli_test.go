package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
)

// A stand-in bucket that lists one key a page.
func TestAddSmall(t *testing.T) {
	var pic bytes.Buffer
	if err := jpeg.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 1200, 800)), nil); err != nil {
		t.Fatal(err)
	}
	old := "i/" + strings.Repeat("a", 40) + ".jpg"
	done := "i/" + strings.Repeat("b", 40) + ".jpg"
	files := map[string][]byte{old: pic.Bytes(), done: pic.Bytes(), images.SmallKey(done): {1}}
	puts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/bucket"), "/")
		switch {
		case r.Method == http.MethodPut:
			puts++
			files[key], _ = io.ReadAll(r.Body)
		case r.URL.Query().Get("list-type") == "2":
			var keys []string
			for k := range files {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			at := 0
			fmt.Sscan(r.URL.Query().Get("continuation-token"), &at) //nolint:errcheck
			next := ""
			if at+1 < len(keys) {
				next = fmt.Sprintf("<NextContinuationToken>%d</NextContinuationToken>", at+1)
			}
			fmt.Fprintf(w, `<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Contents><Key>%s</Key></Contents>%s</ListBucketResult>`, keys[at], next)
		default:
			w.Write(files[key]) //nolint:errcheck
		}
	}))
	defer srv.Close()
	store := &images.Store{Endpoint: srv.URL, Bucket: "bucket", PublicURL: srv.URL, AccessKey: "k", SecretKey: "s"}
	for range 2 { // the second run finds nothing to do
		if err := addSmall(context.Background(), store, srv.Client()); err != nil {
			t.Fatal(err)
		}
	}
	if puts != 1 || len(files) != 4 {
		t.Fatalf("puts %d, files %d", puts, len(files))
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(files[images.SmallKey(old)]))
	if err != nil || cfg.Width != images.SmallSide || !bytes.Equal(files[old], pic.Bytes()) {
		t.Fatalf("small copy %+v %v", cfg, err)
	}
}
