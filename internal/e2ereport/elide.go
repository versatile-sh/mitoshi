package e2ereport

import (
	"bufio"
	"io"
)

const (
	maxString = 64 << 10
	maxValue  = 64 << 20
	maxRaw    = 512 << 20
)

// elider copies JSON and cuts every string at maxString bytes, so an inline base64 attachment never reaches memory.
// It fails with ErrTooLarge after maxRaw input bytes or when one line (JSON Lines) or the whole document keeps more than maxValue bytes.
type elider struct {
	in    *bufio.Reader
	lines bool

	raw, value int64
	inString   bool
	length     int
	escape     int
	slash      bool
	whole      bool
}

func elide(r io.Reader, lines bool) *elider {
	return &elider{in: bufio.NewReaderSize(r, 64<<10), lines: lines}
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
		if e.value++; e.value > maxValue {
			return n, ErrTooLarge
		}
		if c == '\n' && e.lines && !e.inString {
			e.value = 0
		}
		p[n] = c
		n++
	}
	return n, nil
}

func (e *elider) keep(c byte) bool {
	switch {
	case !e.inString:
		if c == '"' {
			e.inString, e.length = true, 0
		}
		return true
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
