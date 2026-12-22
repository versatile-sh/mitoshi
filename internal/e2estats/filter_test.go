package e2estats

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestTheBandOfAFlakyTestIsItsShareOfTheRuns(t *testing.T) {
	t.Parallel()
	zero := 0
	for name, c := range map[string]struct {
		runs, flaky int
		want        string
	}{
		"never flaky": {10, 0, ""}, "one of five": {5, 1, model.E2EFlakyOften}, "one of ten": {10, 1, model.E2EFlakySometimes},
		"one of twenty": {20, 1, model.E2EFlakySometimes}, "one of thirty": {30, 1, model.E2EFlakyRarely},
	} {
		var facts []model.E2ETestFact
		for i := range c.runs {
			o := model.E2EPassed
			if i < c.flaky {
				o = model.E2EFlaky
			}
			facts = append(facts, fact(int64(c.runs-i), fmt.Sprint(i), "default", "a", "", o, &zero))
		}
		if got := Tests("o/r", facts, model.Quarantine{}); got[0].Severity != c.want {
			t.Errorf("%s: %q, want %q", name, got[0].Severity, c.want)
		}
	}
}

func TestATestWithoutRetriesHasABandByItsCommits(t *testing.T) {
	t.Parallel()
	facts := []model.E2ETestFact{
		fact(4, "b", "default", "a", "", model.E2EPassed, nil), fact(3, "a", "default", "a", "", model.E2EPassed, nil), fact(2, "a", "default", "a", "", model.E2EFailed, nil),
	}
	got := Tests("o/r", facts, model.Quarantine{})
	if got[0].Severity != model.E2EFlakyOften || got[0].FlakyRate != nil {
		t.Errorf("%+v", got[0])
	}
	if s := Severity(append(got, model.E2ETestStat{Severity: model.E2EFlakyRarely}, model.E2ETestStat{})); *s != (model.E2ESeverity{Often: 1, Rarely: 1}) {
		t.Errorf("bands = %+v", s)
	}
}

func TestFacetsKeepTheValuesOfMostRuns(t *testing.T) {
	t.Parallel()
	runs := []model.E2ERunSummary{
		{Framework: "go", Workflow: "ci", Branch: "main", Projects: []string{""}, OS: []string{"linux", "windows"}, Actor: "ada", Tags: []string{"slow"}},
		{Framework: "go", Workflow: "ci", Branch: "main", OS: []string{"linux"}},
	}
	for i := range 300 {
		runs = append(runs, model.E2ERunSummary{Framework: "pytest", Branch: fmt.Sprintf("b%03d", i)})
	}
	got := Facets(runs)
	if !slices.Equal(got.Frameworks, []string{"go", "pytest"}) || !slices.Equal(got.OS, []string{"linux", "windows"}) || !slices.Equal(got.Actors, []string{"ada"}) || !slices.Equal(got.Tags, []string{"slow"}) || got.Projects == nil || len(got.Projects) != 0 {
		t.Errorf("%+v", got)
	}
	if len(got.Branches) != maxFacet || !slices.Contains(got.Branches, "main") || !slices.IsSorted(got.Branches) {
		t.Errorf("%d branches", len(got.Branches))
	}
}

func TestAPartOfASuiteCountsOnlyItsTests(t *testing.T) {
	t.Parallel()
	zero, took := 0, int64(9000)
	runs := []model.E2ERunSummary{
		{RunID: 2, RunAttempt: 1, Framework: "playwright", DurationMS: &took, Specs: 40, Totals: model.E2ETotals{Tests: 100, Passed: 99, Failed: 1, Flaky: &zero}},
		{RunID: 2, RunAttempt: 1, Framework: "go", Totals: model.E2ETotals{Tests: 7}},
		{RunID: 1, RunAttempt: 1, Framework: "playwright", Totals: model.E2ETotals{Tests: 100, Passed: 100, Flaky: &zero}},
	}
	facts := []model.E2ETestFact{
		fact(2, "", "", "a", "chromium", model.E2EFlaky, &zero), fact(2, "", "", "b", "chromium", model.E2EFailed, &zero), fact(2, "", "", "c", "chromium", model.E2ESkipped, &zero),
	}
	got := Narrow(runs, facts)
	if len(got) != 1 || got[0].Totals.Tests != 3 || got[0].Totals.Failed != 1 || *got[0].Totals.Flaky != 1 || got[0].Totals.Skipped != 1 || got[0].Totals.NotRun != nil || got[0].Specs != 1 || got[0].DurationMS != nil {
		t.Errorf("%+v", got)
	}
	if runs[0].Totals.Tests != 100 || runs[0].DurationMS == nil {
		t.Error("the runs it was given changed")
	}
}

func TestThePartOfAnErrorIsTheOneOfItsTests(t *testing.T) {
	t.Parallel()
	list := []model.E2ERunFailures{{
		Groups: []model.E2EFailureGroup{{ID: "x", Count: 3, Tests: []string{"a", "b"}}, {ID: "y", Count: 1, Tests: []string{"b"}}, {ID: "z", Count: 1, Tests: []string{"not listed"}}},
		Tests:  []model.E2ETestName{{ID: "a", Project: "chromium", Tags: []string{"smoke"}}, {ID: "b", Project: "firefox"}},
	}}
	for name, w := range map[string]model.E2EWindow{"project": {Project: "chromium"}, "tag": {Tag: "smoke"}} {
		if got := NarrowFailures(list, w)[0].Groups; len(got) != 1 || got[0].ID != "x" || !slices.Equal(got[0].Tests, []string{"a"}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if len(NarrowFailures(list, model.E2EWindow{})[0].Groups) != 3 || len(list[0].Groups[0].Tests) != 2 {
		t.Error("without a filter nothing is left out, and the list itself never changes")
	}
}

func TestATrendCountsRunsAndTestsPerHour(t *testing.T) {
	t.Parallel()
	one, short, long := 1, int64(100), int64(900)
	runs := []model.E2ERunSummary{
		{RunID: 1, At: at.Add(5 * time.Minute), DurationMS: &short, Totals: model.E2ETotals{Tests: 3, Passed: 2, Flaky: &one, NotRun: new(int)}},
		{RunID: 2, At: at.Add(50 * time.Minute), DurationMS: &long, Totals: model.E2ETotals{Tests: 3, Passed: 1, Failed: 2, Flaky: new(int), NotRun: new(int)}},
		{RunID: 3, At: at.Add(65 * time.Minute), Totals: model.E2ETotals{Tests: 4, Passed: 4}},
	}
	got := Fleet(runs, Hourly)
	if len(got.Trend) != 2 || *got.P95MS != 900 {
		t.Fatalf("%+v", got)
	}
	first, second := got.Trend[0], got.Trend[1]
	if !first.At.Equal(at) || first.Day != "2026-12-20" || first.Runs != 2 || first.FailedRuns != 1 || first.Totals.Tests != 6 || first.Totals.Failed != 2 || *first.Totals.Flaky != 1 || *first.P95MS != 900 {
		t.Errorf("first = %+v", first)
	}
	if !second.At.Equal(at.Add(time.Hour)) || second.Totals.Flaky != nil || second.P95MS != nil {
		t.Errorf("a report that does not tell flaky tests is not a zero: %+v", second)
	}
	if day := Fleet(runs, Daily).Trend; len(day) != 1 || day[0].Runs != 3 || !day[0].At.Equal(at.Truncate(24*time.Hour)) {
		t.Errorf("a day = %+v", day)
	}
}
