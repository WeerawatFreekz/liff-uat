package images

// The picture of a shared coupon: the coupon's own picture in our ticket, the
// same everywhere a link is sent. The ticket is drawn beforehand
// (apps/site/share/coupon.html) with a hole where the picture shows through,
// so no text is set here.

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

const (
	ShareWidth  = 1200 // what link previews ask for
	ShareHeight = 630

	// The hole in frame.png, before it is turned around the middle, and a
	// little wider so no edge shows.
	holeX, holeY, holeSide = 97.0, 86.0, 457.0
	holeTurn               = -2 * math.Pi / 180
)

var (
	//go:embed share/frame.png
	shareFrame []byte
	//go:embed share/plain.png
	sharePlain []byte

	decodedFrame = sync.OnceValues(func() (image.Image, error) { return png.Decode(bytes.NewReader(shareFrame)) })
	plainCard    = sync.OnceValues(func() ([]byte, error) {
		img, err := png.Decode(bytes.NewReader(sharePlain))
		if err != nil {
			return nil, err
		}
		return encodeCard(img)
	})
)

// PlainShareCard is for a coupon without a picture.
func PlainShareCard() ([]byte, error) { return plainCard() }

// ShareCard puts a coupon's picture, whole, in the ticket. JPEG.
func ShareCard(photo []byte) ([]byte, error) {
	frame, err := decodedFrame()
	if err != nil {
		return nil, err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(photo))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrNotImage
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels || memoryFor(cfg, format, photo) > MaxMemory {
		return nil, ErrTooLarge
	}
	one <- struct{}{}
	defer func() { <-one }()
	src, _, err := image.Decode(bytes.NewReader(photo))
	if err != nil {
		return nil, ErrNotImage
	}

	card := image.NewRGBA(image.Rect(0, 0, ShareWidth, ShareHeight))
	draw.Draw(card, card.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	b := src.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	k := holeSide / max(w, h)
	x, y := holeX+(holeSide-k*w)/2, holeY+(holeSide-k*h)/2 // the middle of the hole
	sin, cos := math.Sincos(holeTurn)
	const cx, cy = ShareWidth / 2, ShareHeight / 2
	// Scaled and moved into the hole, then turned around the middle of the card.
	dx, dy := x-k*float64(b.Min.X)-cx, y-k*float64(b.Min.Y)-cy
	m := f64.Aff3{
		k * cos, -k * sin, cos*dx - sin*dy + cx,
		k * sin, k * cos, sin*dx + cos*dy + cy,
	}
	draw.CatmullRom.Transform(card, m, src, b, draw.Over, nil)
	draw.Draw(card, card.Rect, frame, frame.Bounds().Min, draw.Over)
	return encodeCard(card)
}

func encodeCard(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 86}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
