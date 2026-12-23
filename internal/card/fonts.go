package card

import (
	"embed"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

//go:embed fonts/*.ttf
var fontFiles embed.FS

type face struct {
	font  *sfnt.Font
	em    fixed.Int26_6
	tight float64
}

func (f face) tracked(by float64) face {
	f.tight = by
	return f
}

func openFace(name string) func() face {
	return sync.OnceValue(func() face {
		raw, err := fontFiles.ReadFile("fonts/" + name)
		if err != nil {
			panic(err)
		}
		f, err := sfnt.Parse(raw)
		if err != nil {
			panic(err)
		}
		return face{font: f, em: fixed.I(int(f.UnitsPerEm()))}
	})
}

var (
	display = openFace("SpaceGrotesk-Bold.ttf")
	strong  = openFace("NotoSans-Bold.ttf")
	plain   = openFace("NotoSans-Medium.ttf")
)

func (f face) has(r rune) bool {
	var buf sfnt.Buffer
	g, err := f.font.GlyphIndex(&buf, r)
	return err == nil && g != 0
}

func headline(s string) face {
	for _, r := range s {
		if !display().has(r) {
			return strong().tracked(-0.01)
		}
	}
	return display().tracked(-0.015)
}

func (f face) each(s string, visit func(g sfnt.GlyphIndex, x float64)) (width float64) {
	var buf sfnt.Buffer
	last := sfnt.GlyphIndex(0)
	for _, r := range s {
		g, err := f.font.GlyphIndex(&buf, r)
		if err != nil || g == 0 {
			continue
		}
		if last != 0 {
			if k, err := f.font.Kern(&buf, last, g, f.em, font.HintingNone); err == nil {
				width += float64(k) / float64(f.em)
			}
		}
		visit(g, width)
		if a, err := f.font.GlyphAdvance(&buf, g, f.em, font.HintingNone); err == nil {
			width += float64(a)/float64(f.em) + f.tight
		}
		last = g
	}
	return width
}

func (f face) width(s string, size float64) float64 {
	return size * f.each(s, func(sfnt.GlyphIndex, float64) {})
}

func (f face) draw(z *vector.Rasterizer, buf *sfnt.Buffer, g sfnt.GlyphIndex, x, y, size float64) {
	segments, err := f.font.LoadGlyph(buf, g, f.em, nil)
	if err != nil {
		return
	}
	scale := size / float64(f.em)
	at := func(p fixed.Point26_6) (float32, float32) {
		return float32(x + float64(p.X)*scale), float32(y + float64(p.Y)*scale)
	}
	for i, s := range segments {
		switch s.Op {
		case sfnt.SegmentOpMoveTo:
			if i > 0 {
				z.ClosePath()
			}
			ax, ay := at(s.Args[0])
			z.MoveTo(ax, ay)
		case sfnt.SegmentOpLineTo:
			ax, ay := at(s.Args[0])
			z.LineTo(ax, ay)
		case sfnt.SegmentOpQuadTo:
			ax, ay := at(s.Args[0])
			bx, by := at(s.Args[1])
			z.QuadTo(ax, ay, bx, by)
		case sfnt.SegmentOpCubeTo:
			ax, ay := at(s.Args[0])
			bx, by := at(s.Args[1])
			cx, cy := at(s.Args[2])
			z.CubeTo(ax, ay, bx, by, cx, cy)
		}
	}
	if len(segments) > 0 {
		z.ClosePath()
	}
}

func (f face) ink(s string, size float64) (left, right float64) {
	var buf sfnt.Buffer
	first := true
	f.each(s, func(g sfnt.GlyphIndex, x float64) {
		b, _, err := f.font.GlyphBounds(&buf, g, f.em, font.HintingNone)
		if err != nil || b.Empty() {
			return
		}
		if first {
			left, first = size*(x+float64(b.Min.X)/float64(f.em)), false
		}
		right = size * (x + float64(b.Max.X)/float64(f.em))
	})
	return left, right
}
