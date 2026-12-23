package e2ereport

import (
	"cmp"
	"io"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxKept = 24 << 20

	shares    = 24
	forText   = 0
	forTests  = 3
	forErrors = 4
	forSteps  = 9
	forRest   = 12

	sizeTest    = 500
	sizeAttempt = 320
	sizeStep    = 72
	sizeError   = 40
	sizeMedia   = 160
	sizeSpec    = 300
	sizeFile    = 100
	sizeText    = 16

	maxPath = 2 << 10
	maxID   = 256
	maxTime = 64
)

type room struct {
	limit, kept, values int64
	part                int
}

func newRoom() *room { return roomOf(1) }

func roomOf(part int) *room { return &room{limit: int64(maxKept / part), part: part} }

func (m *room) units() int { return maxUnits / m.part }

func (m *room) take(n int, reserve int64) bool {
	if m.kept+int64(n)+m.limit*reserve/shares > m.limit {
		return false
	}
	m.kept += int64(n)
	return true
}

func textSize(in ...string) int {
	n := 0
	for _, s := range in {
		n += len(s) + sizeText
	}
	return n
}

type rawError struct {
	message, stack, snippet, file string
	line                          int
}

type rawMedia struct{ name, kind, file string }

type details struct {
	errors []rawError
	media  []rawMedia
	steps  []rawStep
	cut    int
}

func (d *details) size() int {
	n := 0
	for _, e := range d.errors {
		n += sizeError + textSize(e.message, e.stack, e.snippet, e.file)
	}
	for _, m := range d.media {
		n += sizeMedia + textSize(m.name, m.kind, m.file)
	}
	return n
}

func (r *Report) settle(m *room, a *model.E2EAttempt, got details) {
	reserve := func(ifFailed int64) int64 {
		if a.Status == model.E2EAttemptPassed || a.Status == model.E2EAttemptSkipped {
			return forRest
		}
		return ifFailed
	}
	if m.take(got.size(), reserve(forErrors)) {
		for _, e := range got.errors {
			a.Errors = append(a.Errors, newError(e.message, e.stack, e.snippet, e.file, e.line))
		}
		for _, f := range got.media {
			a.Media = append(a.Media, newMedia(f.name, f.kind, f.file, f.file == ""))
		}
	} else {
		r.note(model.SkipTruncated, len(got.errors)+len(got.media))
	}
	steps, cut := pickSteps(got.steps)
	a.StepsCut = got.cut + cut
	size := 0
	for _, s := range steps {
		size += sizeStep + textSize(s.Title, s.Category, s.Error)
	}
	if !m.take(size, reserve(forSteps)) {
		a.StepsCut += len(steps)
		r.note(model.SkipTruncated, len(steps))
		return
	}
	for i := range steps {
		s := &steps[i]
		s.Title, s.Category, s.Error = line(s.Title), line(s.Category), clean(s.Error, maxTitle, true)
	}
	a.Steps = steps
}

func (r *Report) admit(m *room, size int) bool {
	if r.full(m) {
		return false
	}
	if !m.take(sizeTest+size, forTests) {
		r.note(model.SkipTruncated, 1)
		return false
	}
	return true
}

func (r *Report) cut(first int) {
	r.note(model.SkipTruncated, len(r.Tests)-first)
	clear(r.Tests[first:])
	r.Tests = r.Tests[:first]
}

func (r *Report) nest(m *room, first int, title string) {
	switch {
	case first == len(r.Tests):
		return
	case !m.take(textSize(title), forText):
		r.cut(first)
		return
	}
	if title = line(title); title == "" {
		return
	}
	for i := first; i < len(r.Tests); i++ {
		r.Tests[i].Test.TitlePath = slices.Insert(r.Tests[i].Test.TitlePath, 0, title)
	}
}

func (r *Report) place(m *room, first int) {
	for i := first; i < len(r.Tests); i++ {
		t := &r.Tests[i].Test
		t.TitlePath = orEmpty(t.TitlePath[:min(len(t.TitlePath), maxTitles)])
		if !m.take(textSize(t.Spec, t.Project)+textSize(t.TitlePath...)+textSize(t.Tags...), forText) {
			r.cut(i)
			return
		}
		r.seal(&r.Tests[i])
	}
}

type decoder struct {
	*bounded.JSON
	out     *Report
	room    *room
	root    string
	version string
}

func newDecoder(r io.Reader, lines bool, out *Report, m *room) decoder {
	return decoder{JSON: bounded.NewJSON(r, lines, &m.values), out: out, room: m}
}

func (d *decoder) location() (file string, at int) {
	d.Object(func(name []byte) {
		switch string(name) {
		case "file":
			file = d.Text(maxPath)
		case "line":
			at = max(d.Integer(), 0)
		}
	})
	return file, at
}

func (d *decoder) problem() (e rawError) {
	value := ""
	d.Object(func(name []byte) {
		switch string(name) {
		case "message":
			e.message = d.Text(maxMessage)
		case "value":
			value = d.Text(maxMessage)
		case "stack":
			e.stack = d.Text(maxStack)
		case "snippet":
			e.snippet = d.Text(maxSnippet)
		case "location":
			e.file, e.line = d.location()
		}
	})
	e.message, e.file = cmp.Or(e.message, value), relative(d.root, e.file)
	return e
}

func (d *decoder) problems() (out []rawError) {
	d.List(func() {
		if len(out) < maxErrors {
			out = append(out, d.problem())
		}
	})
	return out
}

func (d *decoder) fault() (failed bool, message string) {
	failed = !d.Null()
	d.Object(func(name []byte) {
		if string(name) == "message" {
			message = d.Text(maxTitle)
		}
	})
	return failed, message
}

func (d *decoder) attachments() (out []rawMedia) {
	d.List(func() {
		var m rawMedia
		d.Object(func(name []byte) {
			switch string(name) {
			case "name":
				m.name = d.Text(maxTitle)
			case "contentType":
				m.kind = d.Text(maxTitle)
			case "path":
				m.file = d.Text(maxPath)
			}
		})
		switch {
		case internalAttachment(m.name):
		case len(out) >= maxMedia:
			d.out.note(model.SkipTruncated, 1)
		default:
			out = append(out, m)
		}
	})
	return out
}

func (d *decoder) texts(limit int) (out []string) {
	d.List(func() {
		if len(out) == limit {
			return
		}
		if s := d.Text(maxTitle); s != "" {
			out = append(out, s)
		}
	})
	return out
}

func (d *decoder) shard() {
	current, total := 0, 0
	d.Object(func(name []byte) {
		switch string(name) {
		case "current":
			current = d.Integer()
		case "total":
			total = d.Integer()
		}
	})
	d.out.setShard(current, total)
}

func (d *decoder) browser(project, name string) {
	if !d.room.take(sizeSpec+textSize(project, name), forTests) {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	if d.out.Browsers == nil {
		d.out.Browsers = map[string]string{}
	}
	d.out.Browsers[line(project)] = line(name)
}
