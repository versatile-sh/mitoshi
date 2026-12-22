// Package uicover reads which controls of an interface the tests of a run used, joins the files of its machines and compares them with another run.
package uicover

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"math"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Schema names the version of the interface file that this package reads.
const Schema = "mitoshi.interface/1"

const (
	maxLine     = 1 << 20
	maxElements = 5000
	lineBuffer  = 64 << 10
	maxPixels   = 1e6
)

type line struct {
	Format   string      `json:"format"`
	Tool     string      `json:"tool"`
	Spec     string      `json:"spec"`
	Project  string      `json:"project"`
	Title    []string    `json:"title"`
	Shard    []int       `json:"shard"`
	View     string      `json:"view"`
	Viewport [2]float64  `json:"viewport"`
	Size     [2]float64  `json:"size"`
	Elements elementList `json:"elements"`
}

type element struct {
	Role   string      `json:"role"`
	Name   string      `json:"name"`
	To     string      `json:"to"`
	TestID string      `json:"test_id"`
	At     string      `json:"at"`
	In     string      `json:"in"`
	Box    *[4]float64 `json:"box"`
	Count  float64     `json:"count"`
	Off    bool        `json:"off"`
	Used   bool        `json:"used"`
}

type elementList struct {
	list []element
	cut  int
}

var errElements = errors.New("uicover: elements is not a list")

func (e *elementList) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	if d.PeekKind() != '[' {
		return errElements
	}
	if _, err := d.ReadToken(); err != nil {
		return err
	}
	for d.PeekKind() != ']' {
		if len(e.list) >= maxElements {
			e.cut++
			if err := d.SkipValue(); err != nil {
				return err
			}
			continue
		}
		var one element
		if err := json.UnmarshalDecode(d, &one); err != nil {
			return err
		}
		e.list = append(e.list, one)
	}
	_, err := d.ReadToken()
	return err
}

func pixels(v float64) int { return int(math.Round(min(max(v, -maxPixels), maxPixels))) }

func sizeOf(v [2]float64) model.UISize {
	return model.UISize{max(pixels(v[0]), 0), max(pixels(v[1]), 0)}
}

type lineReader struct {
	r   *bufio.Reader
	buf []byte
	max int
}

func newLineReader(r io.Reader, limit int) *lineReader {
	return &lineReader{r: bufio.NewReaderSize(r, lineBuffer), max: limit}
}

func (l *lineReader) next() (raw []byte, long bool, err error) {
	l.buf = l.buf[:0]
	for {
		part, err := l.r.ReadSlice('\n')
		if !long {
			l.buf = append(l.buf, part...)
			long = len(l.buf) > l.max
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if long {
			return nil, true, err
		}
		return bytes.TrimSpace(l.buf), false, err
	}
}

func decodeLine(raw []byte, l *line) error {
	return json.Unmarshal(raw, l, jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))
}

// Read adds every line of an interface file. A line that is broken, too long or of another version is left out and noted.
func (b *Builder) Read(r io.Reader) error {
	in := newLineReader(r, maxLine)
	for {
		raw, long, err := in.next()
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		var l line
		switch {
		case long:
			b.note(model.SkipTooLarge, 1)
		case len(raw) == 0:
		case decodeLine(raw, &l) != nil:
			b.note(model.SkipFailed, 1)
		case l.Format != Schema:
			b.note(model.SkipUnknownVersion, 1)
		default:
			b.add(&l)
		}
		if err != nil {
			return nil
		}
	}
}
