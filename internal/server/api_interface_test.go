package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/a11y"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

type fakeInterface struct {
	*fakeBase
	down bool
}

func interfaceReport(t *testing.T, view string, broken []string, controls ...string) model.UIReport {
	t.Helper()
	b := uicover.NewBuilder()
	list := make([]string, len(controls))
	for i, c := range controls {
		name, used := strings.CutSuffix(c, "+")
		list[i] = fmt.Sprintf(`{"role":"button","name":%q,"used":%v,"box":[1,2,30,40]}`, name, used)
	}
	line := fmt.Sprintf(`{"format":"mitoshi.interface/1","tool":"playwright","spec":"a.spec.ts","title":["pays"],"view":%q,"viewport":[1280,720],"elements":[%s]}`, view, strings.Join(list, ","))
	if err := b.Read(strings.NewReader(line)); err != nil {
		t.Fatal(err)
	}
	check := a11y.Check{Tool: "axe", View: view}
	for _, name := range broken {
		check.Found = append(check.Found, a11y.Finding{Rule: "button-name", Title: "Buttons need a name", Severity: model.A11yCritical, WCAG: []string{"4.1.2"}, Nodes: []a11y.Node{{Role: "button", Name: name, Message: "secret words"}}})
	}
	return uicover.Report([]*uicover.Artifact{{Name: "browser", Coverage: b.Part(), Checks: []a11y.Check{check}}})
}

func (f *fakeInterface) UIReport(_ context.Context, run model.Run, _ []string) (model.UIReport, error) {
	if f.down {
		return model.UIReport{}, errors.New("storage is down")
	}
	t := &testing.T{}
	if run.Branch == "main" {
		return interfaceReport(t, "/pay", []string{"Pay"}, "Pay+"), nil
	}
	return interfaceReport(t, "/pay", []string{"Pay", "=Send"}, "Pay", "=Send", "Back+"), nil
}

func interfaceRoutes(repo string) []string {
	run := "?repo=" + repo + "&id=1"
	return []string{"/api/run/interface" + run, "/api/run/interface/view" + run + "&view=" + url.QueryEscape("/pay"), "/api/run/a11y" + run, "/api/pr/interface?repo=" + repo + "&number=7"}
}

func interfaceServer(t *testing.T, mutate func(*Server, *fakeInterface)) http.Handler {
	t.Helper()
	src := &fakeInterface{fakeBase: &fakeBase{fakeBrowser: newBrowserFake(t), head: []model.Run{headRun("o/r")}}}
	_, use := withMemory(t)
	return browserServer(t, src.fakeBrowser, func(s *Server) {
		use(s)
		s.deps.Source, s.deps.PRs = src, &fakePRs{list: []model.PRSummary{{Repo: "o/r", Number: 7, Base: "main", HeadSHA: "abc1234"}}}
		if mutate != nil {
			mutate(s, src)
		}
	})
}

func TestTheInterfaceOfARunIsComparedWithItsBase(t *testing.T) {
	t.Parallel()
	h, routes := interfaceServer(t, nil), interfaceRoutes("o/r")
	c := browserJSON[model.UIRunCoverage](t, h, routes[0])
	if c.Change == nil || *c.Change != (model.UIChange{New: 2, Untested: 1, Lost: 1}) || c.Base.RunID != 90 || *c.Total != (model.UICount{Controls: 3, Used: 1}) {
		t.Errorf("coverage = %+v, change %+v", c, c.Change)
	}
	v := browserJSON[model.UIViewMap](t, h, routes[1])
	if len(v.Controls) != 3 || len(v.Tests) != 1 || len(v.Problems) != 2 || !v.Checked || v.Problems[0].Message == "" {
		t.Errorf("view = %+v", v)
	}
	a := browserJSON[model.A11yRun](t, h, routes[2])
	if a.Change == nil || *a.Change != (model.A11yChange{New: 1, Known: 1}) || !a.CanReadDetail || a.Rules[0].WCAG[0].Number != "4.1.2" {
		t.Errorf("accessibility = %+v, change %+v", a, a.Change)
	}
	p := browserJSON[model.UIPull](t, h, routes[3])
	if len(p.Runs) != 1 || p.Runs[0].Change.Untested != 1 || p.Runs[0].Access.New != 1 || p.SHA != "abc1234" {
		t.Errorf("pull request = %+v", p)
	}
	for target, want := range map[string]int{
		"/api/run/interface/view?repo=o/r&id=1&view=/nowhere": http.StatusNotFound, "/api/run/interface/view?repo=o/r&id=1": http.StatusBadRequest,
		"/api/run/interface/view?repo=o/r&id=1&view=" + strings.Repeat("a", 500): http.StatusBadRequest,
		"/api/run/interface?repo=o/r&id=1&format=xml":                            http.StatusBadRequest,
		"/api/run/a11y?repo=o/other&id=1":                                        http.StatusNotFound,
		"/api/pr/interface?repo=o/r&number=0":                                    http.StatusBadRequest,
		"/api/interface?format=csv&list=tests":                                   http.StatusBadRequest,
		"/api/interface?ref=main":                                                http.StatusBadRequest,
	} {
		if code := do(h, http.MethodGet, target, nil).Code; code != want {
			t.Errorf("%s: %d, want %d", target, code, want)
		}
	}
}

func TestTheInterfaceOverTimeReadsWhatIsStored(t *testing.T) {
	t.Parallel()
	at := time.Now().Add(-time.Hour)
	st, use := withMemory(t)
	keep := func(id int64, class string, broken ...string) {
		run := model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Workflow: "e2e", CreatedAt: at.Add(time.Duration(id) * time.Minute)}
		if err := st.(model.UIStore).PutUI(t.Context(), uicover.Record(run, class, interfaceReport(t, "/pay", broken, "Pay+", "Back"))); err != nil {
			t.Fatal(err)
		}
	}
	keep(11, model.RefDefault, "Pay")
	keep(12, model.RefDefault, "Pay", "Back")
	keep(13, model.RefPR)
	h := interfaceServer(t, func(s *Server, _ *fakeInterface) { use(s) })
	f := browserJSON[model.UIFleet](t, h, "/api/interface?repo=o/r")
	if len(f.Repos) != 1 || f.Repos[0].Runs != 2 || *f.Repos[0].Latest.Total.Share() != 0.5 || len(f.Trend) == 0 || len(f.Views) != 1 || f.Rules[0].Runs != 2 || f.Rules[0].Problems != 2 {
		t.Errorf("fleet = %+v", f)
	}
	if !f.Coverage.StoredHistory || f.Coverage.Repos != 1 || f.Coverage.RunsPerRepo == 0 {
		t.Errorf("coverage = %+v", f.Coverage)
	}
	if other := browserJSON[model.UIFleet](t, h, "/api/interface?repo=o/r&ref=pr"); other.Repos[0].Latest.RunID != 13 {
		t.Errorf("pull requests = %+v", other.Repos)
	}
	for _, want := range []struct {
		target string
		rows   int
		first  string
	}{
		{"/api/interface?repo=o/r&format=csv", 3, "repo,run_id,run_attempt"},
		{"/api/interface?repo=o/r&format=csv&list=views", 2, "repo,workflow,run_id,run_attempt,view"},
		{"/api/interface?repo=o/r&format=csv&list=rules", 2, "repo,workflow,rule,tool"},
		{interfaceRoutes("o/r")[0] + "&format=csv", 4, "repo,run_id,run_attempt,view"},
		{interfaceRoutes("o/r")[2] + "&format=csv", 3, "repo,run_id,run_attempt,rule"},
	} {
		target := want.target
		rec := do(h, http.MethodGet, target, nil)
		rows := csvRows(t, rec.Body.String())
		if rec.Code != http.StatusOK || len(rows) != want.rows || !strings.HasPrefix(strings.Join(rows[0], ","), want.first) {
			t.Errorf("%s: %d %v", target, rec.Code, rows)
		}
		if strings.Contains(rec.Body.String(), ",=Send") {
			t.Errorf("%s has a cell that a spreadsheet would run", target)
		}
	}
}

func TestARunThatEndedKeepsWhatItsTestsLeftAboutTheInterface(t *testing.T) {
	t.Parallel()
	st, use := withMemory(t)
	var tests *e2e.Service
	interfaceServer(t, func(s *Server, src *fakeInterface) {
		use(s)
		tests = e2e.New(e2e.Config{Source: src, Store: st})
		s.deps.E2E = tests
	})
	go tests.Work(t.Context())
	run := diagView("o/r")
	tests.Completed(nil)(run)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, ok, err := st.(model.UIStore).UIRun(t.Context(), run.Run.RunRef); ok || err != nil {
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		if time.Now().After(end) {
			t.Fatal("nobody opened the page of the run, and its interface was not kept")
		}
	}
}

func TestTheInterfaceIsForPeopleWhoCanReadTheRun(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source = &fakeInterface{fakeBase: &fakeBase{fakeBrowser: newBrowserFake(t), head: []model.Run{headRun("o/web")}}}
	f.srv.deps.Branches = &model.BranchBook{}
	f.srv.deps.PRs = &fakePRs{list: []model.PRSummary{{Repo: "o/web", Number: 7, Base: "main", HeadSHA: "abc1234"}}}
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	foreign := interfaceRoutes("o/secret")
	for i, target := range interfaceRoutes("o/web") {
		if code := do(f.h, http.MethodGet, target, nil).Code; code != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d", target, code)
		}
		if code := f.get(foreign[i], carol).Code; code != http.StatusNotFound {
			t.Errorf("foreign %s: %d", foreign[i], code)
		}
		if rec := f.get(target, carol); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "secret words") {
			t.Errorf("without export %s: %d %s", target, rec.Code, rec.Body.String())
		}
	}
	a11yRoute := interfaceRoutes("o/web")[2]
	if body := f.get(a11yRoute, alice).Body.String(); !strings.Contains(body, "secret words") || !strings.Contains(body, `"can_read_detail":true`) {
		t.Errorf("with export: %s", body)
	}
	if body := f.get(a11yRoute+"&format=csv", carol).Body.String(); strings.Contains(body, "secret words") {
		t.Errorf("the CSV shows it without export: %s", body)
	}
}

func TestAnInterfaceThatCannotBeReadIsAProblemNotAnEmptyPage(t *testing.T) {
	t.Parallel()
	h := interfaceServer(t, func(_ *Server, f *fakeInterface) { f.down = true })
	for _, target := range interfaceRoutes("o/r")[:3] {
		if rec := do(h, http.MethodGet, target, nil); rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "storage is down") {
			t.Errorf("%s: %d %s", target, rec.Code, rec.Body.String())
		}
	}
	none := browserJSON[model.UIRunCoverage](t, diagServer(t, newDiagFake(), nil), interfaceRoutes("o/r")[0])
	if none.Total != nil || none.Controls == nil || none.Views == nil {
		t.Errorf("a source without artifacts = %+v", none)
	}
}
