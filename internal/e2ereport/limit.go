package e2ereport

import (
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxRunResults = 16 << 20
	maxRunDetails = 24 << 20
)

type budget struct{ left int }

func (b *budget) take(n int) bool {
	if n > b.left {
		return false
	}
	b.left -= n
	return true
}

func (b *budget) share(more bool) budget {
	if more {
		return budget{b.left / 2}
	}
	return *b
}

// Run holds the artifacts of one run attempt in bounded memory.
type Run struct {
	Artifacts []*Artifact

	results, details budget
}

// NewRun returns an empty Run.
func NewRun() *Run { return &Run{results: budget{maxRunResults}, details: budget{maxRunDetails}} }

// Weight estimates the bytes the artifacts take in memory.
func (r *Run) Weight() int { return maxRunResults - r.results.left + maxRunDetails - r.details.left }

// Add keeps an artifact in the memory that is left, or in half of it when more artifacts may follow. What does not fit is cut and noted:
// the errors, steps and media of passed attempts first, then those of failed ones, and at last whole tests.
func (r *Run) Add(a *Artifact, more bool) {
	results, details := r.results.share(more), r.details.share(more)
	free, spare := results.left, details.left
	cut := 0
	for _, rep := range a.Reports {
		cut += rep.fit(&results)
	}
	if !details.take(filesSize(a.Files)) {
		cut += len(a.Files)
		a.Files = nil
	}
	for _, failed := range []bool{true, false} {
		for _, rep := range a.Reports {
			for i := range rep.Tests {
				cut += fitDetails(&rep.Tests[i], failed, &details)
			}
		}
	}
	if cut > 0 {
		a.note(model.SkipTruncated, cut)
	}
	r.results.left -= free - results.left
	r.details.left -= spare - details.left
	r.Artifacts = append(r.Artifacts, a)
}

func filesSize(files []Entry) int {
	n := 0
	for _, f := range files {
		n += sizeFile + len(f.Name)
	}
	return n
}

// Weight estimates the bytes a record takes in memory.
func Weight(rec model.E2ERecord) int {
	n := 0
	for _, run := range rec.Runs {
		n += sizeSpec*len(run.Run.Specs) + specMediaSize(run.SpecMedia)
		for _, s := range run.Run.Specs {
			if s.NotRunReason != "" {
				n += len(s.Path)
			}
		}
		for i := range run.Tests {
			t := &run.Tests[i]
			n += sizeTest + testSize(t)
			for j := range t.Attempts {
				n += attemptSize(&t.Attempts[j])
			}
		}
	}
	return n
}

func testSize(t *model.E2ETestRecord) int {
	return sizeTest + len(t.Attempts)*sizeAttempt + textSize(t.Test.Spec, t.Test.Project) + textSize(t.Test.TitlePath...) + textSize(t.Test.Tags...)
}

func specMediaSize(media map[string][]model.E2EMedia) int {
	n := 0
	for key, list := range media {
		n += sizeSpec + len(key)
		for _, m := range list {
			n += mediaSize(m)
		}
	}
	return n
}

func (r *Report) fit(left *budget) (cut int) {
	if !left.take(sizeSpec*(len(r.Browsers)+len(r.SpecTimes)) + specMediaSize(r.SpecMedia)) {
		cut += len(r.Browsers) + len(r.SpecTimes) + len(r.SpecMedia)
		r.Browsers, r.SpecTimes, r.SpecMedia = nil, nil, nil
	}
	idle := 0
	for _, key := range r.NotStarted.Specs {
		idle += sizeSpec + len(key)
	}
	if !left.take(idle) {
		cut += len(r.NotStarted.Specs)
		r.NotStarted.Specs = nil
	}
	over := slices.IndexFunc(r.Tests, func(t model.E2ETestRecord) bool { return !left.take(testSize(&t)) })
	if over >= 0 {
		cut += len(r.Tests) - over
		clear(r.Tests[over:])
		r.Tests = r.Tests[:over]
	}
	return cut
}

func mediaSize(m model.E2EMedia) int { return sizeMedia + textSize(m.Name, m.Loc.Entry, m.Loc.Inner) }

func attemptSize(a *model.E2EAttempt) int {
	n := 0
	for _, e := range a.Errors {
		n += sizeError + textSize(e.Message, e.Stack, e.Snippet, e.File)
	}
	for _, s := range a.Steps {
		n += sizeStep + textSize(s.Title, s.Category, s.Error)
	}
	for _, m := range a.Media {
		n += mediaSize(m)
	}
	return n
}

func fitDetails(t *model.E2ETestRecord, failed bool, left *budget) (cut int) {
	for i := range t.Attempts {
		a := &t.Attempts[i]
		if unexpected(a.Status, t.Test.Expected) != failed || left.take(attemptSize(a)) {
			continue
		}
		cut++
		t.Test.MediaCount -= len(a.Media)
		t.Test.Pictures -= pictures(a.Media)
		a.StepsCut += len(a.Steps)
		a.Errors, a.Steps, a.Media = []model.E2EError{}, []model.E2EStep{}, []model.E2EMedia{}
	}
	return cut
}
