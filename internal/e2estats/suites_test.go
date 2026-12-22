package e2estats

import (
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func suiteRun(repo, framework string, id int64, tests, failed int, flaky *int) model.E2ERunSummary {
	return model.E2ERunSummary{
		Repo: repo, Framework: framework, RunID: id, RunAttempt: 1, At: at.Add(time.Duration(id) * time.Hour), DurationMS: ptr(id * 1000),
		Totals: model.E2ETotals{Tests: tests, Passed: tests - failed, Failed: failed, Flaky: flaky},
	}
}

func TestASuiteIsOneStackOfOneRepository(t *testing.T) {
	t.Parallel()
	zero, one := 0, 1
	partial := suiteRun("o/web", "playwright", 4, 3, 1, &zero)
	partial.Partial = true
	kept := suiteRun("o/web", "playwright", 3, 8, 0, &one)
	kept.Carried = 2
	runs := []model.E2ERunSummary{
		suiteRun("o/web", "playwright", 1, 7, 2, &zero), kept, partial,
		suiteRun("o/web", "go", 2, 40, 0, nil), suiteRun("o/api", "go", 5, 20, 1, nil),
	}
	got := Suites(runs)
	SortSuites(got, SortFailing)
	names := make([]string, 0, len(got))
	for _, s := range got {
		names = append(names, s.Repo+" "+s.Framework)
	}
	if !slices.Equal(names, []string{"o/web playwright", "o/api go", "o/web go"}) {
		t.Fatalf("order = %v", names)
	}
	web, clean := got[0], got[2]
	if web.Runs != 3 || web.Failed != 2 || web.FailureRate != 0.6667 || *web.Flaky != 1 || *web.FlakyRate != 0.3333 || *web.P50MS != 3000 || *web.P95MS != 4000 {
		t.Errorf("web = %+v", web)
	}
	if web.LastRunID != 4 || web.LastOutcome != model.E2EFailed || web.Tests == nil || *web.Tests != 10 {
		t.Errorf("the size is that of the newest whole run, with the results it kept: %+v", web)
	}
	if clean.Flaky != nil || clean.FlakyRate != nil || clean.LastOutcome != model.E2EPassed {
		t.Errorf("a stack that cannot tell a retry is not called stable: %+v", clean)
	}
	if runs[0].RunID != 1 {
		t.Error("the given runs keep their order")
	}
	SortSuites(got, SortSlowest)
	if got[0].Repo != "o/api" {
		t.Errorf("slowest first = %+v", got[0])
	}
	if none := Suites(nil); none == nil || len(none) != 0 {
		t.Errorf("no run = %v", none)
	}
}
