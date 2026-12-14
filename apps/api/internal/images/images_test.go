package images

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func encodeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += 7 {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{200, 30, 30, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestProcessShrinksAndStripsMetadata(t *testing.T) {
	src := encodeJPEG(t, 4000, 2250)
	// Put an EXIF block (with a fake GPS marker) right after the JPEG start.
	exif := append([]byte{0xFF, 0xE1, 0x00, 0x16}, []byte("Exif\x00\x00GPS-SECRET-1234")...)
	src = append(append(append([]byte{}, src[:2]...), exif...), src[2:]...)

	img, err := Process(src)
	if err != nil {
		t.Fatal(err)
	}
	if img.Width != MaxSide || img.Height != 900 {
		t.Fatalf("size %dx%d, want %dx900", img.Width, img.Height, MaxSide)
	}
	if img.ContentType != "image/jpeg" || !strings.HasSuffix(img.Key, ".jpg") || !strings.HasPrefix(img.Key, "i/") {
		t.Fatalf("type %q key %q", img.ContentType, img.Key)
	}
	if bytes.Contains(img.Data, []byte("GPS-SECRET")) || bytes.Contains(img.Data, []byte("Exif")) {
		t.Fatal("metadata survived")
	}
	again, _ := Process(src)
	if again.Key != img.Key {
		t.Fatal("same picture should give the same key")
	}
}

func TestProcessKeepsTransparencyAsPNG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 300, 200)) // fully transparent
	src.Set(10, 10, color.NRGBA{0, 0, 255, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	img, err := Process(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if img.ContentType != "image/png" || img.Width != 300 || img.Height != 200 {
		t.Fatalf("got %s %dx%d", img.ContentType, img.Width, img.Height)
	}
}

func TestProcessRefuses(t *testing.T) {
	cases := map[string][]byte{
		"html":     []byte("<html><script>alert(1)</script></html>"),
		"svg":      []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		"empty":    {},
		"too long": make([]byte, MaxBytes+1),
	}
	for name, data := range cases {
		if _, err := Process(data); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A PNG header claiming 50000 x 50000 pixels is refused before decoding.
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1))) //nolint:errcheck
	hdr := b.Bytes()
	hdr[16], hdr[17], hdr[18], hdr[19] = 0, 0, 0xC3, 0x50 // width 50000
	hdr[20], hdr[21], hdr[22], hdr[23] = 0, 0, 0xC3, 0x50 // height 50000
	binary.BigEndian.PutUint32(hdr[29:33], crc32.ChecksumIEEE(hdr[12:29]))
	if _, err := Process(hdr); !errors.Is(err, ErrTooLarge) {
		t.Errorf("pixel bomb: %v", err)
	}
}

func TestOwns(t *testing.T) {
	s := &Store{PublicURL: "https://img.example.com/"}
	if !s.Owns("https://img.example.com/i/abc.jpg") || s.Owns("https://img.example.com.evil.net/i/a.jpg") ||
		s.Owns("https://other.com/i/a.jpg") || (*Store)(nil).Owns("https://img.example.com/i/a.jpg") {
		t.Fatal("Owns")
	}
	if s.URL("i/x.jpg") != "https://img.example.com/i/x.jpg" {
		t.Fatal(s.URL("i/x.jpg"))
	}
}

func TestSmallCopy(t *testing.T) {
	img, err := Process(encodeJPEG(t, 2000, 1000))
	if err != nil {
		t.Fatal(err)
	}
	s := img.Small
	if s == nil || s.Width != SmallSide || s.Height != 320 || s.Key != SmallKey(img.Key) || !strings.HasSuffix(s.Key, "-640.jpg") {
		t.Fatalf("small copy: %+v", s)
	}
	// A picture that is small already has one too: the app counts on the address.
	img, err = Process(encodeJPEG(t, 300, 300))
	if err != nil || img.Small == nil || img.Small.Width != 300 {
		t.Fatalf("small picture: %v %+v", err, img.Small)
	}
	if a, err := ProcessAvatar(encodeJPEG(t, 900, 900)); err != nil || a.Small != nil {
		t.Fatalf("avatar: %v %+v", err, a.Small)
	}
}

func TestProcessFillsSpecks(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 200, 200))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	src.SetNRGBA(0, 0, color.NRGBA{0, 0, 0, 0})
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	img, err := Process(b.Bytes())
	if err != nil || img.ContentType != "image/jpeg" {
		t.Fatalf("%v %s", err, img.ContentType)
	}
}
