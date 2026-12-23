package card

import (
	"image/color"
	"math"
)

const (
	margin    = 64.0
	small     = 30.0
	finish    = 744.0
	afterLine = 46.0
	logo      = 28.0
	firstLine = 84.0
	titleFrom = 128.0
)

type column struct {
	seconds float64
	ink     color.RGBA
	dim     bool
}

type poster struct {
	repo, branch  string
	title, detail string
	state         state
	took, count   string
	total         float64
	rows          []row
	columns       []column
}

func (p poster) draw(c *canvas) {
	if p.repo == "" {
		p.drawGeneral(c)
		return
	}
	p.head(c)
	f := field{left: margin, top: p.titles(c), right: finish, bottom: Height - margin, total: p.total}
	if len(p.columns) > 0 {
		c.history(f, p.columns)
	} else {
		c.timeline(f, p.rows)
	}
	c.box(finish, f.top, finish+6, f.bottom, p.state.ink)
	p.verdict(c, f)
}

func (p poster) head(c *canvas) {
	left := Width - margin - lockupWidth(logo)
	c.lockup(left, firstLine-logo+4, logo)
	room := left - 40
	repo := strong().cut(p.repo, small, room-margin)
	x := c.flush(strong(), small, margin, firstLine, bright, repo)
	if branch := plain().cut(p.branch, small, room-x-56); branch != "" && room-x > 160 {
		c.icon(iconBranch, x+20, firstLine-24.5, small, 3, muted)
		c.text(plain(), small, x+56, firstLine, muted, branch)
	}
}

func (p poster) titles(c *canvas) (below float64) {
	const wide = Width - 2*margin
	f := headline(p.title)
	size, lines := 92.0, []string{p.title}
	switch {
	case p.detail != "":
		for size = 76; size > 46 && f.width(p.title, size) > wide; size -= 2 {
		}
		lines[0] = f.cut(p.title, size, wide)
	case f.width(p.title, 60) > wide:
		size, lines = f.fit(p.title, wide, 62, 58, 54, 50, 46)
	default:
		for f.width(p.title, size) > wide {
			size -= 2
		}
	}
	y := titleFrom + size*0.7
	for i, line := range lines {
		if i > 0 {
			y += size * 1.12
		}
		c.flush(f, size, margin, y, bright, line)
	}
	below = y + size*0.22
	if p.detail != "" {
		y = below + 38
		c.flush(plain(), 34, margin, y, muted, plain().cut(p.detail, 34, wide))
		below = y + 8
	}
	return math.Round(below + 36)
}

func (p poster) verdict(c *canvas, f field) {
	const x, room = finish + afterLine, Width - margin - finish - afterLine
	big := display().tracked(-0.02)
	size, word := small, 94.0
	for plain().width(p.count, size) > room && size > 26 {
		size--
	}
	for l, r := big.ink(p.state.word, word); r-l > room; l, r = big.ink(p.state.word, word) {
		word--
	}
	c.flush(plain(), size, x, f.bottom-1, muted, plain().cut(p.count, size, room))
	c.flush(big, 64, x, f.bottom-46, bright, p.took)
	c.flush(big, word, x, f.bottom-122, p.state.ink, p.state.word)
	free := f.bottom - 122 - 0.7*94 - 26 - f.top
	icon := math.Min(96, free*16/11.6)
	c.icon(p.state.icon, x-icon*2.2/16+2, f.top-icon*2.2/16, icon, icon*0.15, p.state.ink)
}

func (c *canvas) history(f field, columns []column) {
	most := 1.0
	for _, one := range columns {
		most = math.Max(most, one.seconds)
	}
	c.box(f.left, f.bottom-1, f.right, f.bottom, hairline)
	pitch := math.Min(48, (f.right-14-f.left)/float64(len(columns)))
	wide := pitch * 0.72
	for i, one := range columns {
		x := f.right - 14 - pitch*float64(len(columns)-i) + pitch - wide
		high := math.Max(6, one.seconds/most*(f.bottom-f.top))
		ink := one.ink
		if one.dim {
			ink = toward(ground, ink, 0.42)
		}
		c.box(x, f.bottom-high, x+wide, f.bottom, ink)
	}
}

func toward(from, to color.RGBA, share float64) color.RGBA {
	return color.RGBA{R: mix(from.R, to.R, share), G: mix(from.G, to.G, share), B: mix(from.B, to.B, share), A: 0xFF}
}
