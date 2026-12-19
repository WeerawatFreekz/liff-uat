package images

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestShareCard(t *testing.T) {
	blue := color.RGBA{0, 0, 255, 255}
	for _, size := range []image.Point{{640, 640}, {640, 320}, {200, 500}} {
		src := image.NewRGBA(image.Rectangle{Max: size})
		for i := range src.Pix {
			src.Pix[i] = []byte{0, 0, 255, 255}[i%4]
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, src); err != nil {
			t.Fatal(err)
		}
		out, err := ShareCard(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != ShareWidth || b.Dy() != ShareHeight {
			t.Errorf("%v: card is %v", size, b)
		}
		// The picture is in the middle of the hole, the ticket's own colours around it.
		if !near(img.At(316, 324), blue) {
			t.Errorf("%v: no picture in the hole: %v", size, img.At(316, 324))
		}
		if near(img.At(20, 300), blue) || near(img.At(850, 60), blue) {
			t.Errorf("%v: the picture is outside the hole", size)
		}
	}
	if _, err := ShareCard([]byte("<svg/>")); err != ErrNotImage {
		t.Errorf("not a picture: %v", err)
	}
	if out, err := PlainShareCard(); err != nil || len(out) == 0 {
		t.Errorf("plain: %d bytes, %v", len(out), err)
	}
}

func near(c color.Color, want color.RGBA) bool {
	r, g, b, _ := c.RGBA()
	d := func(a uint32, b uint8) int { return max(int(a>>8)-int(b), int(b)-int(a>>8)) }
	return d(r, want.R)+d(g, want.G)+d(b, want.B) < 40
}
