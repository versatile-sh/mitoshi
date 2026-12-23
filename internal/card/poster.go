package card

import (
	"cmp"
	"image/color"
	"math"
	"strings"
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
	value, count  string
	total         float64
	rows          []row
	columns       []column
	fork          fork
	headline      float64
}

func (p poster) draw(c *canvas) {
	if p.repo == "" {
		p.drawGeneral(c)
		return
	}
	p.head(c)
	f := field{left: margin, top: p.titles(c), right: finish, bottom: Height - margin, total: p.total}
	switch {
	case p.fork != noFork:
		c.fork(f, p.fork, p.state.ink)
	case len(p.columns) > 0:
		c.history(f, p.columns)
	default:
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
	size, lines := cmp.Or(p.headline, 92), []string{p.title}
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

func (f face) shrunk(s string, from, least, room float64) float64 {
	left, right := f.ink(s, from)
	return math.Max(least, math.Min(from, math.Floor(from*room/math.Max(1, right-left))))
}

func (p poster) verdict(c *canvas, f field) {
	const x, room = finish + afterLine, Width - margin - finish - afterLine
	big, y := display().tracked(-0.02), f.bottom
	if p.count != "" {
		size := plain().shrunk(p.count, small, 26, room)
		c.flush(plain(), size, x, y-1, muted, plain().cut(p.count, size, room))
		y -= 46
	}
	if p.value != "" {
		size := big.shrunk(p.value, 64, 40, room)
		if y == f.bottom {
			y -= 7
		}
		c.flush(big, size, x, y, bright, big.cut(p.value, size, room))
		y -= 76
	}
	if y == f.bottom {
		y -= 14
	}
	lines, size := []string{p.state.word}, big.shrunk(p.state.word, 94, 40, room)
	if last := strings.LastIndexByte(p.state.word, ' '); last > 0 && size < 60 {
		lines = []string{p.state.word[:last], p.state.word[last+1:]}
		size = math.Min(big.shrunk(lines[0], 70, 40, room), big.shrunk(lines[1], 70, 40, room))
	}
	for i, line := range lines {
		c.flush(big, size, x, y-size*float64(len(lines)-1-i), p.state.ink, line)
	}
	above := y - size*(float64(len(lines))-0.3) - 26
	left, upper, lower := p.state.icon.edges()
	if icon := math.Min(96, (above-f.top)*16/(lower-upper)); icon >= 40 {
		top := f.top
		if p.value == "" {
			top = above - icon*(lower-upper)/16
		}
		c.icon(p.state.icon, x-icon*left/16, top-icon*upper/16, icon, icon*0.15, p.state.ink)
	}
}

func (c *canvas) history(f field, columns []column) {
	most := 1.0
	for _, one := range columns {
		most = math.Max(most, one.seconds)
	}
	c.box(f.left, f.bottom-1, f.right, f.bottom, hairline)
	pitch := math.Min(100, (f.right-14-f.left)/float64(len(columns)))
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
