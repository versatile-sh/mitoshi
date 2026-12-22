package e2estats

import (
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Suites ranks each stack of each repository over the given runs, in the order of its newest run.
func Suites(runs []model.E2ERunSummary) []model.E2ESuiteStat {
	type key struct{ repo, framework string }
	type acc struct {
		stat  model.E2ESuiteStat
		rates rates
	}
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b model.E2ERunSummary) int { return b.At.Compare(a.At) })
	index := map[key]*acc{}
	var order []*acc
	for _, r := range runs {
		k := key{r.Repo, r.Framework}
		a := index[k]
		if a == nil {
			a = &acc{stat: model.E2ESuiteStat{Repo: r.Repo, Framework: r.Framework, LastOutcome: runOutcome(r.Totals), LastAt: r.At, LastRunID: r.RunID, LastAttempt: r.RunAttempt}}
			index[k] = a
			order = append(order, a)
		}
		if a.stat.Tests == nil && !r.Partial {
			a.stat.Tests = ptr(r.Totals.Tests + r.Carried)
		}
		a.rates.add(r)
	}
	out := make([]model.E2ESuiteStat, 0, len(order))
	for _, a := range order {
		s := a.stat
		s.Runs, s.Failed = a.rates.runs, a.rates.runs-a.rates.clean
		s.FailureRate = rate(s.Failed, s.Runs)
		if a.rates.telling > 0 {
			s.Flaky, s.FlakyRate = ptr(a.rates.flaky), ptr(rate(a.rates.flaky, a.rates.telling))
		}
		s.P50MS, s.P95MS = percentiles(a.rates.durations)
		out = append(out, s)
	}
	return out
}

func runOutcome(t model.E2ETotals) model.E2EOutcome {
	switch {
	case t.Failed > 0:
		return model.E2EFailed
	case orZero(t.Flaky) > 0:
		return model.E2EFlaky
	case t.Passed > 0:
		return model.E2EPassed
	}
	return model.E2ESkipped
}

// SortSuites orders a ranking of suites.
func SortSuites(list []model.E2ESuiteStat, sort string) {
	slices.SortFunc(list, less(sort, func(s model.E2ESuiteStat) int64 { return orZero(s.P95MS) },
		func(s model.E2ESuiteStat) (int, float64) { return s.Failed, s.FailureRate },
		func(s model.E2ESuiteStat) (int, float64) { return orZero(s.Flaky), orZero(s.FlakyRate) },
		func(s model.E2ESuiteStat) string { return s.Repo + "\x00" + s.Framework }))
}
