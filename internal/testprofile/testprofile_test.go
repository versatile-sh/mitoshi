package testprofile

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func row(run int64, pkg, name, outcome string, dur float64) model.TestHistoryRow {
	return model.TestHistoryRow{RunID: run, Attempt: 1, JobID: 1, Pkg: pkg, Name: name, Outcome: outcome, DurationS: dur, At: t0.Add(time.Duration(run) * time.Hour)}
}

func series(pkg, name string, durs ...float64) []model.TestHistoryRow {
	var out []model.TestHistoryRow
	for i, d := range durs {
		out = append(out, row(int64(i+1), pkg, name, model.OutcomePass, d))
	}
	return out
}

func build(rows []model.TestHistoryRow) model.TestProfile {
	return Build([]RepoRows{{Repo: "o/r", Rows: rows}}, Options{})
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestSlowestRanksByP95AndReportsPercentiles(t *testing.T) {
	t.Parallel()
	rows := append(series("p", "TestFast", 0.1, 0.1, 0.1, 0.1, 0.1), series("p", "TestSlow", 1, 1, 1, 1, 9)...)
	p := build(rows)
	if p.Slowest[0].Name != "TestSlow" || !near(p.Slowest[0].P50S, 1) || !near(p.Slowest[0].P95S, 7.4) || p.Runs != 5 || p.Tests != 2 {
		t.Fatalf("%+v", p.Slowest[0])
	}
}

func TestVariableUsesCoefficientOfVariationAndSkipsTinyTests(t *testing.T) {
	t.Parallel()
	rows := append(series("p", "TestSteady", 1, 1, 1, 1), series("p", "TestJumpy", 1, 3, 1, 3)...)
	rows = append(rows, series("p", "TestTiny", 0.001, 0.009, 0.001, 0.009)...)
	rows = append(rows, series("p", "TestTwo", 1, 9)...)
	p := build(rows)
	if len(p.Variable) != 2 || p.Variable[0].Name != "TestJumpy" || !near(p.Variable[0].CV, 0.5) {
		t.Fatalf("%+v", p.Variable)
	}
}

func TestRegressionsCompareLatestWithOwnMedian(t *testing.T) {
	t.Parallel()
	rows := append(series("p", "TestSlower", 1, 1, 1, 2), series("p", "TestSame", 1, 1, 1, 1.1)...)
	rows = append(rows, series("p", "TestNoisy", 0.001, 0.001, 0.001, 0.004)...)
	rows = append(rows, series("p", "TestNew", 1, 5)...)
	p := build(rows)
	if len(p.Regressions) != 1 || p.Regressions[0].Name != "TestSlower" || !near(p.Regressions[0].RegressionPct, 1) {
		t.Fatalf("%+v", p.Regressions)
	}
}

func TestFailingRanksByCountThenRate(t *testing.T) {
	t.Parallel()
	var rows []model.TestHistoryRow
	for i := int64(1); i <= 4; i++ {
		rows = append(rows, row(i, "p", "TestTwice", pick(i <= 2), 1), row(i, "p", "TestOnce", pick(i == 1), 1), row(i, "p", "TestOk", model.OutcomePass, 1))
	}
	p := build(rows)
	if len(p.Failing) != 2 || p.Failing[0].Name != "TestTwice" || p.Failing[0].Failed != 2 || p.Failing[1].Failed != 1 {
		t.Fatalf("%+v", p.Failing)
	}
}

func pick(fail bool) string {
	if fail {
		return model.OutcomeFail
	}
	return model.OutcomePass
}

func TestSkippedResultsDoNotCountAsTimedRuns(t *testing.T) {
	t.Parallel()
	rows := []model.TestHistoryRow{row(1, "p", "TestS", model.OutcomeSkip, 0), row(2, "p", "TestS", model.OutcomePass, 2)}
	p := build(rows)
	if p.Slowest[0].Runs != 1 {
		t.Fatalf("%+v", p.Slowest[0])
	}
}

func TestPackageShareUsesPackageWallElseTopLevelTests(t *testing.T) {
	t.Parallel()
	rows := []model.TestHistoryRow{
		row(1, "a", "", model.OutcomePass, 6),
		row(1, "a", "TestA", model.OutcomePass, 2),
		row(1, "b", "TestB", model.OutcomePass, 2),
		row(1, "b", "TestB/sub", model.OutcomePass, 2),
	}
	p := build(rows)
	if len(p.Packages) != 2 || p.Packages[0].Pkg != "a" || !near(p.Packages[0].TotalS, 6) || !near(p.Packages[1].TotalS, 2) {
		t.Fatalf("%+v", p.Packages)
	}
	if !near(p.Packages[0].Share, 0.75) || p.Packages[1].Tests != 2 {
		t.Fatalf("%+v", p.Packages)
	}
}

func TestFleetKeepsSameNamedTestsOfDifferentReposApart(t *testing.T) {
	t.Parallel()
	p := Build([]RepoRows{
		{Repo: "o/a", Rows: series("p", "TestX", 1, 1, 1)},
		{Repo: "o/b", Rows: series("p", "TestX", 5, 5, 5)},
	}, Options{})
	if p.Tests != 2 || p.Slowest[0].Repo != "o/b" {
		t.Fatalf("%+v", p.Slowest)
	}
}

func TestTopCapsEveryList(t *testing.T) {
	t.Parallel()
	var rows []model.TestHistoryRow
	for i := 0; i < 30; i++ {
		rows = append(rows, series("p", fmt.Sprintf("T%02d", i), 1, 1, 1)...)
	}
	if got := Build([]RepoRows{{Repo: "o/r", Rows: rows}}, Options{Top: 5}); len(got.Slowest) != 5 {
		t.Fatalf("%d", len(got.Slowest))
	}
}

func TestEmptyHistoryGivesEmptyProfile(t *testing.T) {
	t.Parallel()
	p := Build(nil, Options{})
	if p.Runs != 0 || p.Tests != 0 || len(p.Slowest) != 0 || p.Packages == nil {
		t.Fatalf("%+v", p)
	}
}

func TestHistoryIsOldestFirstAndMergesJobsOfOneRun(t *testing.T) {
	t.Parallel()
	rows := []model.TestHistoryRow{row(2, "p", "T", model.OutcomeFail, 4), row(1, "p", "T", model.OutcomePass, 1), row(2, "p", "T", model.OutcomePass, 2), row(3, "p", "Other", model.OutcomePass, 9)}
	h := History(rows, "p", "T")
	if len(h) != 2 || h[0].RunID != 1 || h[1].RunID != 2 || !near(h[1].DurationS, 3) || h[1].Outcome != model.OutcomeFail {
		t.Fatalf("%+v", h)
	}
}
