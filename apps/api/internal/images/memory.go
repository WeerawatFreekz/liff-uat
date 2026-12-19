package images

import (
	"image"
	"image/color"
)

// A small file can open into a very large picture: 0.3 MB of PNG can need
// 320 MB, more than the API's container has. So what opening it takes is
// worked out from the file's header first, and pictures are opened one at a
// time.

// MaxMemory is the most one picture may take while it is open. Photos up to
// 40 megapixels fit; the pages shrink theirs before sending them anyway.
const MaxMemory = 100 << 20

// one: pictures are decoded one at a time.
var one = make(chan struct{}, 1)

// memoryFor estimates the bytes the decoder needs. High rather than low.
func memoryFor(cfg image.Config, format string, data []byte) int64 {
	px := int64(cfg.Width) * int64(cfg.Height)
	switch format {
	case "jpeg":
		return jpegMemory(data, px)
	case "webp":
		return px * 5 // colours and transparency apart, or 4 bytes a pixel
	case "gif":
		return px * 2
	}
	size := int64(8) // a kind not listed: the largest
	if _, ok := cfg.ColorModel.(color.Palette); ok {
		size = 1
	} else {
		switch cfg.ColorModel {
		case color.GrayModel:
			size = 1
		case color.Gray16Model:
			size = 2
		case color.RGBAModel, color.NRGBAModel:
			size = 4
		}
	}
	if len(data) > 28 && data[28] != 0 { // interlaced: put together from a second copy
		size *= 2
	}
	return px * size
}

// jpegMemory reads the frame header: one byte for every stored sample, and
// for a progressive picture four more, as it is kept as coefficients until
// the end of the file.
func jpegMemory(data []byte, px int64) int64 {
	worst := px * 20 // four full components, progressive
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xff { // stray bytes: passed over, as the decoder does
			i++
			continue
		}
		m := data[i+1]
		if m == 0xff { // padding
			i++
			continue
		}
		if m <= 0x01 || m >= 0xd0 && m <= 0xd8 { // markers without a length
			i += 2
			continue
		}
		size := int(data[i+2])<<8 | int(data[i+3])
		if m < 0xc0 || m > 0xc2 { // not a frame header
			if size < 2 || m == 0xda || m == 0xd9 {
				return worst
			}
			i += 2 + size
			continue
		}
		if size < 8 || i+2+size > len(data) {
			return worst
		}
		n := int(data[i+9])
		if n < 1 || n > 4 || size < 8+3*n {
			return worst
		}
		var samples, h, v int64
		for c := range n {
			f := data[i+11+3*c]
			ch, cv := int64(f>>4), int64(f&15)
			samples += ch * cv
			h, v = max(h, ch), max(v, cv)
		}
		if h == 0 || v == 0 {
			return worst
		}
		total := px * samples / (h * v)
		if n == 1 {
			total = px
		}
		if m == 0xc2 {
			total *= 5
		}
		return total
	}
	return worst
}
