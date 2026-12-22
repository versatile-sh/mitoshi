package e2estats

import (
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Verdict is how the browser tests of a run ended: Failed counts the tests that failed, and Passed needs whole reports without a failure or a test
// that never ran. Neither means that nobody can tell.
type Verdict struct {
	Passed bool
	Failed int
}

// Judge joins the attempts of one run, added newest first, and holds only the newest result of each test. What an earlier attempt said about the tests
// and the shards that did not run again still stands.
type Judge struct {
	tools                map[string]*joined
	newest, added        int
	leftOut, leftEarlier bool
}

type joined struct {
	sound   bool
	missing []int
	last    map[string]model.E2EOutcome
}

// Add takes the next older attempt.
func (j *Judge) Add(a model.E2ERunReport) {
	if j.added++; j.added == 1 {
		j.newest, j.tools = a.RunAttempt, map[string]*joined{}
	}
	silent := slices.ContainsFunc(a.Runs, func(r model.E2ERun) bool { return r.Status == "" })
	for _, n := range a.Coverage {
		switch n.Reason {
		case model.SkipTooLarge, model.SkipTooManyEntries, model.SkipTooManyArtifacts, model.SkipExpired, model.SkipUnknownVersion, model.SkipFailed:
			j.leftOut = true
		case model.SkipTruncated:
			j.leftOut = j.leftOut || silent
		case model.SkipOtherAttempt:
			j.leftEarlier = true
		}
	}
	for _, r := range a.Runs {
		t := j.tools[r.Framework]
		if t == nil {
			t = &joined{sound: r.Errors == 0 && (r.Status == "" || r.Status == model.E2EAttemptPassed), last: map[string]model.E2EOutcome{}}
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
				t.last[test.ID] = test.Outcome
			}
		}
	}
}

// Verdict judges what was added. A report of an earlier attempt that was not added counts as one that was left out.
func (j *Judge) Verdict() Verdict {
	failed, told, whole := 0, false, !j.leftOut && (!j.leftEarlier || j.added >= j.newest)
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
