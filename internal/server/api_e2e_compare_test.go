package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type fakeBase struct {
	*fakeBrowser
	head    []model.Run
	noTests bool
	hold    chan struct{}
}

func (f *fakeBase) E2EReport(ctx context.Context, run model.Run, globs []string) (model.E2ERecord, error) {
	if f.hold != nil {
		<-f.hold
	}
	if f.noTests {
		return model.E2ERecord{Ref: run.RunRef, At: run.CreatedAt, Coverage: []model.CoverageNote{}}, nil
	}
	if run.Branch == "main" {
		return browserRecord(run, model.E2EPassed, nil), nil
	}
	return f.fakeBrowser.E2EReport(ctx, run, globs)
}

func (f *fakeBase) DefaultBranch(context.Context, string) (string, error) { return "main", nil }

func (f *fakeBase) PullOfRun(context.Context, model.Run) (model.RunPull, bool, error) {
	return model.RunPull{Number: 7, Base: "main"}, true, nil
}

func (f *fakeBase) RunsBefore(_ context.Context, run model.Run, branch string) ([]model.Run, error) {
	at := run.CreatedAt.Add(-time.Hour)
	return []model.Run{{
		RunRef: model.RunRef{Provider: "github", Repo: run.Repo, ID: 90, Attempt: 1}, Branch: branch, SHA: "base", Workflow: run.Workflow,
		Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at, StartedAt: &at,
	}}, nil
}

func (f *fakeBase) RunsOf(context.Context, string, string) ([]model.Run, error) { return f.head, nil }

func (f *fakeBase) ChangedFiles(context.Context, string, int) ([]string, bool, error) {
	return []string{"web/e2e/pay.spec.ts"}, true, nil
}

func headRun(repo string) model.Run {
	run := diagView(repo).Run
	run.Event, run.Jobs = "pull_request", nil
	return run
}

func compareRoutes(repo string) []string {
	return []string{"/api/run/e2e/compare?repo=" + repo + "&id=1", "/api/pr/e2e?repo=" + repo + "&number=7"}
}

func TestTheComparisonShowsNamesAndKeepsErrorsForExport(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source, f.srv.deps.Branches = &fakeBase{fakeBrowser: newBrowserFake(t), head: []model.Run{headRun("o/web")}}, &model.BranchBook{}
	f.srv.deps.PRs = &fakePRs{list: []model.PRSummary{{Repo: "o/web", Number: 7, Base: "main", HeadSHA: "abc1234"}}}
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	foreign := compareRoutes("o/secret")
	for i, target := range compareRoutes("o/web") {
		if code := do(f.h, http.MethodGet, target, nil).Code; code != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d", target, code)
		}
		if code := f.get(foreign[i], carol).Code; code != http.StatusNotFound {
			t.Errorf("foreign %s: %d", foreign[i], code)
		}
		for who, c := range map[string]struct {
			session *http.Cookie
			detail  bool
		}{"alice": {alice, true}, "carol": {carol, false}} {
			rec := f.get(target, c.session)
			body := rec.Body.String()
			if rec.Code != http.StatusOK || strings.Contains(body, "secret text") != c.detail || strings.Contains(body, `"can_read_detail":true`) != c.detail {
				t.Errorf("%s %s: %d %s", who, target, rec.Code, body)
			}
			if !strings.Contains(body, `"title_path":["Pay","card"]`) || !strings.Contains(body, `"new":{"count":1`) {
				t.Errorf("%s %s has no names: %s", who, target, body)
			}
		}
	}
}

func TestTheComparisonOfARunSaysWhatItsReportSays(t *testing.T) {
	t.Parallel()
	_, use := withMemory(t)
	src := &fakeBase{fakeBrowser: newBrowserFake(t), head: []model.Run{headRun("o/r")}}
	prs := &fakePRs{list: []model.PRSummary{{Repo: "o/r", Number: 7, Base: "main", HeadSHA: "abc1234"}}}
	h := browserServer(t, src.fakeBrowser, func(s *Server) {
		use(s)
		s.deps.Source, s.deps.PRs = src, prs
	})
	got := browserJSON[model.E2EComparison](t, h, compareRoutes("o/r")[0])
	if len(got.Runs) != 1 || got.PullRequest != 7 || got.BaseBranch != "main" || got.Runs[0].Base.RunID != 90 {
		t.Fatalf("comparison = %+v", got)
	}
	one := got.Runs[0]
	if one.Failed.New.Count != 1 || one.Failed.New.Tests[0].ID != payID || one.Failed.New.Tests[0].Error == "" || one.Changed.Count != 2 {
		t.Errorf("rows = %+v, changed %+v", one.Failed.New, one.Changed)
	}
	if rep := browserJSON[model.E2ERunReport](t, h, "/api/run/e2e?repo=o/r&id=1"); rep.Runs[0].Tests[0].Failure != model.E2EFailureNew {
		t.Errorf("the report says %q", rep.Runs[0].Tests[0].Failure)
	}
	pull := browserJSON[model.E2EPullReport](t, h, compareRoutes("o/r")[1])
	if pull.Repo != "o/r" || pull.Number != 7 || pull.SHA != "abc1234" || len(pull.Runs) != 1 || pull.Runs[0].Runs[0].Failed.New.Count != 1 || !pull.Runs[0].CanReadDetail {
		t.Errorf("pull request = %+v", pull)
	}
}

func TestTheComparisonAnswersWhatItKnows(t *testing.T) {
	t.Parallel()
	prs := &fakePRs{list: []model.PRSummary{{Repo: "o/r", Number: 7, Base: "main", HeadSHA: "abc1234"}}}
	serve := func(src model.Source, prs model.PRSource) http.Handler {
		return browserServer(t, newBrowserFake(t), func(s *Server) {
			s.deps.Source = src
			if prs != nil {
				s.deps.PRs = prs
			}
		})
	}
	routes := compareRoutes("o/r")
	none := serve(&fakeBase{fakeBrowser: newBrowserFake(t), noTests: true, head: []model.Run{headRun("o/r")}}, prs)
	if c := browserJSON[model.E2EComparison](t, none, routes[0]); c.Runs == nil || len(c.Runs) != 0 {
		t.Errorf("no browser tests = %+v", c)
	}
	if p := browserJSON[model.E2EPullReport](t, none, routes[1]); p.Runs == nil || len(p.Runs) != 0 || p.Reading+p.Looking+p.NotRead != 0 {
		t.Errorf("a pull request without browser tests = %+v", p)
	}

	plain := serve(newBrowserFake(t), prs)
	if c := browserJSON[model.E2EComparison](t, plain, routes[0]); len(c.Runs) != 1 || c.Runs[0].Base != nil || c.Runs[0].NoBase == "" || c.Runs[0].Failed.Unknown.Count != 1 {
		t.Errorf("a source that cannot look for a base = %+v", c)
	}
	if p := browserJSON[model.E2EPullReport](t, plain, routes[1]); p.Runs == nil || len(p.Runs) != 0 {
		t.Errorf("a source that cannot list runs = %+v", p)
	}

	for target, want := range map[string]int{
		"/api/pr/e2e?repo=o/r&number=x": http.StatusBadRequest, "/api/pr/e2e?repo=o/r&number=0": http.StatusBadRequest, "/api/pr/e2e?number=7": http.StatusBadRequest,
		"/api/pr/e2e?repo=o/other&number=7": http.StatusNotFound, "/api/pr/e2e?repo=o/r&number=8": http.StatusBadGateway, "/api/run/e2e/compare?repo=o/other&id=1": http.StatusNotFound,
	} {
		if code := do(plain, http.MethodGet, target, nil).Code; code != want {
			t.Errorf("%s: %d, want %d", target, code, want)
		}
	}
	if code := do(serve(newBrowserFake(t), nil), http.MethodGet, routes[1], nil).Code; code != http.StatusNotFound {
		t.Errorf("a server without pull requests: %d", code)
	}
}

func TestTheComparisonOfAPullRequestAnswersBeforeEverythingIsRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, comparesWithoutAllReports)
}

func comparesWithoutAllReports(t *testing.T) {
	src := &fakeBase{fakeBrowser: newBrowserFake(t), head: []model.Run{headRun("o/r")}, hold: make(chan struct{})}
	t.Cleanup(func() { close(src.hold) })
	h := browserServer(t, src.fakeBrowser, func(s *Server) {
		s.deps.Source, s.deps.PRs = src, &fakePRs{list: []model.PRSummary{{Repo: "o/r", Number: 7, Base: "main", HeadSHA: "abc1234"}}}
	})
	brief := func(r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Millisecond)
		t.Cleanup(cancel)
		*r = *r.WithContext(ctx)
	}
	routes := compareRoutes("o/r")
	if rec := do(h, http.MethodGet, routes[0], brief); rec.Code != http.StatusServiceUnavailable || problemOf(t, rec)["code"] != "not_ready" || rec.Header().Get("Retry-After") == "" {
		t.Errorf("a run: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, http.MethodGet, routes[1], brief); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"looking":1`) {
		t.Errorf("a pull request: %d %s", rec.Code, rec.Body)
	}
}
