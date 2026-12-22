package server

import (
	"context"
	"net/http"
	"slices"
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
		"/api/e2e/errors?cursor=eA": http.StatusBadRequest, "/api/e2e/errors?repo=o/other": http.StatusNotFound,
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
		"/api/e2e/errors?repo=o/web", "/api/e2e/errors/tests?repo=o/web&error=" + totalError,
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
