package e2estats

import (
	"cmp"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	flakyWindow = 50
	flakyLeast  = 20
	flakyQuiet  = 20
)

// ChangeRuns is how many runs of the default branch Change needs to know.
const ChangeRuns = 200

// Change compares the default branch without and with the results of rec. Runs and facts are what was stored before, newest first; facts hold at least
// the tests of Asked. Only a test that ran and failed in this attempt can have become broken; one that ignored accepts never does and is never flaky.
func Change(rec model.E2ERecord, runs []model.E2ERunSummary, facts []model.E2ETestFact, ignored func(model.E2ETest) bool) model.E2EChange {
	past := map[string][]*model.E2ETestFact{}
	for i := range facts {
		f := &facts[i]
		past[f.Test.ID] = append(past[f.Test.ID], f)
	}
	runs = withoutFlaky(runs, past, idsOf(rec, ignored))
	out := model.E2EChange{At: rec.At, Working: map[string]bool{}, Before: flakyShares(runs), After: flakyShares(withRun(runs, rec, ignored))}
	for _, r := range rec.Runs {
		for _, t := range r.Run.Tests {
			own, here := t.Own()
			switch {
			case !here:
			case ignored != nil && ignored(t), ran(t.Outcome) && t.Outcome != model.E2EFailed:
				out.Working[t.ID] = true
			case own.Outcome == model.E2EFailed:
				if since, is := becameBroken(past[t.ID], model.E2ETestFact{RefClass: rec.RefClass, Result: rec.Result(t)}); is {
					out.Broke = append(out.Broke, model.E2EBroken{Framework: r.Run.Framework, Test: t, Since: since})
				}
			}
		}
	}
	slices.SortStableFunc(out.Broke, func(a, b model.E2EBroken) int {
		return cmp.Or(cmp.Compare(a.Test.Spec, b.Test.Spec), slices.Compare(a.Test.TitlePath, b.Test.TitlePath), cmp.Compare(a.Test.Project, b.Test.Project))
	})
	return out
}

func becameBroken(past []*model.E2ETestFact, now model.E2ETestFact) (model.E2EResult, bool) {
	if broken(past, model.RefDefault) {
		return model.E2EResult{}, false
	}
	all := slices.DeleteFunc(slices.Clone(past), func(f *model.E2ETestFact) bool { return keyOf(*f) == keyOf(now) })
	all = append(all, &now)
	slices.SortStableFunc(all, func(a, b *model.E2ETestFact) int {
		return cmp.Or(b.Result.At.Compare(a.Result.At), cmp.Compare(b.Result.RunID, a.Result.RunID), cmp.Compare(b.Result.RunAttempt, a.Result.RunAttempt))
	})
	return brokenSince(all, model.RefDefault)
}

func withRun(runs []model.E2ERunSummary, rec model.E2ERecord, ignored func(model.E2ETest) bool) []model.E2ERunSummary {
	all := slices.DeleteFunc(slices.Clone(runs), func(r model.E2ERunSummary) bool { return r.RunID == rec.Ref.ID && r.RunAttempt == rec.Ref.Attempt })
	for _, r := range rec.Runs {
		s := rec.Summary(r.Run)
		if s.OnlyKept() {
			continue
		}
		if n := ignoredFlaky(r, ignored); n > 0 && s.Totals.Flaky != nil {
			s.Totals.Flaky = ptr(max(0, *s.Totals.Flaky-n))
		}
		all = append(all, s)
	}
	slices.SortStableFunc(all, func(a, b model.E2ERunSummary) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.RunID, a.RunID), cmp.Compare(b.RunAttempt, a.RunAttempt))
	})
	return all
}

// Asked returns the ids of the tests whose past Change needs: the ones that failed in rec and the ones that ignored accepts.
func Asked(rec model.E2ERecord, ignored func(model.E2ETest) bool) []string {
	return idsOf(rec, func(t model.E2ETest) bool {
		own, here := t.Own()
		return here && own.Outcome == model.E2EFailed || ignored != nil && ignored(t)
	})
}

func idsOf(rec model.E2ERecord, take func(model.E2ETest) bool) []string {
	var out []string
	for _, r := range rec.Runs {
		for _, t := range r.Run.Tests {
			if take != nil && take(t) {
				out = append(out, t.ID)
			}
		}
	}
	return out
}

func withoutFlaky(runs []model.E2ERunSummary, past map[string][]*model.E2ETestFact, tests []string) []model.E2ERunSummary {
	less := map[runKey]int{}
	for _, id := range tests {
		for _, f := range past[id] {
			if f.Result.Outcome == model.E2EFlaky {
				less[keyOf(*f)]++
			}
		}
	}
	if len(less) == 0 {
		return runs
	}
	runs = slices.Clone(runs)
	for i := range runs {
		if n := less[runKey{runs[i].RunID, runs[i].RunAttempt}]; n > 0 && runs[i].Totals.Flaky != nil {
			runs[i].Totals.Flaky = ptr(max(0, *runs[i].Totals.Flaky-n))
		}
	}
	return runs
}

func ignoredFlaky(r model.E2ERunRecord, ignored func(model.E2ETest) bool) int {
	n := 0
	for i := range r.Run.Tests {
		t := &r.Run.Tests[i]
		if own, here := t.Own(); here && own.Outcome == model.E2EFlaky && ignored != nil && ignored(*t) {
			n++
		}
	}
	return n
}

// WorstFlaky ranks the tests that were flaky in at least one run and are not in quarantine, the ones flaky in most runs first.
func WorstFlaky(repo string, facts []model.E2ETestFact, aside model.Quarantine) []model.E2ETestStat {
	list := slices.DeleteFunc(Tests(repo, facts, aside), func(t model.E2ETestStat) bool { return orZero(t.Flaky) == 0 || t.Quarantined })
	slices.SortStableFunc(list, func(a, b model.E2ETestStat) int {
		return cmp.Or(cmp.Compare(*b.Flaky, *a.Flaky), cmp.Compare(a.Spec, b.Spec), slices.Compare(a.TitlePath, b.TitlePath), cmp.Compare(a.Project, b.Project))
	})
	return list
}

func flakyShares(runs []model.E2ERunSummary) []model.E2EFlakyShare {
	var telling []int
	for _, r := range runs {
		if r.Totals.Flaky != nil {
			telling = append(telling, min(1, *r.Totals.Flaky))
		}
	}
	var out []model.E2EFlakyShare
	for i := 0; i < flakyQuiet && len(telling)-i >= flakyLeast; i++ {
		share := model.E2EFlakyShare{}
		for _, flaky := range telling[i:min(len(telling), i+flakyWindow)] {
			share.Flaky += flaky
			share.Runs++
		}
		out = append(out, share)
	}
	return out
}
