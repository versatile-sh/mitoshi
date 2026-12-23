package card

import (
	"strconv"
	"strings"
	"sync"
)

const (
	wordWide  = 1376
	wordHigh  = 300
	wordScale = 0.00298
	wordFrom  = 1.38
)

var wordmark = sync.OnceValue(func() [][]point {
	var out [][]point
	var line []point
	fields := strings.Fields(strings.NewReplacer("M", " M ", "L", " L ", "Q", " Q ").Replace(wordPath))
	for i := 0; i < len(fields); {
		op := fields[i]
		n := map[string]int{"M": 2, "L": 2, "Q": 4}[op]
		v := make([]float64, n)
		for k := range v {
			v[k], _ = strconv.ParseFloat(fields[i+1+k], 64)
		}
		i += 1 + n
		switch op {
		case "M":
			if len(line) > 0 {
				out = append(out, line)
			}
			line = []point{{v[0], v[1]}}
		case "L":
			line = append(line, point{v[0], v[1]})
		case "Q":
			a := line[len(line)-1]
			for t := 1.0 / 8; t <= 1.0001; t += 1.0 / 8 {
				u := 1 - t
				line = append(line, point{u*u*a.x + 2*u*t*v[0] + t*t*v[2], u*u*a.y + 2*u*t*v[1] + t*t*v[3]})
			}
		}
	}
	return append(out, line)
})

func lockupWidth(height float64) float64 { return height * (wordFrom + wordWide*wordScale) }

func (c *canvas) lockup(x, y, height float64) {
	k := height / 16
	for i, top := range []float64{9.6, 4.8, 0} {
		c.box(x+float64(i)*6*k, y+top*k, x+(float64(i)*6+4)*k, y+height, brand)
	}
	scale := height * wordScale
	c.fill(wordmark(), x+wordFrom*height, y+height/2-wordHigh/2*scale+0.5, scale, wordWide, wordHigh, bright)
}
