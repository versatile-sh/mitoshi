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

type joined struct {
	sound   bool
	missing []int
	last    map[string]model.E2EOutcome
}

// Judge joins the attempts of one run, given newest first. The newest result of each test counts, so what an earlier attempt said about the tests and
// the shards that did not run again still stands.
func Judge(attempts []model.E2ERunReport) Verdict {
	tools, whole := map[string]*joined{}, true
	for _, a := range attempts {
		whole = whole && !leftOut(a)
		for _, r := range a.Runs {
			t := tools[r.Framework]
			if t == nil {
				t = &joined{sound: r.Errors == 0 && (r.Status == "" || r.Status == model.E2EAttemptPassed), last: map[string]model.E2EOutcome{}}
				if r.Shards != nil {
					t.missing = slices.Clone(r.Shards.Missing)
				}
				tools[r.Framework] = t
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
	failed, told := 0, false
	for _, t := range tools {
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

func leftOut(a model.E2ERunReport) bool {
	silent := slices.ContainsFunc(a.Runs, func(r model.E2ERun) bool { return r.Status == "" })
	return slices.ContainsFunc(a.Coverage, func(n model.CoverageNote) bool {
		switch n.Reason {
		case model.SkipTooLarge, model.SkipTooManyEntries, model.SkipTooManyArtifacts, model.SkipExpired, model.SkipUnknownVersion, model.SkipFailed:
			return true
		case model.SkipTruncated:
			return silent
		}
		return false
	})
}
