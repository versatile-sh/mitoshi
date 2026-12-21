package bounded

import (
	"encoding/json/jsontext"
	"io"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/textx"
)

const maxNumber = 1 << 40

// JSON walks a document without holding more of it than one string. After the first error in Err every method returns a zero value.
// Null counts as an absent value; a value of another type than the one asked for is skipped and sets Odd.
type JSON struct {
	Err error
	Odd bool

	dec     *jsontext.Decoder
	scratch []byte
}

// NewJSON returns a walker over r. Strings are cut at 64 KiB while they are read, and documents that share values share its limit.
// With lines set, r holds one value per line and the size limit applies to each of them.
func NewJSON(r io.Reader, lines bool, values *int64) *JSON {
	return &JSON{dec: jsontext.NewDecoder(newElider(r, lines, values), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))}
}

// Failure is the read error, or ErrShape when a value had an unexpected type.
func (j *JSON) Failure() error {
	if j.Err == nil && j.Odd {
		return ErrShape
	}
	return j.Err
}

// Null reports whether the next value is null.
func (j *JSON) Null() bool { return j.kind() == 'n' }

// Object calls visit for every member of the next value; visit reads the value of the member, and what it leaves is skipped.
func (j *JSON) Object(visit func(name []byte)) {
	j.enter('{', '}', func() {
		var name jsontext.Value
		if name, j.Err = j.dec.ReadValue(); j.Err != nil {
			return
		}
		from := j.dec.InputOffset()
		visit(name[1 : len(name)-1])
		j.leave(from)
	})
}

// List calls visit for every element of the next value; visit reads the element, and what it leaves is skipped.
func (j *JSON) List(visit func()) {
	j.enter('[', ']', func() {
		from := j.dec.InputOffset()
		visit()
		j.leave(from)
	})
}

// IsObject reports whether the next value is an object.
func (j *JSON) IsObject() bool { return j.kind() == '{' }

// Text returns at most twice limit bytes of a string, so the caller can still clean and cut it.
func (j *JSON) Text(limit int) string {
	if !j.at('"') {
		return ""
	}
	var raw jsontext.Value
	if raw, j.Err = j.dec.ReadValue(); j.Err != nil {
		return ""
	}
	j.scratch, _ = jsontext.AppendUnquote(j.scratch[:0], raw)
	return textx.Clip(string(j.scratch[:min(len(j.scratch), 2*limit+utf8.UTFMax)]), 2*limit)
}

// Number returns a number.
func (j *JSON) Number() float64 {
	if !j.at('0') {
		return 0
	}
	var tok jsontext.Token
	if tok, j.Err = j.dec.ReadToken(); j.Err != nil {
		return 0
	}
	v, _ := tok.Float()
	return v
}

// Integer returns the whole part of a number, at most 1<<40 from zero.
func (j *JSON) Integer() int { return int(min(max(j.Number(), -maxNumber), maxNumber)) }

// Bool returns a boolean.
func (j *JSON) Bool() bool {
	if j.kind() == 'f' {
		j.skip()
		return false
	}
	if !j.at('t') {
		return false
	}
	j.skip()
	return j.Err == nil
}

func (j *JSON) kind() jsontext.Kind {
	if j.Err != nil {
		return 0
	}
	return j.dec.PeekKind()
}

func (j *JSON) skip() {
	if j.Err == nil {
		j.Err = j.dec.SkipValue()
	}
}

func (j *JSON) at(want jsontext.Kind) bool {
	got := j.kind()
	if got == want {
		return true
	}
	j.skip()
	j.Odd = j.Odd || (j.Err == nil && got != 'n')
	return false
}

func (j *JSON) enter(open, end jsontext.Kind, visit func()) {
	if !j.at(open) {
		return
	}
	_, j.Err = j.dec.ReadToken()
	for j.Err == nil {
		if j.dec.PeekKind() == end {
			_, j.Err = j.dec.ReadToken()
			return
		}
		visit()
	}
}

func (j *JSON) leave(from int64) {
	if j.Err == nil && j.dec.InputOffset() == from {
		j.skip()
	}
}
