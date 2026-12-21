package bounded

import (
	"io"
	"strings"
)

const (
	maxXML        = 32 << 20
	maxNesting    = 200
	maxAttributes = 20000

	commentOpen = "<!--"
	cdataOpen   = "<![CDATA["
)

type xmlState int

const (
	inText xmlState = iota
	inOpening
	inSection
	inTag
)

type xmlGuard struct {
	in    io.Reader
	raw   int64
	state xmlState
	seen  []byte
	end   string

	closing bool
	quote   byte
	last    byte
	attrs   int
	open    []int
	held    int
}

// NewXML limits r to what an XML decoder reads in little memory: 32 MiB, 200 nested elements, and 20000 attributes on the elements open at one time.
// A read past a limit fails with ErrTooLarge.
func NewXML(r io.Reader) io.Reader { return &xmlGuard{in: r} }

func (g *xmlGuard) Read(p []byte) (int, error) {
	n, err := g.in.Read(p)
	if g.raw += int64(n); g.raw > maxXML {
		return 0, ErrTooLarge
	}
	for _, c := range p[:n] {
		if !g.next(c) {
			return 0, ErrTooLarge
		}
	}
	return n, err
}

func (g *xmlGuard) next(c byte) bool {
	switch g.state {
	case inText:
		if c == '<' {
			g.state, g.seen = inOpening, append(g.seen[:0], c)
		}
	case inOpening:
		g.seen = append(g.seen, c)
		g.opening(c)
	case inSection:
		g.section(c)
	case inTag:
		return g.tag(c)
	}
	return true
}

func (g *xmlGuard) opening(c byte) {
	switch s := string(g.seen); {
	case s == "<?":
		g.begin("?>")
	case s == commentOpen:
		g.begin("-->")
	case s == cdataOpen:
		g.begin("]]>")
	case strings.HasPrefix(commentOpen, s), strings.HasPrefix(cdataOpen, s):
	case s[1] == '!':
		g.begin(">")
		g.section(c)
	default:
		g.state, g.closing, g.quote, g.last, g.attrs = inTag, c == '/', 0, c, 0
	}
}

func (g *xmlGuard) begin(end string) { g.state, g.end, g.seen = inSection, end, g.seen[:0] }

func (g *xmlGuard) section(c byte) {
	if len(g.seen) == len(g.end) {
		copy(g.seen, g.seen[1:])
		g.seen = g.seen[:len(g.seen)-1]
	}
	if g.seen = append(g.seen, c); string(g.seen) == g.end {
		g.state = inText
	}
}

func (g *xmlGuard) tag(c byte) bool {
	switch {
	case g.quote != 0:
		if c == g.quote {
			g.quote = 0
		}
	case c == '"', c == '\'':
		g.quote = c
		g.attrs++
	case c == '>':
		return g.close()
	}
	g.last = c
	return g.held+g.attrs <= maxAttributes
}

func (g *xmlGuard) close() bool {
	g.state = inText
	if g.closing {
		if n := len(g.open); n > 0 {
			g.held -= g.open[n-1]
			g.open = g.open[:n-1]
		}
		return true
	}
	if g.last != '/' {
		g.open = append(g.open, g.attrs)
		g.held += g.attrs
	}
	return len(g.open) <= maxNesting
}
