package e2estats

import (
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Verdict is how the tests of a run ended: Failed counts the tests that failed, and Passed needs whole reports without a failure or a test
// that never ran. Neither means that nobody can tell. A test in quarantine counts for nothing.
type Verdict struct {
	Passed bool
	Failed int
}

// Judge joins the attempts of one run, added newest first, and holds only the newest result of each test. The newest attempt has also what it kept from
// the earlier ones, so its notes alone say what is missing; an earlier attempt adds the tests and the shards of a report that a later one replaced.
type Judge struct {
	tools   map[string]*joined
	leftOut bool
}

type joined struct {
	sound   bool
	missing []int
	last    map[string]model.E2EOutcome
}

// Add takes the next older attempt.
func (j *Judge) Add(a model.E2ERunReport) {
	if j.tools == nil {
		j.tools, j.leftOut = map[string]*joined{}, leavesOut(a)
	}
	for _, r := range a.Runs {
		t := j.tools[r.Framework]
		if t == nil {
			t = &joined{sound: soundEnd(r), last: map[string]model.E2EOutcome{}}
			if r.Shards != nil {
				t.missing = slices.Clone(r.Shards.Missing)
			}
			j.tools[r.Framework] = t
		}
		if r.Shards != nil {
			t.missing = slices.DeleteFunc(t.missing, func(n int) bool { return !slices.Contains(r.Shards.Missing, n) })
		}
		for _, test := range r.Tests {
			if _, newer := t.last[test.ID]; !newer {
				t.last[test.ID] = judged(test)
			}
		}
	}
}

func judged(t model.E2ETest) model.E2EOutcome {
	if t.Quarantine.Holds() {
		return model.E2ESkipped
	}
	return t.Outcome
}

func soundEnd(r model.E2ERun) bool {
	switch {
	case r.Errors > 0:
		return false
	case r.Status == model.E2EAttemptFailed:
		return slices.ContainsFunc(r.Tests, func(t model.E2ETest) bool { return t.Outcome == model.E2EFailed })
	}
	return r.Status == "" || r.Status == model.E2EAttemptPassed
}

func leavesOut(a model.E2ERunReport) bool {
	silent := slices.ContainsFunc(a.Runs, func(r model.E2ERun) bool { return r.Status == "" })
	return slices.ContainsFunc(a.Coverage, func(n model.CoverageNote) bool {
		switch n.Reason {
		case model.SkipTooLarge, model.SkipTooManyEntries, model.SkipTooManyArtifacts, model.SkipExpired, model.SkipUnknownVersion, model.SkipFailed,
			model.SkipRanAgain, model.SkipMaybeRanAgain, model.SkipNeverStarted:
			return true
		case model.SkipTruncated:
			return silent
		}
		return false
	})
}

// Verdict judges what was added.
func (j *Judge) Verdict() Verdict {
	failed, told, whole := 0, false, !j.leftOut
	for _, t := range j.tools {
		whole = whole && t.sound && len(t.missing) == 0
		for _, o := range t.last {
			switch {
			case o == model.E2EFailed:
				failed++
			case o == model.E2ENotRun:
				whole = false
			case ran(o):
				told = true
			}
		}
	}
	return Verdict{Passed: failed == 0 && whole && told, Failed: failed}
}
