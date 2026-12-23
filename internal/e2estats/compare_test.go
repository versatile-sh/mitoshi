package e2estats

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func made(id string, o model.E2EOutcome) model.E2ETest {
	return model.E2ETest{ID: id, Spec: id + ".spec.ts", TitlePath: []string{id}, Outcome: o, Retries: ptr(0), DurationMS: ptr(int64(100))}
}

func side(tests []model.E2ETest, gaps ...string) Side {
	flakyTests := 0
	for _, t := range tests {
		if t.Outcome == model.E2EFlaky {
			flakyTests++
		}
	}
	return Side{Run: model.E2ERun{Framework: model.E2EPlaywright, Tests: tests, Totals: model.E2ETotals{Tests: len(tests), Flaky: &flakyTests}}, Gaps: append([]string{}, gaps...)}
}

func ids(d *model.E2EDelta) []string {
	if d == nil {
		return nil
	}
	out := []string{}
	for _, t := range d.Tests {
		out = append(out, t.ID)
	}
	return out
}

func want(t *testing.T, name string, d *model.E2EDelta, partial bool, tests ...string) {
	t.Helper()
	if d == nil {
		t.Errorf("%s is not available, want %v", name, tests)
		return
	}
	if d.Count != len(tests) || d.Partial != partial || !slices.Equal(ids(d), append([]string{}, tests...)) {
		t.Errorf("%s = %d %v partial %v, want %v partial %v", name, d.Count, ids(d), d.Partial, tests, partial)
	}
}

func unavailable(t *testing.T, lists map[string]*model.E2EDelta) {
	t.Helper()
	for name, d := range lists {
		if d != nil {
			t.Errorf("%s = %d %v, want not available", name, d.Count, ids(d))
		}
	}
}

func TestFixedNeedsTheTestToPassHere(t *testing.T) {
	t.Parallel()
	base := side([]model.E2ETest{
		made("passes", model.E2EFailed), made("skipped", model.E2EFailed), made("gone", model.E2EFailed), made("not run", model.E2EFailed),
		made("second try", model.E2EFailed), made("always passed", model.E2EPassed),
	})
	here := side([]model.E2ETest{
		made("passes", model.E2EPassed), made("skipped", model.E2ESkipped), made("not run", model.E2ENotRun), made("second try", model.E2EFlaky), made("always passed", model.E2EPassed),
	})
	got := Compare(here, &base, nil)
	want(t, "fixed", got.Failed.Fixed, false, "passes")
	want(t, "removed", got.Removed, false, "gone")
	want(t, "newly flaky", got.Flaky.New, false, "second try")
	if r := got.Failed.Fixed.Tests[0]; r.Outcome != model.E2EPassed || r.BaseOutcome != model.E2EFailed || *r.BaseDurationMS != 100 {
		t.Errorf("fixed row = %+v", r)
	}
	if r := got.Removed.Tests[0]; r.Outcome != "" || r.BaseOutcome != model.E2EFailed || r.DurationMS != nil {
		t.Errorf("removed row = %+v", r)
	}
}

func TestATestInQuarantineIsInNoOtherListOfFailures(t *testing.T) {
	t.Parallel()
	aside := func(m model.E2ETest, expired bool) model.E2ETest {
		m.Quarantine = &model.QuarantineEntry{Name: m.ID, Expired: expired}
		return m
	}
	state := func(m model.E2ETest, failure string) model.E2ETest {
		m.Failure = failure
		return m
	}
	base := side([]model.E2ETest{made("new", model.E2EPassed), made("aside", model.E2EPassed), made("over", model.E2EPassed), made("wobbly", model.E2EPassed), made("back", model.E2EFailed)})
	here := side([]model.E2ETest{
		state(made("new", model.E2EFailed), model.E2EFailureNew), state(aside(made("aside", model.E2EFailed), false), model.E2EFailureNew),
		state(aside(made("over", model.E2EFailed), true), model.E2EFailureNew), aside(made("wobbly", model.E2EFlaky), false), aside(made("back", model.E2EPassed), false),
	})
	got := Compare(here, &base, nil)
	want(t, "new", got.Failed.New, false, "new", "over")
	want(t, "quarantined", got.Failed.Quarantined, false, "aside")
	want(t, "fixed", got.Failed.Fixed, false, "back")
	want(t, "newly flaky", got.Flaky.New, false)
	want(t, "quarantined and flaky", got.Flaky.Quarantined, false, "wobbly")
	if r := got.Failed.Quarantined.Tests[0]; r.Failure != model.E2EFailureNew || r.Quarantine == nil {
		t.Errorf("the row still says that the failure is new, and why it does not count: %+v", r)
	}
	if none := Compare(side([]model.E2ETest{made("a", model.E2EFailed)}), &base, nil); none.Failed.Quarantined != nil || none.Flaky.Quarantined != nil {
		t.Errorf("without a quarantined test there is no such list: %+v", none.Failed)
	}
}

func TestARunThatLacksTestsClaimsOnlyWhatItSaw(t *testing.T) {
	t.Parallel()
	for _, gap := range []string{model.E2EGapRunning, model.E2EGapStopped, model.SkipMissingShard, model.SkipExpired} {
		base := side([]model.E2ETest{made("fixed", model.E2EFailed), made("not seen", model.E2EFailed), made("calm", model.E2EFlaky)})
		here := side([]model.E2ETest{made("fixed", model.E2EPassed), made("calm", model.E2EPassed), made("extra", model.E2EPassed)}, gap)
		got := Compare(here, &base, nil)
		unavailable(t, map[string]*model.E2EDelta{gap + ": removed": got.Removed})
		want(t, gap+": fixed", got.Failed.Fixed, true, "fixed")
		want(t, gap+": flaky gone", got.Flaky.Gone, true, "calm")
		want(t, gap+": added", got.Added, true, "extra")
		want(t, gap+": new", got.Failed.New, true)
		want(t, gap+": new flaky", got.Flaky.New, true)
	}
}

func TestABaseThatLacksTestsNeverSaysAdded(t *testing.T) {
	t.Parallel()
	fails := made("extra", model.E2EFailed)
	fails.Failure = model.E2EFailureUnknown
	base := side([]model.E2ETest{made("fixed", model.E2EFailed), made("left", model.E2EPassed)}, model.SkipMissingShard)
	got := Compare(side([]model.E2ETest{made("fixed", model.E2EPassed), fails, made("shaky", model.E2EFlaky)}), &base, nil)
	unavailable(t, map[string]*model.E2EDelta{"added": got.Added, "new": got.Failed.New, "known": got.Failed.Known, "new flaky": got.Flaky.New, "known flaky": got.Flaky.Known})
	want(t, "fixed", got.Failed.Fixed, true, "fixed")
	want(t, "removed", got.Removed, true, "left")
	want(t, "failed without a past", got.Failed.Unknown, false, "extra")
	want(t, "flaky without a past", got.Flaky.Unknown, false, "shaky")
	if got.Failed.Unknown.Tests[0].Added {
		t.Error("a base that lacks tests cannot say that a test was added")
	}
}

func TestAFailureOfAnAddedTestIsNeitherNewNorKnown(t *testing.T) {
	t.Parallel()
	fails := made("extra", model.E2EFailed)
	fails.Failure = model.E2EFailureUnknown
	base := side([]model.E2ETest{made("old", model.E2EPassed)})
	got := Compare(side([]model.E2ETest{made("old", model.E2EPassed), fails, made("shaky", model.E2EFlaky)}), &base, nil)
	want(t, "added", got.Added, false, "extra", "shaky")
	want(t, "new", got.Failed.New, false)
	want(t, "known", got.Failed.Known, false)
	want(t, "unknown", got.Failed.Unknown, false, "extra")
	want(t, "new flaky", got.Flaky.New, false)
	want(t, "unknown flaky", got.Flaky.Unknown, false, "shaky")
	if !got.Failed.Unknown.Tests[0].Added || !got.Flaky.Unknown.Tests[0].Added {
		t.Error("the rows do not say that the change added the test")
	}
}

func TestAReportWithoutRetriesSaysNothingAboutFlakyTests(t *testing.T) {
	t.Parallel()
	junit := func(tests ...model.E2ETest) Side {
		s := side(tests)
		s.Run.Totals.Flaky, s.Run.Limited, s.Run.Source = nil, true, model.E2ESourceJUnit
		for i := range s.Run.Tests {
			s.Run.Tests[i].Retries = nil
		}
		return s
	}
	rich := side([]model.E2ETest{made("shaky", model.E2EFlaky), made("other", model.E2EPassed)})
	got := Compare(junit(made("shaky", model.E2EPassed), made("other", model.E2EPassed)), &rich, nil)
	unavailable(t, map[string]*model.E2EDelta{"new": got.Flaky.New, "known": got.Flaky.Known, "unknown": got.Flaky.Unknown, "gone": got.Flaky.Gone})

	limited := junit(made("shaky", model.E2EPassed))
	got = Compare(rich, &limited, nil)
	unavailable(t, map[string]*model.E2EDelta{"new": got.Flaky.New, "known": got.Flaky.Known, "gone": got.Flaky.Gone})
	want(t, "unknown", got.Flaky.Unknown, false, "shaky")

	mixed := side([]model.E2ETest{made("shaky", model.E2EPassed), made("other", model.E2EFlaky)})
	mixed.Run.Tests[0].Retries = nil
	base := side([]model.E2ETest{made("shaky", model.E2EFlaky), made("other", model.E2EPassed)})
	base.Run.Tests[1].Retries = nil
	got = Compare(mixed, &base, nil)
	want(t, "gone", got.Flaky.Gone, false)
	want(t, "unknown", got.Flaky.Unknown, false, "other")
}

func TestFlakyTestsAreSplitByTheBase(t *testing.T) {
	t.Parallel()
	base := side([]model.E2ETest{made("still", model.E2EFlaky), made("calm", model.E2EFlaky), made("became", model.E2EPassed), made("was skipped", model.E2ESkipped), made("broke", model.E2EFlaky)})
	broke := made("broke", model.E2EFailed)
	broke.Failure = model.E2EFailureNew
	got := Compare(side([]model.E2ETest{made("still", model.E2EFlaky), made("calm", model.E2EPassed), made("became", model.E2EFlaky), made("was skipped", model.E2EFlaky), broke}), &base, nil)
	want(t, "known", got.Flaky.Known, false, "still")
	want(t, "new", got.Flaky.New, false, "became")
	want(t, "unknown", got.Flaky.Unknown, false, "was skipped")
	want(t, "gone", got.Flaky.Gone, false, "calm")
	want(t, "new failures", got.Failed.New, false, "broke")
}

func TestARenamedTestIsOneRemovedAndOneAdded(t *testing.T) {
	t.Parallel()
	base := side([]model.E2ETest{made("pays", model.E2EFailed), made("logs in", model.E2EPassed)})
	got := Compare(side([]model.E2ETest{made("pays with a card", model.E2EPassed), made("logs in", model.E2EPassed)}), &base, nil)
	want(t, "removed", got.Removed, false, "pays")
	want(t, "added", got.Added, false, "pays with a card")
	want(t, "fixed", got.Failed.Fixed, false)
}

func TestWithoutABaseOnlyTheHistorySpeaks(t *testing.T) {
	t.Parallel()
	known, unknown := made("a", model.E2EFailed), made("b", model.E2EFailed)
	known.Failure, unknown.Failure = model.E2EFailureKnown, model.E2EFailureUnknown
	got := Compare(side([]model.E2ETest{known, unknown, made("c", model.E2EPassed)}), nil, nil)
	unavailable(t, map[string]*model.E2EDelta{"fixed": got.Failed.Fixed, "gone": got.Flaky.Gone, "added": got.Added, "removed": got.Removed, "changed": got.Changed})
	want(t, "known", got.Failed.Known, false, "a")
	want(t, "new", got.Failed.New, false)
	want(t, "unknown", got.Failed.Unknown, false, "b")

	got = Compare(side([]model.E2ETest{unknown}), nil, nil)
	unavailable(t, map[string]*model.E2EDelta{"new": got.Failed.New, "known": got.Failed.Known})
	got = Compare(side([]model.E2ETest{made("c", model.E2EPassed)}), nil, nil)
	want(t, "new of a run without failures", got.Failed.New, false)
}

func TestTheListsAreTheFailureStates(t *testing.T) {
	t.Parallel()
	outcomes := []model.E2EOutcome{model.E2EPassed, model.E2EFailed, model.E2EFlaky, model.E2ESkipped, model.E2ENotRun, ""}
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		var facts []model.E2ETestFact
		var tests, before []model.E2ETest
		for i := range 40 {
			id := fmt.Sprintf("t%02d", i)
			if o := outcomes[r.IntN(len(outcomes))]; o != "" {
				tests = append(tests, made(id, o))
			}
			if o := outcomes[r.IntN(len(outcomes))]; o != "" {
				before = append(before, made(id, o))
				facts = append(facts, fact(8, "b", model.RefDefault, id, "", o, ptr(0)))
			}
			if o := outcomes[r.IntN(len(outcomes))]; o != "" {
				facts = append(facts, fact(7, "a", model.RefDefault, id, "", o, ptr(0)))
			}
		}
		pointers := make([]*model.E2ETest, len(tests))
		for i := range tests {
			pointers[i] = &tests[i]
		}
		Annotate(model.RunRef{ID: 9, Attempt: 1}, pointers, facts, nil)
		base := side(before)
		got := Compare(side(tests), &base, nil)
		marks := map[string]int{}
		for _, one := range tests {
			marks[one.Failure]++
		}
		for state, list := range map[string]*model.E2EDelta{model.E2EFailureNew: got.Failed.New, model.E2EFailureKnown: got.Failed.Known, model.E2EFailureUnknown: got.Failed.Unknown} {
			if list.Count != marks[state] {
				t.Fatalf("%s: %d in the list, %d marks", state, list.Count, marks[state])
			}
			for _, row := range list.Tests {
				if row.Failure != state || (ran(row.BaseOutcome) && row.BaseOutcome != "" && (row.BaseOutcome == model.E2EFailed) != (state == model.E2EFailureKnown)) {
					t.Fatalf("%s row = %+v", state, row)
				}
			}
		}
	}
}

func TestATestThatBrokeOnTheBaseBranchIsBroken(t *testing.T) {
	t.Parallel()
	for _, class := range []string{model.RefDefault, model.RefOther} {
		test := made("a", model.E2EFailed)
		earlier := []model.E2ETestFact{
			fact(8, "h", class, "a", "", model.E2EFailed, nil), fact(7, "g", class, "a", "", model.E2EFailed, nil), fact(6, "f", class, "a", "", model.E2EPassed, nil),
		}
		if Annotate(model.RunRef{ID: 9, Attempt: 1}, []*model.E2ETest{&test}, earlier, nil); !test.Broken || test.Failure != model.E2EFailureKnown {
			t.Errorf("%s branch: broken %v, failure %q", class, test.Broken, test.Failure)
		}
	}
}

func TestAListKeepsItsWholeCountAndAHundredRows(t *testing.T) {
	t.Parallel()
	var tests []model.E2ETest
	for i := range 250 {
		tests = append(tests, made(fmt.Sprintf("t%03d", i), model.E2EPassed))
	}
	base := side(nil)
	got := Compare(side(tests), &base, nil)
	if got.Added.Count != 250 || len(got.Added.Tests) != CompareRows || got.Added.Tests[99].ID != "t099" {
		t.Errorf("added = %d with %d rows", got.Added.Count, len(got.Added.Tests))
	}
}

func TestChangedNeedsAPullRequestAndTheSpecFile(t *testing.T) {
	t.Parallel()
	at := func(id, spec string, o model.E2EOutcome) model.E2ETest {
		out := made(id, o)
		out.Spec = spec
		return out
	}
	tests := []model.E2ETest{
		at("a", "checkout/pay.spec.ts", model.E2EPassed), at("b", "pay.spec.ts", model.E2EFailed), at("c", "../shared/login.spec.ts", model.E2EPassed), at("d", "checkout/repay.spec.ts", model.E2EPassed),
	}
	base := side([]model.E2ETest{at("old", "checkout/pay.spec.ts", model.E2EPassed)})
	files := &Changes{Paths: []string{"web/e2e/checkout/pay.spec.ts", "web/shared/login.spec.ts", "README.md"}, Whole: true}
	got := Compare(side(tests), &base, files)
	want(t, "changed", got.Changed, false, "a", "b", "c")
	if !got.Removed.Tests[0].SpecChanged || got.Added.Tests[3].SpecChanged {
		t.Errorf("removed = %+v, added = %+v", got.Removed.Tests, got.Added.Tests)
	}
	files.Whole = false
	want(t, "changed with a cut list of files", Compare(side(tests), &base, files).Changed, true, "a", "b", "c")
	unavailable(t, map[string]*model.E2EDelta{"changed without a pull request": Compare(side(tests), &base, nil).Changed})
}

func TestTheWholeErrorGoesWithTheTest(t *testing.T) {
	t.Parallel()
	here := side([]model.E2ETest{made("a", model.E2EFailed), made("b", model.E2EPassed), made("c", model.E2EFailed)})
	here.Run.FailureGroups = []model.E2EFailureGroup{
		{Message: "Error: no total\nLocator: #total", Others: map[string]string{"c": "Error: no tax\nLocator: #total"}, Tests: []string{"a", "c"}}, {Message: "Error: later", Tests: []string{"a"}},
	}
	rows := Compare(here, nil, nil).Failed.Unknown.Tests
	if len(rows) != 2 || rows[0].Error != "Error: no total\nLocator: #total" || rows[1].Error != "Error: no tax\nLocator: #total" {
		t.Errorf("rows = %+v", rows)
	}
}

func TestGapsNameWhatHidesTests(t *testing.T) {
	t.Parallel()
	note := func(reason, framework string) model.CoverageNote {
		return model.CoverageNote{Reason: reason, Framework: framework}
	}
	done := model.Run{Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}
	done.Attempt = 1
	going, cancelled, part, again := done, done, done, done
	going.Status, going.Conclusion = model.StatusInProgress, ""
	cancelled.Conclusion = model.ConclusionCancelled
	part.Jobs = []model.Job{{Conclusion: model.ConclusionFailure}, {Conclusion: model.ConclusionTimedOut}}
	again.Attempt = 2
	whole := &model.E2EShards{Total: 2, Reported: []int{1, 2}, Missing: []int{}}
	left := &model.E2EShards{Total: 2, Reported: []int{1}, Missing: []int{2}}
	for name, c := range map[string]struct {
		run    model.Run
		shards *model.E2EShards
		notes  []model.CoverageNote
		want   []string
	}{
		"a whole report":               {done, nil, []model.CoverageNote{note(model.SkipDuplicateTest, model.E2EPlaywright), note(model.SkipJUnitOnly, ""), note(model.SkipOtherNames, "")}, nil},
		"still going":                  {going, whole, nil, []string{model.E2EGapRunning}},
		"cancelled":                    {cancelled, nil, nil, []string{model.E2EGapStopped}},
		"cancelled with one shard out": {cancelled, left, []model.CoverageNote{note(model.SkipMissingShard, model.E2EPlaywright)}, []string{model.E2EGapStopped, model.SkipMissingShard}},
		"cancelled after every shard":  {cancelled, whole, nil, nil},
		"a job ran out of time":        {part, nil, nil, []string{model.E2EGapStopped}},
		"a shard left nothing":         {done, left, []model.CoverageNote{note(model.SkipMissingShard, model.E2EPlaywright), note(model.SkipMissingShard, model.E2EPlaywright)}, []string{model.SkipMissingShard}},
		"the other tool lacks a shard": {done, nil, []model.CoverageNote{note(model.SkipMissingShard, model.E2ECypress)}, nil},
		"an artifact nobody read":      {done, whole, []model.CoverageNote{note(model.SkipTooLarge, ""), note(model.SkipFailed, "")}, []string{model.SkipTooLarge, model.SkipFailed}},
		"a reason nobody judged yet":   {done, whole, []model.CoverageNote{note("a_new_reason", "")}, []string{"a_new_reason"}},
		"left by a later attempt":      {again, nil, []model.CoverageNote{note(model.SkipOtherAttempt, "")}, nil},
		"a job left no new report":     {again, nil, []model.CoverageNote{note(model.SkipRanAgain, "")}, []string{model.SkipRanAgain}},
		"a job may have run again":     {again, nil, []model.CoverageNote{note(model.SkipMaybeRanAgain, "")}, []string{model.SkipMaybeRanAgain}},
		"spec files never started":     {done, whole, []model.CoverageNote{note(model.SkipNeverStarted, model.E2EPlaywright)}, []string{model.SkipNeverStarted}},
	} {
		got := Gaps(c.run, model.E2ERunReport{Coverage: c.notes}, model.E2ERun{Framework: model.E2EPlaywright, Shards: c.shards})
		if got == nil || !slices.Equal(got, append([]string{}, c.want...)) {
			t.Errorf("%s: gaps = %v, want %v", name, got, c.want)
		}
	}
}

func TestAnAttemptThatRanAPartHasNoTimeOfTheWholeSuite(t *testing.T) {
	t.Parallel()
	here := side([]model.E2ETest{made("a", model.E2EPassed)})
	here.Run.DurationMS = ptr(int64(900))
	if c := Compare(here, nil, nil); c.DurationMS == nil || *c.DurationMS != 900 {
		t.Errorf("duration = %v, want 900", c.DurationMS)
	}
	here.Run.Carried = []model.E2ECarried{{FromAttempt: 1, Tests: 1}}
	here.Run.Tests[0].Outcome, here.Run.Tests[0].FromAttempt = model.E2EFailed, 1
	c := Compare(here, nil, nil)
	if c.DurationMS != nil {
		t.Errorf("duration = %d of an attempt that ran a part of the suite", *c.DurationMS)
	}
	if got := c.Failed.Unknown.Tests; len(got) != 1 || got[0].FromAttempt != 1 {
		t.Errorf("tests = %+v, want the attempt that failed it", got)
	}
}

func TestASuiteThatWasCutShortHidesTests(t *testing.T) {
	t.Parallel()
	done := model.Run{Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}
	whole := &model.E2EShards{Total: 1, Reported: []int{1}, Missing: []int{}}
	for name, c := range map[string]struct {
		tool model.E2ERun
		want []string
	}{
		"it failed":                  {model.E2ERun{Status: "failed", Shards: whole}, nil},
		"it ran out of time":         {model.E2ERun{Status: model.E2EAttemptTimedOut, Shards: whole}, []string{model.E2EGapStopped}},
		"somebody interrupted it":    {model.E2ERun{Status: model.E2EAttemptInterrupted}, []string{model.E2EGapStopped}},
		"a spec file did not load":   {model.E2ERun{Status: "failed", Errors: 1, Shards: whole}, []string{model.E2EGapErrors}},
		"it has no status to report": {model.E2ERun{}, nil},
	} {
		if got := Gaps(done, model.E2ERunReport{}, c.tool); !slices.Equal(got, append([]string{}, c.want...)) {
			t.Errorf("%s: gaps = %v, want %v", name, got, c.want)
		}
	}
}

func TestOnlyReportsWithTheSameNamesAreCompared(t *testing.T) {
	t.Parallel()
	run := func(framework, source string) model.E2ERun { return model.E2ERun{Framework: framework, Source: source} }
	if Comparable(run(model.E2ECypress, model.E2ESourceJUnit), run(model.E2ECypress, model.E2ESourceCypress)) {
		t.Error("a JUnit file of Cypress names its tests in another way")
	}
	if !Comparable(run(model.E2ECypress, model.E2ESourceCypress), run(model.E2ECypress, model.E2ESourceCypress)) || !Comparable(run(model.E2EPlaywright, model.E2ESourceJUnit), run(model.E2EPlaywright, model.E2ESourcePlaywrightBlob)) {
		t.Error("these reports name their tests in the same way")
	}
	units := func(source string, names ...string) model.E2ERun {
		r := run(model.StackJava, source)
		for _, n := range names {
			r.Tests = append(r.Tests, model.E2ETest{ID: n})
		}
		return r
	}
	json := units(model.E2ESourceVTC, "a", "b", "c", "d")
	for name, c := range map[string]struct {
		other model.E2ERun
		want  bool
	}{
		"half of the smaller one": {units(model.E2ESourceJUnit, "a", "z"), true},
		"other names":             {units(model.E2ESourceJUnit, "a", "x", "y", "z"), false},
		"the same format":         {units(model.E2ESourceVTC, "x", "y", "z"), true},
		"no test at all":          {units(model.E2ESourceJUnit), true},
	} {
		if Comparable(json, c.other) != c.want || Comparable(c.other, json) != c.want {
			t.Errorf("%s: comparable = %v", name, !c.want)
		}
	}
}
