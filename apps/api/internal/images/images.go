// Package images turns an uploaded picture into a clean, web-sized file and
// stores it in Cloudflare R2 (S3 API), served through our own domain.
//
// Every upload is decoded and encoded again: what comes out holds only
// pixels (no EXIF, GPS or anything hidden in the file), at most MaxSide
// pixels on its longest side, as JPEG, or PNG when it has real transparency.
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
	"net/http"
	"path"
	"strings"

	_ "golang.org/x/image/webp"
	_ "image/gif" // decoders, registered with image.Decode

	"golang.org/x/image/draw"
)

const (
	MaxSide   = 1600       // longest side of the stored image, in pixels
	SmallSide = 640        // longest side of the copy for cards and lists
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
	Small       *Image // the copy for cards and lists, under SmallKey; nil for avatars
}

// SmallKey is where the small copy of a picture is kept: i/<hash>.jpg has
// i/<hash>-640.jpg. The LIFF app builds the same address (smallImage).
func SmallKey(key string) string {
	ext := path.Ext(key)
	return strings.TrimSuffix(key, ext) + "-640" + ext
}

// Process decodes, shrinks and re-encodes a picture.
func Process(data []byte) (Image, error) {
	img, err := process(data, MaxSide, Prefix)
	if err != nil {
		return Image{}, err
	}
	small, err := SmallCopy(img.Data, img.Key)
	if err != nil {
		return Image{}, err
	}
	img.Small = &small
	return img, nil
}

// SmallCopy makes the small copy of a stored picture. There is always one,
// also for a picture that is small already, so its address can be relied on.
func SmallCopy(data []byte, key string) (Image, error) {
	img, err := process(data, SmallSide, Prefix)
	if err != nil {
		return Image{}, err
	}
	if len(img.Data) >= len(data) { // small already, and encoded by us before
		img.Data = data
		img.ContentType = http.DetectContentType(data)
	}
	// The name follows the original's, whatever came out: browsers go by the content type.
	img.Key = SmallKey(key)
	return img, nil
}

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
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels || memoryFor(cfg, format, data) > MaxMemory {
		return Image{}, ErrTooLarge
	}
	one <- struct{}{}
	defer func() { <-one }()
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
	var dst *image.NRGBA
	if w == b.Dx() && h == b.Dy() {
		dst = image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Rect, src, b.Min, draw.Src)
	} else {
		dst = shrink(src, w, h)
	}
	src = nil // the large one is no longer needed

	fillSpecks(dst)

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

// fillSpecks puts white under a picture whose see-through pixels are a few
// specks (at most 1%): design tools leave them along edges, and for those a
// photo would be kept as a PNG five times the size.
func fillSpecks(m *image.NRGBA) {
	clear := 0
	for i := 3; i < len(m.Pix); i += 4 {
		if m.Pix[i] != 0xff {
			clear++
		}
	}
	if clear == 0 || clear*100 > len(m.Pix)/4 {
		return
	}
	for i := 0; i < len(m.Pix); i += 4 {
		a := int(m.Pix[i+3])
		if a == 0xff {
			continue
		}
		for c := range 3 {
			m.Pix[i+c] = uint8((int(m.Pix[i+c])*a + 255*(255-a)) / 255)
		}
		m.Pix[i+3] = 0xff
	}
}
