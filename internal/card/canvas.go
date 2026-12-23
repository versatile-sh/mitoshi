package card

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/vector"
)

type canvas struct {
	img *image.RGBA
	ras vector.Rasterizer
	buf sfnt.Buffer
}

type point struct{ x, y float64 }

func hex24(rgb uint32) color.RGBA {
	return color.RGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 0xFF}
}

func newCanvas() *canvas { return &canvas{img: image.NewRGBA(image.Rect(0, 0, Width, Height))} }

func (c *canvas) clear(ink color.RGBA) {
	draw.Draw(c.img, c.img.Rect, image.NewUniform(ink), image.Point{}, draw.Src)
}

func (c *canvas) blend(x, y int, ink color.RGBA, cover float64) {
	if cover = within(cover, 0, 1); cover == 0 {
		return
	}
	i := c.img.PixOffset(x, y)
	p := c.img.Pix[i : i+3 : i+3]
	p[0] = mix(p[0], ink.R, cover)
	p[1] = mix(p[1], ink.G, cover)
	p[2] = mix(p[2], ink.B, cover)
}

func mix(under, over uint8, share float64) uint8 {
	return uint8(float64(under) + (float64(over)-float64(under))*share + 0.5)
}

func cells(x0, y0, x1, y1 float64) image.Rectangle {
	floor := func(v, most float64) int { return int(math.Floor(within(v, 0, most))) }
	ceil := func(v, most float64) int { return int(math.Ceil(within(v, 0, most))) }
	return image.Rectangle{Min: image.Pt(floor(x0, Width), floor(y0, Height)), Max: image.Pt(ceil(x1, Width), ceil(y1, Height))}
}

func (c *canvas) shape(x0, y0, x1, y1 float64, ink color.RGBA, distance func(x, y float64) float64) {
	area := cells(x0-1, y0-1, x1+1, y1+1)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			c.blend(x, y, ink, 0.5-distance(float64(x)+0.5, float64(y)+0.5))
		}
	}
}

func overlap(a0, a1 float64, cell int) float64 {
	return math.Max(0, math.Min(a1, float64(cell)+1)-math.Max(a0, float64(cell)))
}

func (c *canvas) box(x0, y0, x1, y1 float64, ink color.RGBA) {
	area := cells(x0, y0, x1, y1)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			c.blend(x, y, ink, overlap(x0, x1, x)*overlap(y0, y1, y))
		}
	}
}

func (c *canvas) stroke(lines [][]point, x, y, scale, thick float64, ink color.RGBA) {
	lo, hi := point{math.Inf(1), math.Inf(1)}, point{math.Inf(-1), math.Inf(-1)}
	var parts [][2]point
	for _, line := range lines {
		for i, p := range line {
			p = point{x + p.x*scale, y + p.y*scale}
			lo, hi = point{math.Min(lo.x, p.x), math.Min(lo.y, p.y)}, point{math.Max(hi.x, p.x), math.Max(hi.y, p.y)}
			if i > 0 {
				q := line[i-1]
				parts = append(parts, [2]point{{x + q.x*scale, y + q.y*scale}, p})
			}
		}
	}
	half := thick / 2
	c.shape(lo.x-half, lo.y-half, hi.x+half, hi.y+half, ink, func(px, py float64) float64 {
		best := math.Inf(1)
		for _, s := range parts {
			best = math.Min(best, toSegment(px, py, s[0], s[1]))
		}
		return best - half
	})
}

func toSegment(px, py float64, a, b point) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = math.Max(0, math.Min(1, ((px-a.x)*dx+(py-a.y)*dy)/l))
	}
	return math.Hypot(px-a.x-t*dx, py-a.y-t*dy)
}

func (c *canvas) text(f face, size, x, y float64, ink color.RGBA, s string) float64 {
	wide := f.width(s, size)
	box := image.Rect(int(math.Floor(x-size/4)), int(math.Floor(y-1.3*size)), int(math.Ceil(x+wide+size/4)), int(math.Ceil(y+size/2))).Intersect(c.img.Rect)
	if box.Empty() {
		return wide
	}
	c.ras.Reset(box.Dx(), box.Dy())
	f.each(s, func(g sfnt.GlyphIndex, at float64) {
		f.draw(&c.ras, &c.buf, g, x+at*size-float64(box.Min.X), y-float64(box.Min.Y), size)
	})
	c.ras.Draw(c.img, box, image.NewUniform(ink), image.Point{})
	return wide
}

func (c *canvas) fill(path [][]point, x, y, scale, wide, high float64, ink color.RGBA) {
	box := image.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(x+wide*scale)), int(math.Ceil(y+high*scale))).Intersect(c.img.Rect)
	c.ras.Reset(box.Dx(), box.Dy())
	for _, line := range path {
		for i, p := range line {
			px, py := float32(x+p.x*scale-float64(box.Min.X)), float32(y+p.y*scale-float64(box.Min.Y))
			if i == 0 {
				c.ras.MoveTo(px, py)
			} else {
				c.ras.LineTo(px, py)
			}
		}
		c.ras.ClosePath()
	}
	c.ras.Draw(c.img, box, image.NewUniform(ink), image.Point{})
}

func (c *canvas) flush(f face, size, x, y float64, ink color.RGBA, s string) float64 {
	left, right := f.ink(s, size)
	c.text(f, size, x-left, y, ink, s)
	return x + right - left
}

func (c *canvas) flushRight(f face, size, x, y float64, ink color.RGBA, s string) float64 {
	_, right := f.ink(s, size)
	c.text(f, size, x-right, y, ink, s)
	return x - right
}

func (c *canvas) bar(x0, y0, x1, y1, r float64, left, right bool, ink color.RGBA) {
	r = math.Min(r, math.Min((x1-x0)/2, (y1-y0)/2))
	area := cells(x0, y0, x1, y1)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			cover := overlap(x0, x1, x) * overlap(y0, y1, y)
			px, py := float64(x)+0.5, float64(y)+0.5
			cx, cy := px, py
			if left && px < x0+r {
				cx = x0 + r
			}
			if right && px > x1-r {
				cx = x1 - r
			}
			cy = math.Max(y0+r, math.Min(y1-r, py))
			if cx != px {
				cover = math.Min(cover, 0.5+r-math.Hypot(px-cx, py-cy))
			}
			c.blend(x, y, ink, cover)
		}
	}
}
