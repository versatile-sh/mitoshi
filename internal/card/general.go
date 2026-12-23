package card

import "sync"

const (
	claim   = "See what your pipeline is doing"
	product = "An open source dashboard for GitHub Actions."
)

var sample = []struct {
	queued, from, to float64
	pieces           []piece
}{
	{0, 1, 6, []piece{{1, 2, toneIdle}, {2, 6, toneWork}}},
	{0, 1, 9, []piece{{1, 3, toneHit}, {3, 9, toneWork}}},
	{0, 1, 13, []piece{{1, 3, toneIdle}, {3, 4, toneHit}, {4, 13, toneWork}}},
	{6, 8, 30, []piece{{8, 10, toneHit}, {10, 30, toneWork}}},
	{6, 8, 39, []piece{{8, 10, toneHit}, {10, 39, toneWork}}},
	{6, 9, 35, []piece{{9, 13, toneIdle}, {13, 35, toneWork}}},
	{6, 12, 44, []piece{{12, 14, toneHit}, {14, 44, toneWork}}},
	{6, 17, 52, []piece{{17, 19, toneHit}, {19, 52, toneWork}}},
	{44, 46, 71, []piece{{46, 48, toneIdle}, {48, 71, toneWork}}},
	{52, 55, 80, []piece{{55, 57, toneHit}, {57, 80, toneWork}}},
	{52, 61, 88, []piece{{61, 63, toneHit}, {63, 88, toneWork}}},
	{88, 90, 100, []piece{{90, 92, toneIdle}, {92, 100, toneWork}}},
}

// General is the card of the product itself: it names no repository and is the same for every address.
var General = sync.OnceValue(func() Card {
	c := Card{Title: claim, Text: product, Color: webColor(brandLine), Alt: claim + ". " + product}
	c.drawn = poster{title: claim, state: state{ink: brandLine}, total: 100}
	for i, s := range sample {
		c.drawn.rows = append(c.drawn.rows, row{queued: s.queued, from: s.from, to: s.to, pieces: s.pieces, lane: i})
	}
	return c
})

func (p poster) drawGeneral(c *canvas) {
	c.lockup(margin, 58, 40)
	head := display().tracked(-0.015)
	c.flush(head, 84, margin, 196, bright, "See what your")
	c.flush(head, 84, margin, 196+92, bright, "pipeline is doing.")
	c.flush(plain(), small, margin, 344, muted, product)
	f := field{left: margin, top: 386, right: Width - margin - 6, bottom: Height - margin, total: p.total}
	c.timeline(f, p.rows)
	c.box(f.right, f.top, f.right+6, f.bottom, p.state.ink)
}
