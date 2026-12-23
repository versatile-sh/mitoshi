package e2estats

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var at = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func fact(run int64, sha, ref, id, project string, o model.E2EOutcome, retries *int) model.E2ETestFact {
	t := &model.E2ETestName{ID: id, Spec: "a.spec.ts", Project: project, TitlePath: []string{"adds"}}
	return model.E2ETestFact{Framework: "playwright", RefClass: ref, Test: t, Result: model.E2EResult{
		RunID: run, RunAttempt: 1, SHA: sha, At: at.Add(time.Duration(run) * time.Hour), Outcome: o, DurationMS: ptr(run * 100), Retries: retries,
	}}
}

func TestRankingKeepsTheTwoFlakySignsAndUnknownsApart(t *testing.T) {
	t.Parallel()
	zero := 0
	facts := []model.E2ETestFact{
		fact(5, "e", "default", "a", "chromium", model.E2EFailed, &zero),
		fact(4, "d", "default", "a", "chromium", model.E2EFailed, &zero),
		fact(4, "d", "default", "a", "chromium", model.E2EPassed, &zero),
		fact(3, "c", "default", "a", "chromium", model.E2EFlaky, &zero),
		fact(2, "b", "default", "a", "chromium", model.E2ESkipped, &zero),
		fact(5, "e", "default", "b", "firefox", model.E2EPassed, nil),
	}
	facts[2].Result.RunAttempt = 2
	facts[5].Test.TitlePath = []string{"pays"}
	got := Tests("o/r", facts, model.NewQuarantine([]model.QuarantineEntry{{Suite: "a.spec.ts", Name: "pays"}}, at))
	a, b := got[0], got[1]
	if a.Runs != 5 || a.Failed != 2 || a.Skipped != 1 || *a.Flaky != 1 || a.MixedCommits != 1 || a.FailureRate != 0.5 || *a.FlakyRate != 0.25 {
		t.Errorf("a = %+v", a)
	}
	if b.Flaky != nil || b.FlakyRate != nil || !b.Quarantined || b.MixedCommits != 0 {
		t.Errorf("a test read from JUnit cannot be called stable: %+v", b)
	}
	SortTests(got, SortFlaky)
	if got[0].ID != "a" {
		t.Error("the flaky test must come first")
	}
}

func TestARankingHoldsOnlyTestsWithTheFigureThatOrdersIt(t *testing.T) {
	t.Parallel()
	one, ms := 1, int64(100)
	broken, known := model.E2ETestStat{Failed: 2, LastOutcome: model.E2EFailed}, model.E2ETestStat{Failed: 1, LastOutcome: model.E2EFailed}
	known.Quarantined, known.P95MS = true, &ms
	mended, never := model.E2ETestStat{Failed: 1, LastOutcome: model.E2EPassed}, model.E2ETestStat{Flaky: &one, LastOutcome: model.E2EFlaky}
	for sort, want := range map[string]int{SortAll: 4, SortSlowest: 1, SortFailing: 3, SortFlaky: 1} {
		list := slices.DeleteFunc([]model.E2ETestStat{broken, known, mended, never}, func(s model.E2ETestStat) bool { return !Ranks(s, sort) })
		if len(list) != want {
			t.Errorf("%s holds %d tests, want %d", sort, len(list), want)
		}
		if got := *Failing(list); sort == SortFailing && got != (model.E2EFailing{Still: 1, Quarantined: 1}) {
			t.Errorf("a test set aside must not count as still failing: %+v", got)
		}
	}
	if ValidSort(SortAll) || !ValidSort(SortFailing) {
		t.Error("only the tests have an order that holds every one")
	}
}

func TestBrokenNeedsTwoFailuresAfterAPassOnTheDefaultBranch(t *testing.T) {
	t.Parallel()
	const f, p, s = model.E2EFailed, model.E2EPassed, model.E2ESkipped
	for name, c := range map[string]struct {
		ref      string
		outcomes []model.E2EOutcome
		want     bool
	}{
		"two after a pass": {"default", []model.E2EOutcome{f, s, f, p}, true},
		"one failure":      {"default", []model.E2EOutcome{f, p}, false},
		"always failed":    {"default", []model.E2EOutcome{f, f, f}, false},
		"passes again":     {"default", []model.E2EOutcome{p, f, f, p}, false},
		"pull requests":    {"pr", []model.E2EOutcome{f, f, p}, false},
	} {
		var facts []model.E2ETestFact
		for i, o := range c.outcomes {
			facts = append(facts, fact(int64(9-i), "", c.ref, "a", "", o, nil))
		}
		if got := Tests("o/r", facts, model.Quarantine{})[0].Broken; got != c.want {
			t.Errorf("%s: broken = %v", name, got)
		}
	}
}

func TestAnnotateSaysNewKnownOrUnknown(t *testing.T) {
	t.Parallel()
	tests := []*model.E2ETest{
		{ID: "new", Outcome: model.E2EFailed}, {ID: "known", Outcome: model.E2EFailed}, {ID: "first", Outcome: model.E2EFailed}, {ID: "fine", Outcome: model.E2EPassed},
	}
	base := []model.E2ETestFact{
		fact(9, "x", "default", "first", "", model.E2EPassed, nil),
		fact(8, "x", "default", "new", "", model.E2ESkipped, nil), fact(7, "x", "default", "new", "", model.E2EPassed, nil), fact(6, "x", "default", "new", "", model.E2EFailed, nil),
		fact(8, "x", "default", "known", "", model.E2EFailed, nil), fact(7, "x", "default", "known", "", model.E2EFailed, nil), fact(6, "x", "default", "known", "", model.E2EPassed, nil),
	}
	commit := []model.E2ETestFact{fact(8, "x", "pr", "fine", "", model.E2EFailed, nil), fact(9, "x", "pr", "known", "", model.E2EPassed, nil)}
	Annotate(model.RunRef{ID: 9, Attempt: 1}, tests, base, commit)
	if tests[0].Failure != model.E2EFailureNew || tests[1].Failure != model.E2EFailureKnown || tests[2].Failure != model.E2EFailureUnknown || tests[3].Failure != "" {
		t.Errorf("failures = %q %q %q %q", tests[0].Failure, tests[1].Failure, tests[2].Failure, tests[3].Failure)
	}
	if !tests[1].Broken || tests[0].Broken {
		t.Error("only the test that failed twice is broken")
	}
	if !slices.Equal(tests[3].FlakyReasons, []string{model.E2EFlakyCommit}) || tests[3].Outcome != model.E2EPassed || len(tests[1].FlakyReasons) != 0 {
		t.Errorf("reasons = %v %v; the run itself must not count as another run", tests[3].FlakyReasons, tests[1].FlakyReasons)
	}
}

func TestARerunIsNoHistoryOfItself(t *testing.T) {
	t.Parallel()
	first := fact(9, "x", model.RefDefault, "a", "", model.E2EFailed, nil)
	earlier := fact(8, "w", model.RefDefault, "a", "", model.E2EPassed, nil)
	again := model.E2ETest{ID: "a", Outcome: model.E2EFailed}
	Annotate(model.RunRef{ID: 9, Attempt: 2}, []*model.E2ETest{&again}, []model.E2ETestFact{first, earlier}, []model.E2ETestFact{first})
	if again.Failure != model.E2EFailureNew {
		t.Errorf("failure = %q, the first attempt of the same run is no earlier result", again.Failure)
	}
	passes := model.E2ETest{ID: "a", Outcome: model.E2EPassed}
	Annotate(model.RunRef{ID: 9, Attempt: 2}, []*model.E2ETest{&passes}, nil, []model.E2ETestFact{first})
	if !slices.Contains(passes.FlakyReasons, model.E2EFlakyCommit) {
		t.Error("the first attempt still shows that the commit has both results")
	}
}

func TestNoAttemptOfARunIsAnEarlierResultOfIt(t *testing.T) {
	t.Parallel()
	first, second := fact(9, "", "default", "a", "", model.E2EFailed, nil), fact(9, "", "default", "a", "", model.E2EPassed, nil)
	second.Result.RunAttempt = 2
	base := []model.E2ETestFact{second, first, fact(8, "", "default", "a", "", model.E2EPassed, nil), fact(7, "", "default", "a", "", model.E2EFailed, nil)}
	for name, x := range map[string]struct {
		attempt int
		test    model.E2ETest
		base    []model.E2ETestFact
		want    string
	}{
		"a kept failure":        {2, model.E2ETest{FromAttempt: 1}, base[1:], model.E2EFailureNew},
		"failed again":          {3, model.E2ETest{}, base, model.E2EFailureNew},
		"failed before the run": {2, model.E2ETest{FromAttempt: 1}, []model.E2ETestFact{first, base[3]}, model.E2EFailureKnown},
		"the only run":          {2, model.E2ETest{}, base[1:2], model.E2EFailureUnknown},
	} {
		x.test.ID, x.test.Outcome = "a", model.E2EFailed
		if Annotate(model.RunRef{ID: 9, Attempt: x.attempt}, []*model.E2ETest{&x.test}, x.base, nil); x.test.Failure != x.want || x.test.Broken {
			t.Errorf("%s = %q, broken %v, want %q", name, x.test.Failure, x.test.Broken, x.want)
		}
	}
}

func TestAPassOnOneMachineIsNoSignAgainstAFailureKeptByAnother(t *testing.T) {
	t.Parallel()
	for _, kept := range []bool{true, false} {
		failed, again := fact(9, "x", "pr", "a", "", model.E2EFailed, nil), fact(9, "x", "pr", "a", "", model.E2EPassed, nil)
		again.Result.RunAttempt, again.KeptFailure = 2, kept
		if s := Tests("o/r", []model.E2ETestFact{again, failed}, model.Quarantine{})[0]; (s.MixedCommits == 0) != kept || s.Runs != 2 || s.Failed != 1 {
			t.Errorf("kept %v: %+v", kept, s)
		}
		first := &model.E2ETest{ID: "a", Outcome: model.E2EFailed}
		if Annotate(model.RunRef{ID: 9, Attempt: 1}, []*model.E2ETest{first}, nil, []model.E2ETestFact{again, failed}); (len(first.FlakyReasons) == 0) != kept {
			t.Errorf("kept %v: reasons on the page of the first attempt = %v", kept, first.FlakyReasons)
		}
	}
}

func TestSpecsAndHistory(t *testing.T) {
	t.Parallel()
	zero := 0
	facts := []model.E2ETestFact{
		fact(3, "c", "default", "a", "chromium", model.E2EFailed, &zero), fact(3, "c", "default", "b", "firefox", model.E2EPassed, &zero),
		fact(2, "b", "default", "a", "chromium", model.E2EFailed, &zero), fact(1, "a", "default", "a", "chromium", model.E2EPassed, &zero),
	}
	specs := Specs("o/r", facts)
	if s := specs[0]; len(specs) != 1 || s.Runs != 3 || s.Failed != 2 || s.Tests != 2 || *s.P95MS != 600 || s.LastOutcome != model.E2EFailed || len(s.Projects) != 2 {
		t.Errorf("specs = %+v", specs)
	}
	h, ok := History("o/r", "a", facts, 2)
	if !ok || len(h.Results) != 2 || !h.Truncated || h.FirstFailing == nil || h.FirstFailing.RunID != 2 || len(h.Projects) != 2 || h.Test.ID != "a" {
		t.Errorf("history = %+v", h)
	}
	if h, _ := History("o/r", "b", facts, 2); h.FirstFailing != nil {
		t.Error("a passing test has no failing streak")
	}
	if _, ok := History("o/r", "zzz", facts, 2); ok {
		t.Error("an unknown test has no history")
	}
}

func TestAnUnknownDurationIsInNoMedian(t *testing.T) {
	t.Parallel()
	facts := []model.E2ETestFact{
		fact(4, "d", "default", "never timed", "", model.E2EFailed, nil), fact(3, "c", "default", "a", "", model.E2EFailed, nil),
		fact(2, "b", "default", "a", "", model.E2EPassed, nil), fact(1, "a", "default", "a", "", model.E2EPassed, nil),
	}
	facts[0].Result.DurationMS, facts[1].Result.DurationMS = nil, nil
	tests, specs := Tests("o/r", facts, model.Quarantine{}), Specs("o/r", facts)
	if s := tests[0]; s.P50MS != nil || s.P95MS != nil || s.Runs != 1 || s.FailureRate != 1 {
		t.Errorf("never timed = %+v", s)
	}
	if s := tests[1]; *s.P50MS != 100 || *s.P95MS != 200 || s.Runs != 3 || s.FailureRate != 0.3333 {
		t.Errorf("timed in two of three runs = %+v", s)
	}
	if s := specs[0]; *s.P50MS != 100 || *s.P95MS != 200 || s.Runs != 4 || s.FailureRate != 0.5 {
		t.Errorf("spec = %+v", s)
	}
	SortTests(tests, SortSlowest)
	if tests[1].ID != "never timed" {
		t.Error("a test that was never timed is last by duration")
	}
}

func TestFleetNeverTurnsUnknownIntoZero(t *testing.T) {
	t.Parallel()
	one, ms := 1, int64(1000)
	runs := []model.E2ERunSummary{
		{At: at, Totals: model.E2ETotals{Tests: 2, Passed: 1, Flaky: &one, NotRun: &one}, DurationMS: &ms},
		{At: at.Add(24 * time.Hour), Totals: model.E2ETotals{Tests: 1, Failed: 1}, Limited: true},
	}
	f := Fleet(runs, Daily)
	if *f.Totals.Flaky != 1 || *f.Totals.NotRun != 1 || *f.PassRate != 0.5 || *f.FlakyRate != 1 || *f.P50MS != 1000 || one != 1 {
		t.Errorf("fleet = %+v", f)
	}
	if none := Fleet(runs[1:], Daily).Totals; none.Flaky != nil || none.NotRun != nil {
		t.Errorf("no run could tell, and the sum is %+v", none)
	}
	if len(f.Trend) != 2 || f.Trend[1].FlakyRate != nil || f.Trend[1].P50MS != nil || !f.Runs[0].Limited {
		t.Errorf("trend = %+v", f.Trend)
	}
	if e := Fleet(nil, Daily); e.PassRate != nil || e.Runs == nil {
		t.Errorf("empty = %+v", e)
	}
}

func TestTimelineLanes(t *testing.T) {
	t.Parallel()
	attempt := func(shard, slot int, offset time.Duration) model.E2EAttempt {
		return model.E2EAttempt{Shard: shard, Parallel: &slot, StartedAt: ptr(at.Add(offset)), DurationMS: ptr(int64(500)), Status: "passed"}
	}
	details := []model.E2ETestDetail{{Framework: "playwright", Attempts: []model.E2EAttempt{attempt(2, 0, time.Second), attempt(1, 1, 0), attempt(1, 0, time.Second), {Status: "skipped"}}}}
	report := model.E2ERunReport{Runs: []model.E2ERun{{Framework: "playwright", Shards: &model.E2EShards{Missing: []int{3}}}}}
	got := Timeline(report, details)
	for i, want := range []int{2, 1, 0} {
		if s := got.Lanes[i].Spans[0]; s.Attempt != want || s.Retry != 0 {
			t.Errorf("bar of lane %q = attempt %d, retry %d; want attempt %d", got.Lanes[i].ID, s.Attempt, s.Retry, want)
		}
	}
	if len(got.Lanes) != 3 || got.Lanes[0].ID != "playwright-1--0" || got.Lanes[0].Spans[0].OffsetMS != 1000 || got.DurationMS != 1500 || !slices.Equal(got.MissingShards, []int{3}) || got.Unit != "test" {
		t.Errorf("timeline = %+v", got)
	}
	spec := func(name string, offset time.Duration) model.E2ESpec {
		return model.E2ESpec{Path: name, StartedAt: ptr(at.Add(offset)), DurationMS: 1000}
	}
	cy := Timeline(model.E2ERunReport{Runs: []model.E2ERun{{Framework: "cypress", Specs: []model.E2ESpec{spec("a", 0), spec("b", 500*time.Millisecond), spec("c", time.Second)}}}}, nil)
	if cy.Unit != "spec" || len(cy.Lanes) != 2 || len(cy.Lanes[0].Spans) != 2 || cy.Lanes[0].Parallel != nil {
		t.Errorf("specs = %+v", cy)
	}
	a, b := spec("a", 0), spec("b", 5*time.Second)
	a.Shards, b.Shards = []int{1}, []int{2}
	cy = Timeline(model.E2ERunReport{Runs: []model.E2ERun{{Framework: "cypress", Specs: []model.E2ESpec{a, b}}}}, nil)
	if len(cy.Lanes) != 2 || cy.Lanes[1].Label != "Shard 2" || cy.Lanes[1].Shard != 2 {
		t.Errorf("specs of named shards = %+v", cy.Lanes)
	}
	a.Runs = []model.E2ESpecRun{{Machine: "m-10", Shard: 2, StartedAt: at, DurationMS: 1000}, {Machine: "m-9", Shard: 2, StartedAt: at, DurationMS: 1000, Failed: true}}
	cy = Timeline(model.E2ERunReport{Runs: []model.E2ERun{{Framework: "cypress", Specs: []model.E2ESpec{a, b}}}}, nil)
	var labels []string
	for _, l := range cy.Lanes {
		labels = append(labels, l.Machine+": "+l.Label+" "+l.Spans[0].Status)
	}
	if !slices.Equal(labels, []string{": Shard 2 passed", "m-9: Shard 2, machine 2 failed", "m-10: Shard 2, machine 3 passed"}) {
		t.Errorf("specs of several machines = %q", labels)
	}
	if none := Timeline(model.E2ERunReport{Runs: []model.E2ERun{{Framework: "playwright"}}}, nil); !none.Unavailable || none.StartedAt != nil {
		t.Errorf("a report without times has no timeline: %+v", none)
	}
}

func TestTimelineCutsLanesAndSaysSo(t *testing.T) {
	t.Parallel()
	d := model.E2ETestDetail{Framework: "playwright"}
	for slot := range maxLanes + 3 {
		d.Attempts = append(d.Attempts, model.E2EAttempt{Parallel: &slot, StartedAt: &at, DurationMS: ptr(int64(1)), Status: "passed"})
	}
	if got := Timeline(model.E2ERunReport{}, []model.E2ETestDetail{d}); len(got.Lanes) != maxLanes || got.Truncated != 3 {
		t.Errorf("%d lanes, %d cut", len(got.Lanes), got.Truncated)
	}
}

func TestASpecWithVeryManyProjectsIsRankedAtOnce(t *testing.T) {
	const projects, runs = 5000, 10
	var facts []model.E2ETestFact
	for run := range int64(runs) {
		for p := range projects {
			name := strings.Repeat("p", 500) + strconv.Itoa(p)
			facts = append(facts, fact(runs-run, "a", "default", name, name, model.E2EPassed, nil))
		}
	}
	start := time.Now()
	got := Specs("o/r", facts)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("%d projects took %v", projects, took)
	}
	if len(got) != 1 || len(got[0].Projects) != projects || !slices.IsSorted(got[0].Projects) || got[0].Tests != projects || got[0].Runs != runs {
		t.Errorf("%d specs", len(got))
	}
}
