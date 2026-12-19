package images

import (
	"image"
	"math"

	"golang.org/x/image/draw"
)

// shrink scales src down to w x h with the Catmull-Rom kernel. The same
// picture as draw.CatmullRom.Scale, but that one keeps 32 bytes for every
// source row of every target column (over 300 MB for a tall picture); here
// only the source rows one target row needs are in memory.
func shrink(src image.Image, w, h int) *image.NRGBA {
	b := src.Bounds()
	cols, rows := kernel(w, b.Dx()), kernel(h, b.Dy())
	most := 0
	for _, r := range rows {
		most = max(most, len(r.weights))
	}
	ring := make([][]float32, most) // source row y, scaled across, is at y % most
	for i := range ring {
		ring[i] = make([]float32, 4*w)
	}
	line := image.NewRGBA(image.Rect(0, 0, b.Dx(), 1))
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	sum := make([]float32, 4*w)
	next := 0 // the first source row not read yet
	for y, r := range rows {
		for next = max(next, r.from); next < r.from+len(r.weights); next++ {
			draw.Draw(line, line.Rect, src, image.Pt(b.Min.X, b.Min.Y+next), draw.Src)
			scaleLine(ring[next%most], line.Pix, cols)
		}
		clear(sum)
		for i, weight := range r.weights {
			for x, v := range ring[(r.from+i)%most] {
				sum[x] += weight * v
			}
		}
		out := dst.Pix[y*dst.Stride:]
		for x := 0; x < 4*w; x += 4 {
			a := min(sum[x+3], 255)
			if a < 0.5 {
				continue // see-through
			}
			for c := range 3 { // the line is premultiplied by alpha, the picture is not
				out[x+c] = uint8(min(max(sum[x+c], 0), a)*255/a + 0.5)
			}
			out[x+3] = uint8(a + 0.5)
		}
	}
	return dst
}

func scaleLine(dst []float32, pix []uint8, cols []span) {
	for x, c := range cols {
		var r, g, b, a float32
		p := pix[4*c.from : 4*(c.from+len(c.weights))]
		for i, weight := range c.weights {
			q := p[4*i : 4*i+4 : 4*i+4]
			r += weight * float32(q[0])
			g += weight * float32(q[1])
			b += weight * float32(q[2])
			a += weight * float32(q[3])
		}
		dst[4*x], dst[4*x+1], dst[4*x+2], dst[4*x+3] = r, g, b, a
	}
}

// span: the source pixels, and how much of each, that make one target pixel.
type span struct {
	from    int
	weights []float32
}

func kernel(to, from int) []span {
	scale := float64(from) / float64(to)
	wide := max(scale, 1)
	out := make([]span, to)
	for i := range out {
		center := (float64(i)+0.5)*scale - 0.5
		lo := max(0, int(math.Floor(center-2*wide)))
		hi := min(from, int(math.Ceil(center+2*wide)))
		s := span{from: lo, weights: make([]float32, hi-lo)}
		total := 0.0
		for j := range s.weights {
			total += catmullRom(math.Abs(center-float64(lo+j)) / wide)
		}
		for j := range s.weights {
			s.weights[j] = float32(catmullRom(math.Abs(center-float64(lo+j))/wide) / total)
		}
		out[i] = s
	}
	return out
}

func catmullRom(t float64) float64 {
	switch {
	case t < 1:
		return (1.5*t-2.5)*t*t + 1
	case t < 2:
		return ((-0.5*t+2.5)*t-4)*t + 2
	}
	return 0
}
