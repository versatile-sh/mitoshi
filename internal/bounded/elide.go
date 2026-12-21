package bounded

import (
	"bufio"
	"io"
)

const (
	maxString  = 64 << 10
	maxLiteral = 1 << 10
	maxSize    = 64 << 20
	maxRaw     = 512 << 20
	maxValues  = 30_000_000
)

type elider struct {
	in     *bufio.Reader
	lines  bool
	values *int64

	raw, size int64
	literal   int
	space     bool
	inString  bool
	length    int
	escape    int
	slash     bool
	whole     bool
}

func newElider(r io.Reader, lines bool, values *int64) *elider {
	if values == nil {
		values = new(int64)
	}
	return &elider{in: bufio.NewReaderSize(r, 64<<10), lines: lines, values: values}
}

func (e *elider) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if n > 0 && e.in.Buffered() == 0 {
			return n, nil
		}
		c, err := e.in.ReadByte()
		if err != nil {
			return n, err
		}
		if e.raw++; e.raw > maxRaw {
			return n, ErrTooLarge
		}
		if !e.keep(c) {
			continue
		}
		if e.size++; e.size > maxSize || e.literal > maxLiteral || *e.values > maxValues {
			return n, ErrTooLarge
		}
		p[n] = c
		n++
	}
	return n, nil
}

func (e *elider) keep(c byte) bool {
	switch {
	case !e.inString:
		return e.outside(c)
	case e.escape > 0:
		if e.slash && c == 'u' {
			e.escape = 4
		} else {
			e.escape--
		}
		e.slash = false
		return e.whole
	case c == '"':
		e.inString = false
		return true
	}
	e.whole = e.length < maxString
	e.length++
	if c == '\\' {
		e.escape, e.slash = 1, true
	}
	return e.whole
}

func (e *elider) outside(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\n':
		if c == '\n' && e.lines {
			e.size = 0
		}
		again := e.space
		e.space, e.literal = true, 0
		return !again
	case '"':
		e.inString, e.length, e.literal = true, 0, 0
	case '{', '[', ',':
		*e.values++
		e.literal = 0
	case '}', ']', ':':
		e.literal = 0
	default:
		e.literal++
	}
	e.space = false
	return true
}
