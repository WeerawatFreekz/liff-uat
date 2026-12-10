// Package images turns an uploaded picture into a clean, web-sized file and
// stores it in Cloudflare R2 (S3 API), served through our own domain.
//
// Every upload is decoded and encoded again: what comes out holds only
// pixels (no EXIF, GPS or anything hidden in the file), at most MaxSide
// pixels on its longest side, as JPEG, or PNG when it has transparency.
package images

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	_ "golang.org/x/image/webp"
	_ "image/gif" // decoders, registered with image.Decode

	"golang.org/x/image/draw"
)

const (
	MaxSide   = 1600       // longest side of the stored image, in pixels
	MaxPixels = 40_000_000 // refuse larger pictures before decoding them
	MaxBytes  = 8 << 20    // largest upload accepted
)

// ErrNotImage: the bytes are not a JPEG, PNG, GIF or WebP picture we accept.
var ErrNotImage = errors.New("not a supported image")

// ErrTooLarge: the picture has too many pixels to decode safely.
var ErrTooLarge = errors.New("image too large")

// Image is a processed picture, ready to store.
type Image struct {
	Data        []byte
	ContentType string
	Key         string // content address: same picture, same key
	Width       int
	Height      int
}

// Process decodes, shrinks and re-encodes a picture.
func Process(data []byte) (Image, error) { return process(data, MaxSide, "i/") }

// AvatarSide is the longest side of a customer's own picture.
const AvatarSide = 512

// ProcessAvatar is Process for a customer's picture: smaller, and kept
// under AvatarPrefix.
func ProcessAvatar(data []byte) (Image, error) { return process(data, AvatarSide, AvatarPrefix) }

func process(data []byte, side int, prefix string) (Image, error) {
	if len(data) > MaxBytes {
		return Image{}, ErrTooLarge
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Image{}, ErrNotImage
	}
	switch format {
	case "jpeg", "png", "gif", "webp":
	default:
		return Image{}, ErrNotImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return Image{}, ErrNotImage
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return Image{}, ErrTooLarge
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Image{}, ErrNotImage
	}

	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > side || h > side {
		if w >= h {
			h = max(1, h*side/w)
			w = side
		} else {
			w = max(1, w*side/h)
			h = side
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)

	var out bytes.Buffer
	img := Image{Width: w, Height: h}
	ext := ".jpg"
	if dst.Opaque() {
		img.ContentType = "image/jpeg"
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85})
	} else {
		img.ContentType, ext = "image/png", ".png"
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, dst)
	}
	if err != nil {
		return Image{}, fmt.Errorf("encode: %w", err)
	}
	img.Data = out.Bytes()
	sum := sha256.Sum256(img.Data)
	img.Key = prefix + hex.EncodeToString(sum[:20]) + ext
	return img, nil
}
