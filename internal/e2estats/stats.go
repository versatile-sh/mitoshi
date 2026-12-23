// Package e2estats computes the rankings, histories, failure states and timeline of stored browser test results; it does no I/O.
package e2estats

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/flaky"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// The orders of a ranking; SortAll holds every test, the ones that fail most first.
const (
	SortAll     = "all"
	SortSlowest = "slowest"
	SortFailing = "failing"
	SortFlaky   = "flaky"
)

// ValidSort reports whether s names an order that files and suites have too, which is every one but SortAll.
func ValidSort(s string) bool { return s == SortSlowest || s == SortFailing || s == SortFlaky }

func rate(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	return math.Round(float64(part)/float64(whole)*10000) / 10000
}

func rank(sorted []int64, p float64) *int64 {
	if len(sorted) == 0 {
		return nil
	}
	return ptr(sorted[min(len(sorted), max(1, int(math.Ceil(p*float64(len(sorted))))))-1])
}

func percentiles(v []int64) (p50, p95 *int64) {
	slices.Sort(v)
	return rank(v, 0.5), rank(v, 0.95)
}

func ptr[T any](v T) *T { return &v }

func addTotals(sum *model.E2ETotals, t model.E2ETotals) {
	sum.Tests += t.Tests
	sum.Passed += t.Passed
	sum.Failed += t.Failed
	sum.Skipped += t.Skipped
	sum.Flaky, sum.NotRun = addKnown(sum.Flaky, t.Flaky), addKnown(sum.NotRun, t.NotRun)
}

func addKnown(sum, v *int) *int {
	switch {
	case v == nil:
		return sum
	case sum == nil:
		return ptr(*v)
	}
	return ptr(*sum + *v)
}

type rates struct {
	runs, clean, telling, flaky int
	durations                   []int64
	totals                      model.E2ETotals
}

func (r *rates) add(run model.E2ERunSummary) {
	addTotals(&r.totals, run.Totals)
	r.runs++
	if run.Totals.Failed == 0 {
		r.clean++
	}
	if run.Totals.Flaky != nil {
		r.telling++
		if *run.Totals.Flaky > 0 {
			r.flaky++
		}
	}
	if run.DurationMS != nil {
		r.durations = append(r.durations, *run.DurationMS)
	}
}

func (r *rates) values() (pass, flakyShare *float64, p50, p95 *int64) {
	if r.runs > 0 {
		pass = ptr(rate(r.clean, r.runs))
	}
	if r.telling > 0 {
		flakyShare = ptr(rate(r.flaky, r.telling))
	}
	p50, p95 = percentiles(r.durations)
	return pass, flakyShare, p50, p95
}

// The steps of a trend, counted in UTC.
const (
	Hourly = time.Hour
	Daily  = 24 * time.Hour
)

// Fleet totals the given runs, newest first, with one trend point per step that had runs.
func Fleet(runs []model.E2ERunSummary, step time.Duration) model.E2EFleet {
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b model.E2ERunSummary) int { return b.At.Compare(a.At) })
	out := model.E2EFleet{Runs: runs, RunCount: len(runs), Trend: []model.E2ETrendPoint{}}
	if out.Runs == nil {
		out.Runs = []model.E2ERunSummary{}
	}
	all, steps := &rates{}, map[time.Time]*rates{}
	for _, r := range runs {
		all.add(r)
		at := r.At.UTC().Truncate(step)
		if steps[at] == nil {
			steps[at] = &rates{}
		}
		steps[at].add(r)
	}
	out.Totals = all.totals
	out.PassRate, out.FlakyRate, out.P50MS, out.P95MS = all.values()
	size := sizes(runs, step)
	for at, d := range steps {
		p := model.E2ETrendPoint{Day: at.Format(time.DateOnly), At: at, Runs: d.runs, FailedRuns: d.runs - d.clean, Totals: d.totals}
		p.PassRate, p.FlakyRate, p.P50MS, p.P95MS = d.values()
		p.Tests, p.Specs = size[at].medians()
		out.Trend = append(out.Trend, p)
	}
	slices.SortFunc(out.Trend, func(a, b model.E2ETrendPoint) int { return a.At.Compare(b.At) })
	return out
}

// Read drops the runs older than the oldest one that gave facts, so that a ranking counts only the runs it was computed from; both are newest first.
func Read(runs []model.E2ERunSummary, facts []model.E2ETestFact) []model.E2ERunSummary {
	if len(facts) == 0 {
		return nil
	}
	oldest := facts[len(facts)-1].Result
	for i := len(runs) - 1; i >= 0; i-- {
		if runs[i].RunID == oldest.RunID && runs[i].RunAttempt == oldest.RunAttempt {
			return runs[:i+1]
		}
	}
	return runs
}

// Cover counts what the runs of a window could not tell.
func Cover(repos int, runs []model.E2ERunSummary, truncated bool, perRepo int, stored bool) model.E2ECoverage {
	c := model.E2ECoverage{Repos: repos, Runs: len(runs), Truncated: truncated, RunsPerRepo: perRepo, StoredHistory: stored}
	for _, r := range runs {
		if r.Limited {
			c.RunsLimited++
		}
		if r.Shards != nil && len(r.Shards.Missing) > 0 {
			c.RunsMissing++
		}
	}
	return c
}

func ran(o model.E2EOutcome) bool { return o != model.E2ESkipped && o != model.E2ENotRun }

type runKey struct {
	id      int64
	attempt int
}

func keyOf(f model.E2ETestFact) runKey { return runKey{f.Result.RunID, f.Result.RunAttempt} }

// Tests ranks each test of each project. Facts of one repository must be newest first; aside has the tests of it that are in quarantine.
func Tests(repo string, facts []model.E2ETestFact, aside model.Quarantine) []model.E2ETestStat {
	index := map[string][]*model.E2ETestFact{}
	var order []string
	for i := range facts {
		f := &facts[i]
		if _, seen := index[f.Test.ID]; !seen {
			order = append(order, f.Test.ID)
		}
		index[f.Test.ID] = append(index[f.Test.ID], f)
	}
	out := make([]model.E2ETestStat, 0, len(order))
	for _, id := range order {
		s := testStat(repo, index[id])
		s.Quarantine = aside.Of(s.Spec, s.TitlePath)
		s.Quarantined = s.Quarantine.Holds()
		out = append(out, s)
	}
	return out
}

func testStat(repo string, facts []*model.E2ETestFact) model.E2ETestStat {
	last := facts[0]
	s := model.E2ETestStat{
		Repo: repo, Framework: last.Framework, ID: last.Test.ID, Spec: last.Test.Spec, Project: last.Test.Project, TitlePath: last.Test.TitlePath,
		Runs: len(facts), LastOutcome: last.Result.Outcome, LastAt: last.Result.At, LastRunID: last.Result.RunID, LastAttempt: last.Result.RunAttempt,
		Broken: broken(facts, model.RefDefault),
	}
	counted, telling, flakyRuns := 0, 0, 0
	var durations []int64
	commits := map[string]*flaky.Tally{}
	for _, f := range facts {
		if !ran(f.Result.Outcome) {
			s.Skipped++
			continue
		}
		counted++
		if f.Result.DurationMS != nil {
			durations = append(durations, *f.Result.DurationMS)
		}
		failed := f.Result.Outcome == model.E2EFailed
		if failed {
			s.Failed++
		}
		if f.Result.Retries != nil {
			telling++
			if f.Result.Outcome == model.E2EFlaky {
				flakyRuns++
			}
		}
		if f.Result.SHA != "" {
			if commits[f.Result.SHA] == nil {
				commits[f.Result.SHA] = &flaky.Tally{}
			}
			commits[f.Result.SHA].Add(f.Result.RunID<<8|int64(f.Result.RunAttempt&0xff), "", 0, failed || f.KeptFailure)
		}
	}
	for _, c := range commits {
		if c.Mixed() {
			s.MixedCommits++
		}
	}
	s.FailureRate, s.Severity = rate(s.Failed, counted), severity(flakyRuns+s.MixedCommits, counted)
	if telling > 0 {
		s.Flaky, s.FlakyRate = &flakyRuns, ptr(rate(flakyRuns, telling))
	}
	s.P50MS, s.P95MS = percentiles(durations)
	return s
}

func broken(facts []*model.E2ETestFact, class string) bool {
	_, is := brokenSince(facts, class)
	return is
}

func brokenSince(facts []*model.E2ETestFact, class string) (first model.E2EResult, is bool) {
	streak := 0
	for _, f := range facts {
		switch {
		case (class != "" && f.RefClass != class) || !ran(f.Result.Outcome):
		case f.Result.Outcome == model.E2EFailed:
			streak++
			first = f.Result
		default:
			return first, streak >= 2
		}
	}
	return model.E2EResult{}, false
}

func less[T any](sort string, p95 func(T) int64, failed func(T) (int, float64), flakyOf func(T) (int, float64), name func(T) string) func(a, b T) int {
	return func(a, b T) int {
		order := 0
		switch sort {
		case SortSlowest:
			order = cmp.Compare(p95(b), p95(a))
		case SortFlaky:
			an, ar := flakyOf(a)
			bn, br := flakyOf(b)
			order = cmp.Or(cmp.Compare(bn, an), cmp.Compare(br, ar))
		default:
			an, ar := failed(a)
			bn, br := failed(b)
			order = cmp.Or(cmp.Compare(bn, an), cmp.Compare(br, ar))
		}
		return cmp.Or(order, cmp.Compare(p95(b), p95(a)), cmp.Compare(name(a), name(b)))
	}
}

func orZero[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// SortTests orders a ranking; quarantined tests go last except when sorted by duration.
func SortTests(list []model.E2ETestStat, sort string) {
	by := less(sort, func(s model.E2ETestStat) int64 { return orZero(s.P95MS) },
		func(s model.E2ETestStat) (int, float64) { return s.Failed, s.FailureRate },
		func(s model.E2ETestStat) (int, float64) { return orZero(s.Flaky) + s.MixedCommits, orZero(s.FlakyRate) },
		func(s model.E2ETestStat) string {
			return s.Repo + "\x00" + s.Spec + "\x00" + s.Project + "\x00" + strings.Join(s.TitlePath, "\x00")
		})
	slices.SortFunc(list, func(a, b model.E2ETestStat) int {
		if sort != SortSlowest && a.Quarantined != b.Quarantined {
			if a.Quarantined {
				return 1
			}
			return -1
		}
		return by(a, b)
	})
}

// IsFlaky reports whether a test has one of the two flaky signs in the window.
func IsFlaky(t model.E2ETestStat) bool { return orZero(t.Flaky) > 0 || t.MixedCommits > 0 }

// Ranks reports whether a ranking holds a test, which needs the figure that orders it: a failure, a flaky sign or a duration.
func Ranks(t model.E2ETestStat, sort string) bool {
	switch sort {
	case SortFailing:
		return t.Failed > 0
	case SortFlaky:
		return IsFlaky(t)
	case SortSlowest:
		return t.P95MS != nil
	default:
		return true
	}
}

// Failing counts the tests of a failing ranking that failed in their newest result too, and the ones set aside, which count for nothing else.
func Failing(list []model.E2ETestStat) *model.E2EFailing {
	out := &model.E2EFailing{}
	for _, t := range list {
		switch {
		case t.Quarantined:
			out.Quarantined++
		case t.LastOutcome == model.E2EFailed:
			out.Still++
		}
	}
	return out
}

// SortSpecs orders a ranking of spec files.
func SortSpecs(list []model.E2ESpecStat, sort string) {
	slices.SortFunc(list, less(sort, func(s model.E2ESpecStat) int64 { return orZero(s.P95MS) },
		func(s model.E2ESpecStat) (int, float64) { return s.Failed, s.FailureRate },
		func(s model.E2ESpecStat) (int, float64) { return orZero(s.Flaky), orZero(s.FlakyRate) },
		func(s model.E2ESpecStat) string { return s.Repo + "\x00" + s.Path }))
}

type specRun struct {
	failed, flaky, telling, ran, timed bool
	duration                           int64
}

// Specs ranks each spec file over all its projects; the duration of a run is the sum of its tests in that file.
func Specs(repo string, facts []model.E2ETestFact) []model.E2ESpecStat {
	type key struct{ framework, path string }
	type acc struct {
		stat            model.E2ESpecStat
		tests, projects map[string]bool
		order           []runKey
		runs            map[runKey]*specRun
	}
	index := map[key]*acc{}
	var order []key
	for _, f := range facts {
		k := key{f.Framework, f.Test.Spec}
		a := index[k]
		if a == nil {
			a = &acc{stat: model.E2ESpecStat{Repo: repo, Framework: k.framework, Path: k.path}, tests: map[string]bool{}, projects: map[string]bool{}, runs: map[runKey]*specRun{}}
			index[k] = a
			order = append(order, k)
		}
		a.tests[f.Test.ID], a.projects[f.Test.Project] = true, true
		r := a.runs[keyOf(f)]
		if r == nil {
			r = &specRun{}
			a.runs[keyOf(f)] = r
			a.order = append(a.order, keyOf(f))
			if len(a.order) == 1 {
				a.stat.LastAt = f.Result.At
			}
		}
		r.duration += orZero(f.Result.DurationMS)
		r.timed = r.timed || f.Result.DurationMS != nil
		r.ran = r.ran || ran(f.Result.Outcome)
		r.failed = r.failed || f.Result.Outcome == model.E2EFailed
		r.flaky = r.flaky || f.Result.Outcome == model.E2EFlaky
		r.telling = r.telling || f.Result.Retries != nil
	}
	out := make([]model.E2ESpecStat, 0, len(order))
	for _, k := range order {
		a := index[k]
		s := a.stat
		s.Projects = slices.Sorted(maps.Keys(a.projects))
		s.Tests, s.Runs = len(a.tests), len(a.order)
		telling, flakyRuns, counted := 0, 0, 0
		var durations []int64
		for i, rk := range a.order {
			r := a.runs[rk]
			if i == 0 {
				s.LastOutcome = specOutcome(*r)
			}
			if !r.ran {
				continue
			}
			counted++
			if r.timed {
				durations = append(durations, r.duration)
			}
			if r.failed {
				s.Failed++
			}
			if r.telling {
				telling++
				if r.flaky {
					flakyRuns++
				}
			}
		}
		s.FailureRate = rate(s.Failed, counted)
		if telling > 0 {
			s.Flaky, s.FlakyRate = &flakyRuns, ptr(rate(flakyRuns, telling))
		}
		s.P50MS, s.P95MS = percentiles(durations)
		out = append(out, s)
	}
	return out
}

func specOutcome(r specRun) model.E2EOutcome {
	switch {
	case r.failed:
		return model.E2EFailed
	case r.flaky:
		return model.E2EFlaky
	case r.ran:
		return model.E2EPassed
	}
	return model.E2ESkipped
}

// History returns the past of one test from its own facts and those of its siblings under other projects, newest first; false when it has none.
func History(repo, testID string, facts []model.E2ETestFact, limit int) (model.E2EHistory, bool) {
	out := model.E2EHistory{Repo: repo, Results: []model.E2EResult{}, Projects: Tests(repo, facts, model.Quarantine{})}
	slices.SortFunc(out.Projects, func(a, b model.E2ETestStat) int { return cmp.Compare(a.Project, b.Project) })
	i := slices.IndexFunc(out.Projects, func(s model.E2ETestStat) bool { return s.ID == testID })
	if i < 0 {
		return out, false
	}
	out.Test = out.Projects[i]
	streak := true
	for _, f := range facts {
		if f.Test.ID != testID {
			continue
		}
		if ran(f.Result.Outcome) {
			streak = streak && f.Result.Outcome == model.E2EFailed
			if streak {
				first := f.Result
				out.FirstFailing = &first
			}
		}
		if len(out.Results) < limit {
			out.Results = append(out.Results, f.Result)
		} else {
			out.Truncated = true
		}
	}
	return out, true
}

// Unjudged returns the tests that never ran in facts.
func Unjudged(tests []string, facts []model.E2ETestFact) []string {
	judged := map[string]bool{}
	for _, f := range facts {
		judged[f.Test.ID] = judged[f.Test.ID] || ran(f.Result.Outcome)
	}
	return slices.DeleteFunc(slices.Clone(tests), func(id string) bool { return judged[id] })
}

// Annotate compares the tests of one run with earlier results on its base branch and with other runs of the same commit, both newest first.
// It fills Failure and Broken of failed tests and adds the mixed-commit sign, which never changes the outcome. No attempt of the run is an earlier result.
func Annotate(ref model.RunRef, tests []*model.E2ETest, base, commit []model.E2ETestFact) {
	self := runKey{ref.ID, ref.Attempt}
	earlier := map[string][]*model.E2ETestFact{}
	for i := range base {
		f := &base[i]
		if l := earlier[f.Test.ID]; f.Result.RunID != ref.ID && (len(l) == 0 || l[len(l)-1].Result.RunID != f.Result.RunID) {
			earlier[f.Test.ID] = append(l, f)
		}
	}
	other := map[string]struct{ failed, passed bool }{}
	for _, f := range commit {
		if keyOf(f) == self || !ran(f.Result.Outcome) {
			continue
		}
		o, failed := other[f.Test.ID], f.KeptFailure || f.Result.Outcome == model.E2EFailed
		o.failed, o.passed = o.failed || failed, o.passed || !failed
		other[f.Test.ID] = o
	}
	for _, t := range tests {
		failed := t.Outcome == model.E2EFailed
		if o := other[t.ID]; ran(t.Outcome) && ((failed && o.passed) || (!failed && o.failed)) && !slices.Contains(t.FlakyReasons, model.E2EFlakyCommit) {
			t.FlakyReasons = append(slices.Clone(t.FlakyReasons), model.E2EFlakyCommit)
		}
		if !failed {
			continue
		}
		t.Failure = model.E2EFailureUnknown
		for _, f := range earlier[t.ID] {
			if !ran(f.Result.Outcome) {
				continue
			}
			t.Failure = model.E2EFailureNew
			if f.Result.Outcome == model.E2EFailed {
				t.Failure = model.E2EFailureKnown
			}
			break
		}
		t.Broken = broken(earlier[t.ID], "")
	}
}
