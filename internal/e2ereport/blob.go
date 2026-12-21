package e2ereport

import (
	"cmp"
	"encoding/json/jsontext"
	"errors"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// BlobEntry is the event log inside a Playwright blob report.
	BlobEntry = "report.jsonl"

	blobVersion = 2
	maxOpen     = 8 << 20
	sizeRaw     = 160
)

type resultKey struct{ test, result string }

type blobEvent struct {
	method   string
	version  int
	test     string
	result   string
	expected string

	id, status              string
	retry, worker, parallel int
	start, took             float64
	errors                  []rawError

	step, parent, title, category string
	stepStart, stepTook           float64
	failed                        bool
	message                       string

	attached bool
	media    []rawMedia
}

type blobResult struct {
	details
	test, at int
	start    float64
	index    map[string]int
	held     int
}

type blobTest struct {
	repeat int
	lost   bool
}

type blobDecoder struct {
	decoder
	tests map[string]int
	state []blobTest
	open  map[resultKey]*blobResult
	held  int
}

func decodeBlob(r io.Reader, m *room) (*Report, error) {
	out := &Report{Framework: model.E2EPlaywright, Source: model.E2ESourcePlaywrightBlob}
	d := blobDecoder{decoder: newDecoder(r, true, out, m), tests: map[string]int{}, open: map[resultKey]*blobResult{}}
	for first := true; ; first = false {
		e := d.next()
		if errors.Is(d.Err, io.EOF) {
			if first {
				return nil, ErrNotAReport
			}
			break
		}
		var syntax *jsontext.SyntacticError
		if d.Err != nil {
			if first || (!errors.Is(d.Err, io.ErrUnexpectedEOF) && !errors.As(d.Err, &syntax)) {
				return nil, d.Err
			}
			out.note(model.SkipTruncated, 1)
			break
		}
		if first && e.method != "onBlobReportMetadata" {
			return nil, ErrNotAReport
		}
		if first && (e.version < 1 || e.version > blobVersion) {
			out.note(model.SkipUnknownVersion, 1)
			return out, nil
		}
		if d.Odd {
			out.note(model.SkipFailed, 1)
			d.Odd = false
			continue
		}
		d.apply(&e)
	}
	d.finish()
	return out, nil
}

func (d *blobDecoder) next() (e blobEvent) {
	d.Object(func(name []byte) {
		switch string(name) {
		case "method":
			e.method = d.Text(maxTitle)
		case "params":
			d.params(&e)
		}
	})
	return e
}

func (d *blobDecoder) params(e *blobEvent) {
	d.Object(func(name []byte) {
		switch string(name) {
		case "version":
			e.version = d.Integer()
		case "shard":
			d.shard()
		case "config":
			d.config()
		case "project":
			d.project()
		case "testId":
			e.test = d.Text(maxID)
		case "resultId":
			e.result = d.Text(maxID)
		case "test":
			d.Object(func(name []byte) {
				switch string(name) {
				case "testId":
					e.test = d.Text(maxID)
				case "expectedStatus":
					e.expected = d.Text(maxTitle)
				}
			})
		case "result":
			d.result(e)
		case "step":
			d.step(e)
		case "attachments":
			e.media = d.attachments()
		}
	})
}

func (d *blobDecoder) config() {
	d.Object(func(name []byte) {
		switch string(name) {
		case "version":
			d.version = d.Text(maxTitle)
		case "rootDir":
			d.root = d.Text(maxPath)
		}
	})
}

func (d *blobDecoder) result(e *blobEvent) {
	d.Object(func(name []byte) {
		switch string(name) {
		case "id":
			e.id = d.Text(maxID)
		case "retry":
			e.retry = max(d.Integer(), 0)
		case "workerIndex":
			e.worker = d.Integer()
		case "parallelIndex":
			e.parallel = max(d.Integer(), 0)
		case "startTime":
			e.start = d.Number()
		case "duration":
			e.took = d.Number()
		case "status":
			e.status = d.Text(maxTitle)
		case "errors":
			e.errors = d.problems()
		case "attachments":
			e.attached = !d.Null()
			e.media = d.attachments()
		}
	})
}

func (d *blobDecoder) step(e *blobEvent) {
	d.Object(func(name []byte) {
		switch string(name) {
		case "id":
			e.step = d.Text(maxID)
		case "parentStepId":
			e.parent = d.Text(maxID)
		case "title":
			e.title = d.Text(maxTitle)
		case "category":
			e.category = d.Text(maxTitle)
		case "startTime":
			e.stepStart = d.Number()
		case "duration":
			e.stepTook = d.Number()
		case "error":
			e.failed, e.message = d.fault()
		}
	})
}

func (d *blobDecoder) project() {
	first := len(d.out.Tests)
	name, browser := "", ""
	d.Object(func(field []byte) {
		switch string(field) {
		case "name":
			name = d.Text(maxTitle)
		case "use":
			d.Object(func(option []byte) {
				if string(option) == "browserName" {
					browser = d.Text(maxTitle)
				}
			})
		case "suites":
			d.List(d.file)
		}
	})
	if browser != "" {
		d.browser(name, browser)
	}
	if len(d.out.Tests) > first {
		name = line(name)
	}
	for i := first; i < len(d.out.Tests); i++ {
		d.out.Tests[i].Test.Project = name
	}
}

func (d *blobDecoder) file() {
	first := len(d.out.Tests)
	title, file := "", ""
	d.Object(func(name []byte) {
		switch string(name) {
		case "title":
			title = d.Text(maxPath)
		case "location":
			file, _ = d.location()
		case "entries":
			d.List(func() { d.entry(0) })
		}
	})
	if len(d.out.Tests) == first {
		return
	}
	spec := slashed(relative(d.root, cmp.Or(file, title)))
	for i := first; i < len(d.out.Tests); i++ {
		d.out.Tests[i].Test.Spec = spec
	}
}

func (d *blobDecoder) entry(depth int) {
	if depth > maxDepth {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	first := len(d.out.Tests)
	id, title, at, repeat := "", "", 0, 0
	var tags []string
	d.Object(func(name []byte) {
		switch string(name) {
		case "testId":
			id = d.Text(maxID)
		case "title":
			title = d.Text(maxTitle)
		case "location":
			_, at = d.location()
		case "tags":
			tags = d.texts(2 * maxTags)
		case "repeatEachIndex":
			repeat = max(d.Integer(), 0)
		case "entries":
			d.List(func() { d.entry(depth + 1) })
		}
	})
	if id == "" {
		d.out.nest(d.room, first, title)
		return
	}
	if _, seen := d.tests[id]; seen || !d.out.admit(d.room, sizeAttempt+2*textSize(id)+textSize(tags...)) {
		return
	}
	d.tests[id] = len(d.out.Tests)
	d.state = append(d.state, blobTest{repeat: repeat})
	d.out.Tests = append(d.out.Tests, model.E2ETestRecord{Test: model.E2ETest{Line: at, Tags: tagsOf(tags), Expected: model.E2EAttemptPassed}})
	d.out.nest(d.room, len(d.out.Tests)-1, title)
}

func (d *blobDecoder) apply(e *blobEvent) {
	switch e.method {
	case "onTestBegin":
		d.begin(e)
	case "onStepBegin":
		d.stepBegin(e)
	case "onStepEnd":
		d.stepEnd(e)
	case "onAttach":
		if r := d.open[resultKey{e.test, e.result}]; r != nil {
			d.attach(r, e.media)
		}
	case "onTestEnd":
		d.end(e)
	case "onError":
		d.out.GlobalErrors++
	case "onEnd":
		d.out.Status = runStatus(e.status)
		if at := epoch(e.start); at != nil {
			d.out.StartedAt, d.out.DurationMS = at, ptr(millis(e.took))
		}
	}
}

func epoch(ms float64) *time.Time {
	if ms < 1e12 || ms > 1e13 {
		return nil
	}
	return ptr(time.UnixMilli(int64(ms)).UTC())
}

func (d *blobDecoder) hold(r *blobResult, n int) bool {
	if d.held+n > maxOpen {
		return false
	}
	d.held += n
	r.held += n
	return true
}

func (d *blobDecoder) begin(e *blobEvent) {
	i, ok := d.tests[e.test]
	key := resultKey{e.test, e.id}
	if !ok || d.open[key] != nil {
		return
	}
	rec := &d.out.Tests[i]
	if len(rec.Attempts) >= maxAttempts {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	r := &blobResult{test: i, at: len(rec.Attempts), start: e.start}
	if !d.hold(r, sizeAttempt+textSize(e.test, e.id)) || (r.at > 0 && !d.room.take(sizeAttempt, forTests)) {
		d.held -= r.held
		d.state[i].lost = true
		return
	}
	a := model.E2EAttempt{Retry: e.retry, Repeat: d.state[i].repeat, Status: model.E2EAttemptInterrupted, StartedAt: epoch(e.start)}
	if e.worker >= 0 {
		a.Worker, a.Parallel = ptr(e.worker), ptr(e.parallel)
	}
	rec.Attempts = append(rec.Attempts, a)
	d.open[key] = r
}

func (d *blobDecoder) stepBegin(e *blobEvent) {
	r := d.open[resultKey{e.test, e.result}]
	if r == nil {
		return
	}
	if len(r.steps) >= maxRawSteps || !d.hold(r, sizeRaw+textSize(e.title, e.category, e.step)) {
		r.cut++
		return
	}
	parent, depth := -1, 0
	if i, ok := r.index[e.parent]; ok && e.parent != "" {
		parent, depth = i, min(r.steps[i].step.Depth+1, maxDepth)
	}
	st := model.E2EStep{Title: e.title, Category: e.category, Depth: depth}
	if r.start > 0 && e.stepStart >= r.start {
		st.OffsetMS = ptr(millis(e.stepStart - r.start))
	}
	if r.index == nil {
		r.index = map[string]int{}
	}
	r.index[e.step] = len(r.steps)
	r.steps = append(r.steps, rawStep{step: st, parent: parent})
}

func (d *blobDecoder) stepEnd(e *blobEvent) {
	r := d.open[resultKey{e.test, e.result}]
	if r == nil {
		return
	}
	i, ok := r.index[e.step]
	if !ok {
		return
	}
	st := &r.steps[i].step
	st.DurationMS, st.Failed = millis(e.stepTook), e.failed
	if st.Error == "" && d.hold(r, len(e.message)) {
		st.Error = e.message
	}
}

func (d *blobDecoder) attach(r *blobResult, in []rawMedia) {
	n := min(len(in), maxMedia-len(r.media))
	if more := (details{media: in[:n]}); !d.hold(r, more.size()) {
		n = 0
	}
	r.media = append(r.media, in[:n]...)
	d.out.note(model.SkipTruncated, len(in)-n)
}

func (d *blobDecoder) end(e *blobEvent) {
	i, ok := d.tests[e.test]
	if !ok {
		return
	}
	rec := &d.out.Tests[i]
	if e.expected != "" {
		rec.Test.Expected = attemptStatus(e.expected)
	}
	key := resultKey{e.test, e.id}
	r := d.open[key]
	if r == nil {
		return
	}
	a := &rec.Attempts[r.at]
	a.Status, a.DurationMS, r.errors = attemptStatus(e.status), ptr(millis(e.took)), e.errors
	if a.Status == model.E2EAttemptSkipped {
		a.Worker, a.Parallel = nil, nil
	}
	if e.attached {
		r.media = e.media
	}
	d.close(key, r)
}

func (d *blobDecoder) close(key resultKey, r *blobResult) {
	d.out.settle(d.room, &d.out.Tests[r.test].Attempts[r.at], r.details)
	d.held -= r.held
	delete(d.open, key)
}

func (d *blobDecoder) finish() {
	left := slices.SortedFunc(maps.Keys(d.open), func(a, b resultKey) int {
		x, y := d.open[a], d.open[b]
		return cmp.Or(cmp.Compare(x.test, y.test), cmp.Compare(x.at, y.at))
	})
	for _, key := range left {
		d.close(key, d.open[key])
	}
	kept, lost := d.out.Tests[:0], 0
	for i, t := range d.out.Tests {
		if d.state[i].lost {
			lost++
			continue
		}
		t.Test.Outcome = outcomeOf(t.Attempts, t.Test.Expected)
		kept = append(kept, t)
	}
	d.out.note(model.SkipTruncated, lost)
	clear(d.out.Tests[len(kept):])
	d.out.Tests = kept
	d.out.Version = line(d.version)
	d.out.place(d.room, 0)
	if d.out.Shard == 0 {
		d.out.Unavailable = append(d.out.Unavailable, model.E2ELacksShards)
	}
	if d.out.Status == "" {
		d.out.Unavailable = append(d.out.Unavailable, model.E2ELacksRunStatus)
	}
}
