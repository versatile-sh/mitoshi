package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func suiteOf(run model.Run, framework string, tests int, outcome func(int) model.E2EOutcome) model.E2ERecord {
	rec := browserRecord(run, model.E2EPassed, nil)
	r := &rec.Runs[0]
	r.Tests, r.Run.Tests, r.Run.FailureGroups, r.SpecMedia = nil, nil, []model.E2EFailureGroup{}, nil
	r.Run.Framework, r.Run.Source, r.Run.Projects, r.Run.Totals = framework, model.E2ESourceGoJSON, []model.E2EProject{{Name: ""}}, model.E2ETotals{Tests: tests, NotRun: new(int)}
	for i := range tests {
		took, titles := int64(i%997), []string{fmt.Sprintf("TestCase%d", i)}
		x := model.E2ETest{ID: e2ereport.TestID(framework, "", fmt.Sprintf("example.com/shop/pkg%d", i%400), titles), Spec: fmt.Sprintf("example.com/shop/pkg%d", i%400), TitlePath: titles, Outcome: outcome(i), DurationMS: &took}
		switch x.Outcome {
		case model.E2EFailed:
			r.Run.Totals.Failed++
		case model.E2ESkipped:
			r.Run.Totals.Skipped++
		default:
			r.Run.Totals.Passed++
		}
		r.Run.Tests, r.Tests = append(r.Run.Tests, x), append(r.Tests, model.E2ETestRecord{Test: x})
	}
	return rec
}

func TestARunOfFiftyThousandTestsIsShownInParts(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	run := diagView("o/r").Run
	rec := suiteOf(run, model.StackGo, 50_000, func(i int) model.E2EOutcome {
		if i%10_000 == 0 {
			return model.E2EFailed
		}
		return model.E2EPassed
	})
	if err := st.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	h := browserServer(t, newBrowserFake(t), use)
	first := do(h, http.MethodGet, "/api/run/e2e?repo=o/r&id=1", nil)
	if first.Code != http.StatusOK || first.Body.Len() > 3<<20 {
		t.Fatalf("%d, %d bytes", first.Code, first.Body.Len())
	}
	rep := browserJSON[model.E2ERunReport](t, h, "/api/run/e2e?repo=o/r&id=1")
	failed := 0
	for _, x := range rep.Runs[0].Tests {
		if x.Outcome == model.E2EFailed {
			failed++
		}
	}
	if r := rep.Runs[0]; len(r.Tests) != 5000 || r.TestsCut != 45_000 || r.Totals.Tests != 50_000 || failed != 5 {
		t.Errorf("%d tests, %d cut, %d failed of %+v", len(r.Tests), r.TestsCut, failed, r.Totals)
	}
	if all := browserJSON[model.E2ERunReport](t, h, "/api/run/e2e?repo=o/r&id=1&tests=all"); len(all.Runs[0].Tests) != 50_000 || all.Runs[0].TestsCut != 0 {
		t.Errorf("all = %d", len(all.Runs[0].Tests))
	}
	page := browserJSON[model.E2ERunTests](t, h, "/api/run/e2e/tests?repo=o/r&id=1&q=testcase4999&sort=slowest&limit=5")
	if page.Total != 11 || len(page.Tests) != 5 || *page.Tests[0].DurationMS < *page.Tests[4].DurationMS || page.Tests[0].Framework != model.StackGo {
		t.Errorf("page = %+v", page)
	}
	two := browserJSON[model.E2ERunTests](t, h, "/api/run/e2e/tests?repo=o/r&id=1&outcome=failed&outcome=skipped&outcome=&limit=1")
	broken := browserJSON[model.E2ERunTests](t, h, "/api/run/e2e/tests?repo=o/r&id=1&outcome=failed&limit=1")
	skipped := browserJSON[model.E2ERunTests](t, h, "/api/run/e2e/tests?repo=o/r&id=1&outcome=skipped&limit=1")
	if two.Total == 0 || two.Total != broken.Total+skipped.Total {
		t.Fatalf("%d tests failed or were skipped, want %d and %d", two.Total, broken.Total, skipped.Total)
	}
	last := browserJSON[model.E2ERunTests](t, h, "/api/run/e2e/tests?repo=o/r&id=1&limit=1000&from=49990")
	if last.Total != 50_000 || last.From != 49_990 || len(last.Tests) != 10 {
		t.Errorf("last page: %d of %d from %d", len(last.Tests), last.Total, last.From)
	}
	if past := browserJSON[model.E2ERunTests](t, h, "/api/run/e2e/tests?repo=o/r&id=1&from=60000"); past.Tests == nil || len(past.Tests) != 0 {
		t.Errorf("past the end = %+v", past)
	}
	started := time.Now()
	for range 20 {
		do(h, http.MethodGet, "/api/run/e2e/tests?repo=o/r&id=1&q=none", nil)
	}
	t.Logf("a filter over 50,000 tests takes %v", time.Since(started)/20)
	for _, bad := range []string{"outcome=x", "sort=name", "limit=x", "from=x"} {
		if code := do(h, http.MethodGet, "/api/run/e2e/tests?repo=o/r&id=1&"+bad, nil).Code; code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

func TestTheRankingsOfOnePageReadTheStoreOnce(t *testing.T) {
	t.Parallel()
	st, _ := withMemory(t)
	run := diagView("o/r").Run
	if err := st.(model.E2EStore).PutE2E(context.Background(), suiteOf(run, model.StackGo, 40, func(i int) model.E2EOutcome { return model.E2EPassed })); err != nil {
		t.Fatal(err)
	}
	gate := make(chan struct{})
	counted := &countedStore{Store: st, E2EStore: st.(model.E2EStore), before: func() { <-gate }}
	h := browserServer(t, newBrowserFake(t), func(s *Server) { s.deps.Store = counted })
	var wg sync.WaitGroup
	for _, sort := range []string{"all", "failing", "flaky", "slowest"} {
		wg.Go(func() {
			if rec := do(h, http.MethodGet, "/api/e2e/tests?repo=o/r&since=720h&sort="+sort, nil); rec.Code != http.StatusOK {
				t.Errorf("%s: %d %s", sort, rec.Code, rec.Body.String())
			}
		})
	}
	for counted.lists.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	close(gate)
	wg.Wait()
	if n := counted.lists.Load(); n != 1 {
		t.Errorf("the store was read %d times for the lists of one page", n)
	}
}

func TestAQuarantineShowsAtOnceInTheTestsOfARun(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	rec := suiteOf(diagView("o/r").Run, model.StackGo, 3, func(int) model.E2EOutcome { return model.E2EFailed })
	if err := st.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	h := browserServer(t, newBrowserFake(t), use)
	held := func() []string {
		var out []string
		for _, x := range browserJSON[model.E2ERunTests](t, h, "/api/run/e2e/tests?repo=o/r&id=1").Tests {
			if x.Quarantine != nil {
				out = append(out, x.TitlePath[0])
			}
		}
		return out
	}
	if got := held(); got != nil {
		t.Errorf("before: %v", got)
	}
	body := `{"repo":"o/r","suite":"example.com/shop/pkg1","name":"TestCase1","reason":"slow disk"}`
	if code, answer := doBody(h, http.MethodPut, "/api/flaky/quarantine", body, nil); code != http.StatusCreated {
		t.Fatalf("%d %s", code, answer)
	}
	if got := held(); !slices.Equal(got, []string{"TestCase1"}) {
		t.Errorf("after: %v", got)
	}
	if code, answer := doBody(h, http.MethodDelete, "/api/flaky/quarantine", `{"repo":"o/r","suite":"example.com/shop/pkg1","name":"TestCase1"}`, nil); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, answer)
	}
	if got := held(); got != nil {
		t.Errorf("lifted: %v", got)
	}
}

func TestResultsAreFilteredByStackPersonSystemProjectAndTag(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	put := func(id int64, framework, actor string, systems []string, tag string, outcome model.E2EOutcome) {
		run := model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Branch: fmt.Sprint("b", id), SHA: fmt.Sprint("sha", id), Workflow: "ci", CreatedAt: diagNow.Add(time.Duration(id-10) * time.Hour)}
		rec := suiteOf(run, framework, 4, func(i int) model.E2EOutcome {
			if i == 0 {
				return outcome
			}
			return model.E2EPassed
		})
		rec.Actor, rec.OS, rec.Branch = actor, systems, run.Branch
		r := &rec.Runs[0]
		r.Run.Tests[0].Tags, r.Tests[0].Test.Tags = []string{tag}, []string{tag}
		if outcome == model.E2EFailed {
			r.Run.FailureGroups = []model.E2EFailureGroup{{ID: "0123456789abcdef", Rule: 1, Message: "m", Count: 1, Tests: []string{r.Run.Tests[0].ID}}}
		}
		if err := st.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
			t.Fatal(err)
		}
	}
	put(1, model.StackGo, "ada", []string{"linux"}, "slow", model.E2EFailed)
	put(2, model.StackPytest, "ada", []string{"linux", "windows"}, "db", model.E2EPassed)
	put(3, model.StackGo, "bot", []string{"macos"}, "slow", model.E2EPassed)
	h := browserServer(t, newBrowserFake(t), use)
	for query, want := range map[string]struct{ runs, tests, failed, listed, errors int }{
		"": {3, 12, 1, 8, 1}, "framework=go": {2, 8, 1, 4, 1}, "actor=ADA": {2, 8, 1, 8, 1}, "os=windows": {1, 4, 0, 4, 0}, "branch=b3": {1, 4, 0, 4, 0},
		"tag=slow": {2, 2, 1, 1, 1}, "tag=db&framework=go": {0, 0, 0, 0, 0}, "project=nope": {0, 0, 0, 0, 0},
	} {
		fleet := browserJSON[model.E2EFleet](t, h, "/api/e2e?"+query)
		tests := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?"+query)
		failures := browserJSON[model.E2EErrors](t, h, "/api/e2e/errors?"+query)
		if fleet.RunCount != want.runs || fleet.Totals.Tests != want.tests || fleet.Totals.Failed != want.failed || tests.Total != want.listed || failures.Total != want.errors {
			t.Errorf("%q: %d runs, %+v, %d tests, %d errors", query, fleet.RunCount, fleet.Totals, tests.Total, failures.Total)
		}
		if f := fleet.Facets; !slices.Equal(f.Frameworks, []string{"go", "pytest"}) || !slices.Equal(f.OS, []string{"linux", "macos", "windows"}) || !slices.Equal(f.Actors, []string{"ada", "bot"}) || !slices.Equal(f.Tags, []string{"db", "slow"}) || len(f.Branches) != 3 {
			t.Errorf("%q: the choices must not depend on what is chosen: %+v", query, f)
		}
	}
	if hours := browserJSON[model.E2EFleet](t, h, "/api/e2e?step=hour").Trend; len(hours) != 3 || hours[0].FailedRuns != 1 || hours[0].Totals.Tests != 4 {
		t.Errorf("hours = %+v", hours)
	}
	if named := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?q=testcase2"); named.Total != 2 {
		t.Errorf("by name = %+v", named)
	}
	for _, bad := range []string{"/api/e2e?os=amiga", "/api/e2e?step=week", "/api/e2e/tests?sort=flaky&severity=x"} {
		if code := do(h, http.MethodGet, bad, nil).Code; code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

func TestFlakyTestsHaveABand(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	for i := range int64(10) {
		run := model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: i + 1, Attempt: 1}, SHA: fmt.Sprint("sha", i), Workflow: "ci", CreatedAt: diagNow.Add(time.Duration(i-20) * time.Hour)}
		rec := browserRecord(run, model.E2EPassed, nil)
		if r := &rec.Runs[0]; i < 1 {
			r.Run.Tests[0].Outcome, r.Tests[0].Test.Outcome = model.E2EFlaky, model.E2EFlaky
		}
		if i < 5 {
			rec.Runs[0].Run.Tests[1].Outcome, rec.Runs[0].Tests[1].Test.Outcome = model.E2EFlaky, model.E2EFlaky
		}
		if err := st.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
			t.Fatal(err)
		}
	}
	h := browserServer(t, newBrowserFake(t), use)
	all := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?sort=flaky")
	if all.Total != 2 || *all.Severity != (model.E2ESeverity{Often: 1, Sometimes: 1}) || all.Tests[0].Severity != model.E2EFlakyOften {
		t.Errorf("all = %+v, %+v", all.Severity, all.Tests)
	}
	some := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?sort=flaky&severity=sometimes")
	if some.Total != 1 || some.Tests[0].Severity != model.E2EFlakySometimes || *some.Severity != *all.Severity {
		t.Errorf("some = %+v, %+v", some.Severity, some.Tests)
	}
}
