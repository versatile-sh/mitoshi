package e2ereport

import (
	"io"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func (r *Report) setShard(current, total int) {
	if total > 0 && total <= maxShards && current > 0 && current <= total {
		r.Shard, r.Shards = current, total
	}
}

func parseTime(s string) *time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() < 2000 {
		return nil
	}
	return ptr(t.UTC())
}

type pwDecoder struct {
	decoder
	seen  map[string]int
	steps []rawStep
}

func decodePlaywrightJSON(r io.Reader, m *room) (*Report, error) {
	out := &Report{Framework: model.E2EPlaywright, Source: model.E2ESourcePlaywrightJSON, Unavailable: []string{model.E2ELacksStepTimes, model.E2ELacksRunStatus}}
	d := pwDecoder{decoder: newDecoder(r, false, out, m), seen: map[string]int{}}
	d.Object(func(name []byte) {
		switch string(name) {
		case "config":
			d.config()
		case "suites":
			d.List(func() { d.suite(0) })
		case "errors":
			d.List(func() { out.GlobalErrors++ })
		case "stats":
			if !d.Null() {
				d.stats()
			}
		}
	})
	if err := d.Failure(); err != nil {
		return nil, err
	}
	if out.DurationMS == nil {
		return nil, ErrNotAReport
	}
	out.Version = line(d.version)
	if out.Shard == 0 {
		out.Unavailable = append(out.Unavailable, model.E2ELacksShards)
	}
	return out, nil
}

func (d *pwDecoder) config() {
	d.Object(func(name []byte) {
		switch string(name) {
		case "rootDir":
			d.root = d.Text(maxPath)
		case "version":
			d.version = d.Text(maxTitle)
		case "shard":
			d.shard()
		case "reporter":
			odd := d.Odd
			d.List(d.reporter)
			d.Odd = odd
		}
	})
}

func (d *pwDecoder) reporter() {
	i, tool := 0, ""
	d.List(func() {
		if i++; i == 1 {
			tool = d.Text(maxTitle)
		}
		if i != 2 || tool != "json" {
			return
		}
		d.Object(func(name []byte) {
			if string(name) == "onlyFailures" && d.Bool() {
				d.out.note(model.SkipOnlyFailures, 1)
			}
		})
	})
}

func (d *pwDecoder) stats() {
	took := 0.0
	d.Object(func(name []byte) {
		switch string(name) {
		case "startTime":
			d.out.StartedAt = parseTime(d.Text(maxTime))
		case "duration":
			took = d.Number()
		}
	})
	d.out.DurationMS = ptr(millis(took))
}

func (d *pwDecoder) suite(depth int) {
	if depth > maxDepth {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	first := len(d.out.Tests)
	title, file := "", ""
	d.Object(func(name []byte) {
		switch string(name) {
		case "title":
			title = d.Text(maxTitle)
		case "file":
			file = d.Text(maxPath)
		case "suites":
			d.List(func() { d.suite(depth + 1) })
		case "specs":
			d.List(d.spec)
		}
	})
	if depth > 0 {
		d.out.nest(d.room, first, title)
		return
	}
	tests := d.out.Tests[first:]
	if len(tests) > 0 {
		file = slashed(file)
	}
	for i := range tests {
		tests[i].Test.Spec = file
	}
	d.out.place(d.room, first)
	for _, rec := range d.out.Tests[first:] {
		for i := range rec.Attempts {
			rec.Attempts[i].Repeat = d.seen[rec.Test.ID]
		}
		d.seen[rec.Test.ID]++
	}
}

func (d *pwDecoder) spec() {
	first := len(d.out.Tests)
	title, at := "", 0
	var tags []string
	d.Object(func(name []byte) {
		switch string(name) {
		case "title":
			title = d.Text(maxTitle)
		case "tags":
			tags = d.texts(2 * maxTags)
		case "line":
			at = max(d.Integer(), 0)
		case "tests":
			d.List(d.test)
		}
	})
	if len(d.out.Tests) > first && !d.room.take(textSize(tags...), forTests) {
		d.out.cut(first)
	}
	if d.out.nest(d.room, first, title); len(d.out.Tests) == first {
		return
	}
	tags = tagsOf(tags)
	for i := first; i < len(d.out.Tests); i++ {
		d.out.Tests[i].Test.Line, d.out.Tests[i].Test.Tags = at, tags
	}
}

func (d *pwDecoder) test() {
	if !d.out.admit(d.room, 0) {
		return
	}
	var rec model.E2ETestRecord
	project, expected, fits := "", "", true
	d.Object(func(name []byte) {
		switch string(name) {
		case "expectedStatus":
			expected = d.Text(maxTitle)
		case "projectName":
			project = d.Text(maxTitle)
		case "results":
			d.List(func() {
				last := len(rec.Attempts) == maxAttempts
				if fits = fits && (last || d.room.take(sizeAttempt, forTests)); !fits {
					return
				}
				a := d.attempt()
				if !last {
					rec.Attempts = append(rec.Attempts, a)
					return
				}
				rec.Attempts[maxAttempts-1] = a
				d.out.note(model.SkipTruncated, 1)
			})
		}
	})
	if !fits {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	rec.Test.Project, rec.Test.Expected = line(project), attemptStatus(expected)
	rec.Test.Outcome = outcomeOf(rec.Attempts, rec.Test.Expected)
	d.out.Tests = append(d.out.Tests, rec)
}

func (d *pwDecoder) attempt() model.E2EAttempt {
	a := model.E2EAttempt{Status: model.E2EAttemptInterrupted}
	var got details
	var whole *rawError
	took, worker, parallel := 0.0, 0, 0
	d.steps = d.steps[:0]
	d.Object(func(name []byte) {
		switch string(name) {
		case "workerIndex":
			worker = d.Integer()
		case "parallelIndex":
			parallel = d.Integer()
		case "status":
			a.Status = attemptStatus(d.Text(maxTitle))
		case "duration":
			took = d.Number()
		case "retry":
			a.Retry = max(d.Integer(), 0)
		case "startTime":
			a.StartedAt = parseTime(d.Text(maxTime))
		case "error":
			if !d.Null() {
				whole = ptr(d.problem())
			}
		case "errors":
			got.errors = d.problems()
		case "steps":
			d.nested(&got, -1, 0)
		case "attachments":
			got.media = d.attachments()
		}
	})
	a.DurationMS = ptr(millis(took))
	if worker >= 0 && a.Status != model.E2EAttemptSkipped {
		a.Worker, a.Parallel = ptr(worker), ptr(max(parallel, 0))
	}
	switch {
	case whole == nil:
	case len(got.errors) == 0:
		got.errors = []rawError{*whole}
	case whole.message != "":
		if whole.file == "" {
			whole.file, whole.line = got.errors[0].file, got.errors[0].line
		}
		got.errors[0] = *whole
	}
	got.steps = d.steps
	d.out.settle(d.room, &a, got)
	return a
}

func (d *pwDecoder) nested(got *details, parent, depth int) {
	d.List(func() {
		if depth > maxDepth || len(d.steps) >= maxRawSteps {
			got.cut++
			return
		}
		i := len(d.steps)
		d.steps = append(d.steps, rawStep{step: model.E2EStep{Category: "test.step", Depth: depth}, parent: parent})
		d.Object(func(name []byte) {
			switch string(name) {
			case "title":
				d.steps[i].step.Title = d.Text(maxTitle)
			case "duration":
				d.steps[i].step.DurationMS = millis(d.Number())
			case "error":
				d.steps[i].step.Failed, d.steps[i].step.Error = d.fault()
			case "steps":
				d.nested(got, i, depth+1)
			}
		})
	})
}
