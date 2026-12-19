package images

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math"
	"math/rand/v2"
	"testing"

	"golang.org/x/image/draw"
)

func TestRefusesPicturesThatOpenTooLarge(t *testing.T) {
	var b bytes.Buffer
	m := image.NewNRGBA64(image.Rect(0, 0, 6000, 6000)) // under MaxPixels, 288 MB open
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	if _, err := ProcessAvatar(b.Bytes()); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("16-bit PNG: %v", err)
	}
}

func TestMemoryFor(t *testing.T) {
	// A frame header as cameras write it: 3 components, colours at a quarter.
	jpg := func(sof byte, f byte) []byte {
		return []byte{0xff, 0xd8, 0xff, 0xe0, 0, 4, 1, 1, 0xff, sof, 0, 17, 8, 0, 100, 0, 100, 3, 1, f, 0, 2, 0x11, 0, 3, 0x11, 0}
	}
	cfg := image.Config{ColorModel: color.YCbCrModel, Width: 100, Height: 100}
	for name, c := range map[string]struct {
		data []byte
		want int64
	}{
		"4:2:0":              {jpg(0xc0, 0x22), 15000},
		"4:4:4":              {jpg(0xc0, 0x11), 30000},
		"4:2:0, progressive": {jpg(0xc2, 0x22), 75000},
		"cut off":            {jpg(0xc0, 0x22)[:12], 200000},
	} {
		if got := memoryFor(cfg, "jpeg", c.data); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
	cfg = image.Config{ColorModel: color.Palette{color.Black}, Width: 100, Height: 100}
	if got := memoryFor(cfg, "png", make([]byte, 40)); got != 10000 {
		t.Errorf("palette: %d", got)
	}
}

// The result must look like draw.CatmullRom's, which was used before.
func TestShrinkMatchesCatmullRom(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	src := image.NewNRGBA(image.Rect(0, 0, 400, 300))
	for y := range 300 {
		for x := range 400 {
			a := uint8(255)
			if x > 200 && y > 150 {
				a = 128
			}
			src.SetNRGBA(x, y, color.NRGBA{uint8(x / 2), uint8(y/2 + rnd.IntN(60)), uint8(x ^ y), a})
		}
	}
	for _, to := range []image.Point{{160, 120}, {399, 299}, {1, 1}, {97, 31}} {
		want := image.NewNRGBA(image.Rect(0, 0, to.X, to.Y))
		draw.CatmullRom.Scale(want, want.Rect, src, src.Rect, draw.Src, nil)
		got := shrink(src, to.X, to.Y)
		for i := range want.Pix {
			if d := math.Abs(float64(want.Pix[i]) - float64(got.Pix[i])); d > 3 {
				t.Fatalf("%v: byte %d is %d, want %d", to, i, got.Pix[i], want.Pix[i])
			}
		}
	}
}

func TestProcessOffsetAndGIF(t *testing.T) {
	var b bytes.Buffer
	if err := gif.Encode(&b, image.NewGray(image.Rect(0, 0, 2000, 10)), nil); err != nil {
		t.Fatal(err)
	}
	if img, err := Process(b.Bytes()); err != nil || img.Width != MaxSide || img.Height != 8 {
		t.Fatalf("%v %+v", err, img)
	}
}
