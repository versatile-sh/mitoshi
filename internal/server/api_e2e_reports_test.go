package server

import (
	"context"
	"encoding/csv"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	totalError = "aaaaaaaaaaaaaaaa"
	clickError = "bbbbbbbbbbbbbbbb"
)

func failedRun(repo string, id int64, before time.Duration, groups ...model.E2EFailureGroup) model.E2ERecord {
	run := model.Run{RunRef: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1}, SHA: "abc1234", Workflow: "ci", CreatedAt: diagNow.Add(-before)}
	rec := browserRecord(run, model.E2EFailed, nil)
	rec.RefClass, rec.Branch, rec.Runs[0].Run.FailureGroups = model.RefDefault, "main", groups
	return rec
}

func putAll(t *testing.T, st model.Store, list ...model.E2ERecord) {
	t.Helper()
	for _, rec := range list {
		if err := st.(model.E2EStore).PutE2E(context.Background(), rec); err != nil {
			t.Fatal(err)
		}
	}
}

func groupOf(id, message string, count int, took *int64) model.E2EFailureGroup {
	return model.E2EFailureGroup{ID: id, Rule: 2, Message: message, Count: count, DurationMS: took, Tests: []string{payID}}
}

func csvRows(t *testing.T, body string) [][]string {
	t.Helper()
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatalf("%v in %q", err, body)
	}
	return rows
}

func TestBrowserErrorsAreCountedOverTheRange(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	took := int64(1500)
	putAll(t, st,
		failedRun("o/r", 100, 72*time.Hour, groupOf(totalError, "Error: total", 2, &took)),
		failedRun("o/r", 101, 2*time.Hour, groupOf(totalError, "Error: total", 2, &took), groupOf(clickError, "Error: click", 3, nil)),
		failedRun("o/r", 102, time.Hour, groupOf(totalError, "Error: total", 1, nil)),
	)
	h := browserServer(t, newBrowserFake(t), use)
	first := browserJSON[model.E2EErrors](t, h, "/api/e2e/errors?limit=1")
	if first.Total != 2 || first.Failures != 8 || !first.CanReadText || len(first.Errors) != 1 || first.Coverage.Runs != 3 || first.Coverage.Truncated {
		t.Fatalf("first page = %+v", first)
	}
	if e := first.Errors[0]; e.ID != totalError || e.Repo != "o/r" || e.Message != "Error: total" || e.Count != 5 || e.Tests != 1 || e.Runs != 3 || *e.DurationMS != 3000 ||
		e.Last.RunID != 102 || e.Last.Branch != "main" || !e.FirstAt.Equal(diagNow.Add(-72*time.Hour)) || !slices.Equal(e.Frameworks, []string{model.E2EPlaywright}) {
		t.Errorf("error = %+v", e)
	}
	second := browserJSON[model.E2EErrors](t, h, "/api/e2e/errors?limit=1&cursor="+first.Next)
	if len(second.Errors) != 1 || second.Errors[0].ID != clickError || second.Errors[0].DurationMS != nil || second.Next != "" {
		t.Errorf("second page = %+v", second)
	}
	if day := browserJSON[model.E2EErrors](t, h, "/api/e2e/errors?since=24h&repo=o/r"); day.Failures != 6 || day.Errors[0].Runs != 2 {
		t.Errorf("one day = %+v", day)
	}
	hit := browserJSON[model.E2EErrorTests](t, h, "/api/e2e/errors/tests?repo=o/r&error="+clickError)
	if hit.Error == nil || hit.Error.Message != "Error: click" || hit.Total != 1 || hit.Tests[0].ID != payID || hit.Tests[0].Spec != "e2e/pay.spec.ts" || hit.Tests[0].Project != "chromium" ||
		!slices.Equal(hit.Tests[0].TitlePath, []string{"Pay", "card"}) || hit.Tests[0].Last.RunID != 101 {
		t.Errorf("tests of the error = %+v", hit)
	}
	if none := browserJSON[model.E2EErrorTests](t, h, "/api/e2e/errors/tests?repo=o/r&error=cccccccccccccccc"); none.Error != nil || none.Tests == nil || none.Total != 0 {
		t.Errorf("an error of no run = %+v", none)
	}
	for target, want := range map[string]int{
		"/api/e2e/errors?cursor=eA": http.StatusBadRequest, "/api/e2e/errors?format=xml": http.StatusBadRequest, "/api/e2e/errors?repo=o/other": http.StatusNotFound,
		"/api/e2e/errors/tests?error=" + totalError:                    http.StatusBadRequest,
		"/api/e2e/errors/tests?repo=o/r&error=../x":                    http.StatusBadRequest,
		"/api/e2e/errors/tests?repo=o/other&error=" + totalError:       http.StatusNotFound,
		"/api/e2e/errors/tests?repo=o/r&cursor=eA&error=" + totalError: http.StatusBadRequest,
	} {
		if code := do(h, http.MethodGet, target, nil).Code; code != want {
			t.Errorf("%s: %d, want %d", target, code, want)
		}
	}
}

func TestBrowserErrorTextNeedsExport(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source, f.srv.deps.Branches = newBrowserFake(t), &model.BranchBook{}
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	putAll(t, f.store, failedRun("o/web", 1, time.Hour, groupOf(totalError, "secret text", 2, nil)), failedRun("o/secret", 2, time.Hour, groupOf(clickError, "secret text", 9, nil)))
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	routes := []string{
		"/api/e2e/errors?repo=o/web", "/api/e2e/errors?repo=o/web&format=csv", "/api/e2e/errors/tests?repo=o/web&error=" + totalError, "/api/run/e2e?repo=o/web&id=1&format=csv",
	}
	for _, target := range routes {
		if code := do(f.h, http.MethodGet, target, nil).Code; code != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d", target, code)
		}
		if code := f.get(strings.Replace(target, "o/web", "o/secret", 1), carol).Code; code != http.StatusNotFound {
			t.Errorf("foreign %s: %d", target, code)
		}
		read, hidden := f.get(target, alice), f.get(target, carol)
		if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), "secret text") {
			t.Errorf("with export %s: %d %s", target, read.Code, read.Body.String())
		}
		if hidden.Code != http.StatusOK || strings.Contains(hidden.Body.String(), "secret text") || !strings.Contains(hidden.Body.String(), "o/web") {
			t.Errorf("without export %s: %d %s", target, hidden.Code, hidden.Body.String())
		}
	}
	if body := f.get("/api/e2e/errors?repo=o/web", carol).Body.String(); !strings.Contains(body, `"can_read_text":false`) || !strings.Contains(body, `"count":2`) {
		t.Errorf("the counts stay without the text: %s", body)
	}
}

func TestEveryBrowserListIsSavedWhole(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	const evil = "=HYPERLINK(\"http://x\")"
	var list []model.E2ERecord
	for i := range 3 {
		rec := failedRun("o/r", int64(100+i), time.Duration(9-i)*time.Hour, groupOf(totalError, "\n=1+1", 2, nil), groupOf(strconv.Itoa(i)+totalError[1:], "@sum", 1, nil))
		rec.Branch, rec.Workflow = evil, "-1"
		tests := rec.Runs[0].Run.Tests
		tests[1].Spec, tests[1].TitlePath, tests[1].Project, tests[1].DurationMS, tests[1].Retries = "+a.spec.ts", []string{evil, "a, \"b\""}, "@all", nil, nil
		rec.Runs[0].Run.Totals.Flaky = nil
		if i == 0 {
			tests[1].Outcome = model.E2EFailed
		}
		list = append(list, rec)
	}
	putAll(t, st, list...)
	h := browserServer(t, newBrowserFake(t), use)
	for _, want := range []struct {
		target, name string
		rows         int
		cell         string
	}{
		{"/api/e2e?limit=1", "e2e-runs", 3, "'-1"},
		{"/api/e2e?limit=1&since=8h", "e2e-runs", 2, "'" + evil},
		{"/api/e2e/suites?limit=1", "e2e-suites", 1, "playwright"},
		{"/api/e2e/specs?limit=1", "e2e-specs", 2, "'+a.spec.ts"},
		{"/api/e2e/tests?limit=1", "e2e-tests", 2, "'@all"},
		{"/api/e2e/tests?spec=e2e/pay.spec.ts", "e2e-tests", 1, payID},
		{"/api/e2e/tests?sort=failing&limit=1", "e2e-failing", 2, "'@all"},
		{"/api/e2e/tests?sort=flaky&limit=1", "e2e-flaky", 1, "'" + evil + " > a, \"b\""},
		{"/api/e2e/tests?sort=slowest&limit=1", "e2e-slowest", 1, payID},
		{"/api/e2e/errors?limit=1", "e2e-errors", 4, "'\n=1+1"},
		{"/api/e2e/errors?since=1h", "e2e-errors", 0, ""},
		{"/api/e2e/errors/tests?repo=o/r&error=" + totalError, "e2e-error-tests", 1, payID},
		{"/api/e2e/errors/tests?repo=o/r&error=cccccccccccccccc", "e2e-error-tests", 0, ""},
		{"/api/e2e/history?repo=o/r&test=" + payID, "e2e-history", 3, "'-1"},
		{"/api/run/e2e?repo=o/r&id=1", "e2e-run-1", 2, "secret text"},
	} {
		target := want.target
		sep := "?"
		if strings.Contains(target, "?") {
			sep = "&"
		}
		rec := do(h, http.MethodGet, target+sep+"format=csv", nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" || rec.Header().Get("Cache-Control") != "no-store" ||
			rec.Header().Get("Content-Disposition") != `attachment; filename="`+want.name+`.csv"` {
			t.Errorf("%s: %d %v", target, rec.Code, rec.Header())
			continue
		}
		rows := csvRows(t, rec.Body.String())
		if len(rows) != want.rows+1 {
			t.Errorf("%s: %d rows, want %d and the names of the columns", target, len(rows), want.rows)
			continue
		}
		found := want.cell == ""
		for i, row := range rows {
			for _, cell := range row {
				found = found || i > 0 && cell == want.cell
				if cell != "" && strings.ContainsAny(cell[:1], "=+-@\t\r\n") {
					t.Errorf("%s: %q would run as a formula", target, cell)
				}
			}
		}
		if !found {
			t.Errorf("%s has no cell %q:\n%v", target, want.cell, rows)
		}
	}
	rows := csvRows(t, do(h, http.MethodGet, "/api/e2e?format=csv", nil).Body.String())
	if at := slices.Index(rows[0], "flaky"); at < 0 || rows[len(rows)-1][at] != "" {
		t.Errorf("a count the report cannot tell must be an empty cell: %v", rows)
	}
	for _, target := range []string{"/api/e2e?format=xml", "/api/e2e/suites?format=xml", "/api/e2e/specs?format=xml", "/api/e2e/tests?format=xml", "/api/e2e/history?repo=o/r&format=xml&test=" + payID, "/api/run/e2e?repo=o/r&id=1&format=xml"} {
		if code := do(h, http.MethodGet, target, nil).Code; code != http.StatusBadRequest {
			t.Errorf("%s: %d", target, code)
		}
	}
}

func TestTheFlakyListHoldsOnlyTestsWithASign(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	putAll(t, st, failedRun("o/r", 100, 3*time.Hour), failedRun("o/r", 101, 2*time.Hour))
	h := browserServer(t, newBrowserFake(t), use)
	if got := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?sort=flaky"); got.Total != 0 || got.Tests == nil || got.Coverage.Runs != 2 {
		t.Errorf("a test that always fails is not flaky: %+v", got)
	}
	passed := failedRun("o/r", 102, time.Hour)
	passed.Runs[0].Run.Tests[0].Outcome = model.E2EPassed
	putAll(t, st, passed)
	h = browserServer(t, newBrowserFake(t), use)
	if got := browserJSON[model.E2ETests](t, h, "/api/e2e/tests?sort=flaky"); got.Total != 1 || got.Tests[0].ID != payID || got.Tests[0].MixedCommits != 1 {
		t.Errorf("flaky = %+v", got)
	}
	if got := browserJSON[model.E2ETests](t, h, "/api/e2e/tests"); got.Total != 2 {
		t.Errorf("the other rankings keep every test: %+v", got)
	}
}

type longHistory struct {
	model.Store
	model.E2EStore
	runs int
}

func (l longHistory) E2ERuns(_ context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	list := make([]model.E2ERunSummary, min(l.runs, w.Runs))
	for i := range list {
		list[i] = model.E2ERunSummary{Repo: repo, RunID: int64(l.runs - i), RunAttempt: 1, At: diagNow.Add(-time.Duration(i) * time.Hour), Framework: model.E2EPlaywright, Totals: model.E2ETotals{Tests: 5, Passed: 5}, Specs: 2}
	}
	return list, len(list) < l.runs, nil
}

func TestTheRunsOfAWholeMonthAreCounted(t *testing.T) {
	t.Parallel()
	base, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	h := browserServer(t, newBrowserFake(t), func(s *Server) {
		s.deps.Store = longHistory{Store: base, E2EStore: base.(model.E2EStore), runs: 720}
	})
	f := browserJSON[model.E2EFleet](t, h, "/api/e2e?repo=o/r")
	if f.RunCount != 720 || f.Coverage.Truncated || len(f.Trend) != 31 || *f.Trend[0].Tests != 5 {
		t.Errorf("%d runs over %d days, truncated %v", f.RunCount, len(f.Trend), f.Coverage.Truncated)
	}
}
