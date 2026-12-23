// Package e2ereport turns the reports of test tools into model types: bounded, tolerant of unknown fields and never trusting the content.
package e2ereport

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxTests    = 20000
	maxAttempts = 20
	maxSteps    = 200
	maxRawSteps = 5000
	maxDepth    = 20
	maxErrors   = 5
	maxMedia    = 20
	maxShards   = 1000
)

// ErrNotAReport reports content that is no known test report.
var ErrNotAReport = errors.New("e2ereport: unknown format")

// Report is one decoded file: the results of one tool from one machine or shard, with Shard and Shards zero when it names none. Part is where the artifact
// held it, Whole says that a Cypress report covers a machine and not one spec, and Attempt and Split are from the vtc record beside it.
type Report struct {
	Framework    string
	Version      string
	Source       string
	Status       string
	Shard        int
	Shards       int
	JobID        int64
	StartedAt    *time.Time
	DurationMS   *int64
	Browsers     map[string]string
	Unavailable  []string
	GlobalErrors int
	Tests        []model.E2ETestRecord
	SpecMedia    map[string][]model.E2EMedia
	SpecTimes    map[string]SpecTime
	Notes        []model.CoverageNote

	Part  string
	Whole bool

	Attempt int
	Split   string

	NotStarted NotStarted
}

// NotStarted is what a machine was given and never started: the specs as keys of SpecKey, and the reason its report gives.
type NotStarted struct {
	Reason string
	Specs  []string
}

// SpecTime is when a spec ran, for tools that time specs and not attempts; FromAttempt is as the report has it, zero for a spec that ran.
type SpecTime struct {
	StartedAt   *time.Time
	DurationMS  int64
	FromAttempt int
}

// SpecKey names a spec under one project in SpecMedia and SpecTimes.
func SpecKey(project, spec string) string { return project + "\x00" + spec }

func (r *Report) note(reason string, n int) {
	if n <= 0 {
		return
	}
	i := slices.IndexFunc(r.Notes, func(c model.CoverageNote) bool { return c.Reason == reason })
	if i < 0 {
		r.Notes = append(r.Notes, model.CoverageNote{Reason: reason})
		i = len(r.Notes) - 1
	}
	r.Notes[i].Count += n
}

func (r *Report) full(m *room) bool {
	if len(r.Tests) < maxTests/m.part || unitReport(r) && len(r.Tests) < m.units() {
		return false
	}
	r.note(model.SkipTruncated, 1)
	return true
}

func (r *Report) has(fact string) bool { return !slices.Contains(r.Unavailable, fact) }

func ptr[T any](v T) *T { return &v }

func plus(a, b *int64) *int64 {
	if a == nil || b == nil {
		return cmp.Or(a, b)
	}
	return ptr(*a + *b)
}

func known(v *int64) int64 { return *cmp.Or(v, new(int64)) }

func millis(v float64) int64 {
	if v > 0 && v < 1e12 {
		return int64(v)
	}
	return 0
}

func attemptStatus(s string) string {
	switch s {
	case "passed", "failed", "interrupted", "skipped":
		return s
	case "timedOut":
		return model.E2EAttemptTimedOut
	}
	return model.E2EAttemptInterrupted
}

func runStatus(s string) string {
	switch s {
	case "passed", "failed", "interrupted":
		return s
	case "timedout", "timedOut":
		return model.E2EAttemptTimedOut
	}
	return ""
}

func unexpected(status, expected string) bool {
	return status != model.E2EAttemptInterrupted && status != model.E2EAttemptSkipped && status != expected
}

func outcomeOf(attempts []model.E2EAttempt, expected string) model.E2EOutcome {
	good, bad, skipped := 0, 0, 0
	for _, a := range attempts {
		switch {
		case a.Status == model.E2EAttemptInterrupted:
		case a.Status == model.E2EAttemptSkipped:
			if expected == model.E2EAttemptSkipped {
				skipped++
			}
		case a.Status == expected:
			good++
		default:
			bad++
		}
	}
	switch {
	case good == 0 && bad == 0 && (skipped > 0 || expected == model.E2EAttemptSkipped):
		return model.E2ESkipped
	case good == 0 && bad == 0:
		return model.E2ENotRun
	case bad == 0:
		return model.E2EPassed
	case good == 0 && skipped == 0:
		return model.E2EFailed
	}
	return model.E2EFlaky
}

func pictures(media []model.E2EMedia) (n int) {
	for _, m := range media {
		if m.Kind == model.E2EMediaImage || m.Kind == model.E2EMediaVideo {
			n++
		}
	}
	return n
}

func (r *Report) seal(rec *model.E2ETestRecord) {
	t := &rec.Test
	t.MediaCount, t.Pictures = 0, 0
	retries, took := 0, (*int64)(nil)
	for i := range rec.Attempts {
		a := &rec.Attempts[i]
		took = plus(took, a.DurationMS)
		a.Errors, a.Steps, a.Media = orEmpty(a.Errors), orEmpty(a.Steps), orEmpty(a.Media)
		a.Shard, a.JobID = r.Shard, r.JobID
		if unexpected(a.Status, t.Expected) {
			a.Fingerprint = fingerprint(causeOf(a.Errors, a.Media))
		}
		retries = max(retries, a.Retry)
		t.MediaCount += len(a.Media)
		t.Pictures += pictures(a.Media)
	}
	t.DurationMS = cmp.Or(took, t.DurationMS)
	if r.has(model.E2ELacksAttempts) {
		t.Retries = &retries
	}
	if r.Shard > 0 {
		t.Shards = []int{r.Shard}
	}
	if t.Outcome == model.E2EFlaky {
		t.FlakyReasons = []string{model.E2EFlakyRetry}
	}
	t.ID = TestID(r.Framework, t.Project, t.Spec, t.TitlePath)
}

func orEmpty[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

type rawStep struct {
	step   model.E2EStep
	parent int
}

func pickSteps(in []rawStep) ([]model.E2EStep, int) {
	if len(in) > maxSteps {
		keep := make([]bool, len(in))
		left := maxSteps
		mark := func(i int) {
			for ; i >= 0 && !keep[i] && left > 0; i = in[i].parent {
				keep[i] = true
				left--
			}
		}
		for i, s := range in {
			if s.step.Failed {
				mark(i)
			}
		}
		for depth := 0; depth <= maxDepth && left > 0; depth++ {
			for i, s := range in {
				if s.step.Depth == depth && left > 0 {
					mark(i)
				}
			}
		}
		out := make([]model.E2EStep, 0, maxSteps)
		for i, s := range in {
			if keep[i] {
				out = append(out, s.step)
			}
		}
		return out, len(in) - len(out)
	}
	out := make([]model.E2EStep, len(in))
	for i, s := range in {
		out[i] = s.step
	}
	return out, 0
}

var worst = map[model.E2EOutcome]int{model.E2EFailed: 0, model.E2EFlaky: 1, model.E2EPassed: 2, model.E2ENotRun: 3, model.E2ESkipped: 4}

func worse(a, b model.E2EOutcome) model.E2EOutcome {
	if worst[b] < worst[a] {
		return b
	}
	return a
}

func sortTests(in []model.E2ETestRecord) {
	slices.SortStableFunc(in, func(a, b model.E2ETestRecord) int {
		return cmp.Or(cmp.Compare(a.Test.Spec, b.Test.Spec), cmp.Compare(a.Test.Project, b.Test.Project), cmp.Compare(a.Test.Line, b.Test.Line),
			slices.Compare(a.Test.TitlePath, b.Test.TitlePath))
	})
}
