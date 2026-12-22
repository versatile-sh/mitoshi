package e2estats

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func sized(run int64, day, tests, specs int, partial bool) model.E2ERunSummary {
	return model.E2ERunSummary{
		Repo: "o/r", RunID: run, RunAttempt: 1, At: at.AddDate(0, 0, day), Specs: specs, Partial: partial, Totals: model.E2ETotals{Tests: tests, Passed: tests},
	}
}

func TestTheSizeOfADayIsTheMedianOfItsWholeRuns(t *testing.T) {
	t.Parallel()
	second := sized(5, 1, 8, 3, false)
	second.Framework = "cypress"
	trend := Fleet([]model.E2ERunSummary{
		sized(1, 0, 100, 10, false), sized(2, 0, 104, 11, false), sized(3, 0, 300, 30, false), sized(4, 0, 12, 2, true),
		sized(5, 1, 110, 12, false), second,
		sized(6, 2, 40, 4, true),
	}, Daily).Trend
	if len(trend) != 3 {
		t.Fatalf("trend = %+v", trend)
	}
	if d := trend[0]; d.Runs != 4 || *d.Tests != 104 || *d.Specs != 11 {
		t.Errorf("the run without a shard must not pull the median down: runs %d, tests %d, specs %d", d.Runs, *d.Tests, *d.Specs)
	}
	if d := trend[1]; *d.Tests != 118 || *d.Specs != 15 {
		t.Errorf("two tools of one run are one suite: tests %d, specs %d", *d.Tests, *d.Specs)
	}
	if d := trend[2]; d.Tests != nil || d.Specs != nil {
		t.Errorf("a day of partial runs has no size: %+v", d)
	}
}

func TestTheSizeOfADayWithTwoWholeRunsIsOneOfThem(t *testing.T) {
	t.Parallel()
	a, b := sized(1, 0, 100, 10, false), sized(2, 0, 200, 40, false)
	b.At = a.At.Add(time.Hour)
	if d := Fleet([]model.E2ERunSummary{a, b}, Daily).Trend[0]; *d.Tests != 100 || *d.Specs != 10 {
		t.Errorf("tests %d, specs %d", *d.Tests, *d.Specs)
	}
}
