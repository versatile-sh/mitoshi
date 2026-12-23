package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/fleet/figures"
)

type lendingHub struct{ *fakeHub }

func (h lendingHub) Lend(_ context.Context, repo string) ([]model.RunSummary, bool) {
	rows := h.Runs(repo)
	return rows, len(rows) >= 30
}

func fleetRow(repo, branch string, id int64, at time.Time, end model.Conclusion) model.RunSummary {
	return model.RunSummary{
		RunRef: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1}, Workflow: "CI", Branch: branch, Event: "push",
		Actor: "ana", Status: model.StatusCompleted, Conclusion: end, CreatedAt: at,
	}
}

func answerOf[T any](t *testing.T, get func(path string) (int, string), path string) (out T) {
	t.Helper()
	code, body := get(path)
	if code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, code, body)
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("%s: %v in %s", path, err, body)
	}
	return out
}

func TestAnAnswerOverManyRepositoriesHoldsOnlyWhatTheCallerMayRead(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	for i, repo := range []string{"o/web", "o/infra-core", "o/secret"} {
		f.hub.runs[repo] = []model.RunSummary{fleetRow(repo, "branch-of-"+strings.TrimPrefix(repo, "o/"), int64(i+1), f.now.Add(-time.Hour), model.ConclusionFailure)}
	}
	admin, contractor := f.signIn(t, "ada", []string{"platform"}, "ada"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("ada", "o/web", "o/infra-core", "o/secret")
	f.allow("carol", "o/web", "o/infra-core", "o/secret")
	f.srv.opt.Repos = []string{"o/web", "o/infra-core", "o/secret"}
	f.srv.resyncAPI()
	as := func(c *http.Cookie) func(string) (int, string) {
		return func(path string) (int, string) {
			rec := f.get(path, c)
			return rec.Code, rec.Body.String()
		}
	}
	for name, c := range map[string]struct {
		who   *http.Cookie
		repos []string
	}{"admin": {admin, []string{"o/infra-core", "o/secret", "o/web"}}, "contractor": {contractor, []string{"o/web"}}} {
		p := answerOf[figures.Page](t, as(c.who), "/api/fleet/runs?since=24h")
		var got []string
		for _, r := range p.Runs {
			got = append(got, r.Repo)
		}
		slices.Sort(got)
		if !slices.Equal(got, c.repos) || p.Repos != len(c.repos) || p.Total != len(c.repos) || p.Failed != len(c.repos) || p.InRange != len(c.repos) {
			t.Errorf("%s: %+v, want the runs of %v alone in the list and in every count", name, p, c.repos)
		}
		o := answerOf[figures.Filters](t, as(c.who), "/api/fleet/options").Branch
		if o.Total != len(c.repos) || len(o.Options) != len(c.repos) || (len(c.repos) == 1 && o.Options[0] != "branch-of-web") {
			t.Errorf("%s: options %+v", name, o)
		}
	}
	if p := answerOf[figures.Page](t, as(contractor), "/api/fleet/runs?repo=o/secret&repo=o/infra-core"); p.Repos != 0 || p.Total != 0 || p.InRange != 0 || p.Newest != nil {
		t.Errorf("a repository that is named but not allowed: %+v, want nothing that tells it exists", p)
	}
	if rec := do(f.h, http.MethodGet, "/api/fleet/runs", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("nobody signed in: %d", rec.Code)
	}
	f.revoke("carol", "o/web")
	f.now = f.now.Add(61 * time.Second)
	if p := answerOf[figures.Page](t, as(contractor), "/api/fleet/runs"); p.Repos != 0 || len(p.Runs) != 0 {
		t.Errorf("a minute after GitHub took the right away: %+v", p)
	}
}

func TestTheAuditLogTellsWhoReadManyRepositoriesInOneEntry(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	var repos []string
	f.mu.Lock()
	for i := range 25 {
		repo := fmt.Sprintf("o/web-%d", i)
		f.repos[repo], repos = ghRepo{Visibility: "public", Topics: []string{"public-ci"}}, append(repos, repo)
	}
	f.mu.Unlock()
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("carol", append([]string{"o/secret", "o/infra-core"}, repos...)...)
	f.srv.opt.Repos = append([]string{"o/secret", "o/infra-core"}, repos...)
	f.srv.resyncAPI()
	if rec := f.get("/api/fleet/runs", carol); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var together, single, denied []string
	for _, e := range f.auditRows(t, "o") {
		switch {
		case e.Action != "read_runs":
		case e.Target == "o/*":
			together = append(together, e.Detail)
		case strings.HasPrefix(e.Detail, "deny "):
			denied = append(denied, e.Target)
		default:
			single = append(single, e.Target)
		}
	}
	slices.Sort(denied)
	if len(together) != 1 || !strings.HasPrefix(together[0], "allow rule=contractors-public-ci reason=allowed by rule repos=25 page=fleet/runs ") || len(single) != 0 {
		t.Errorf("allowed: %q together and %q one by one", together, single)
	}
	if !slices.Equal(denied, []string{"o/infra-core", "o/secret"}) {
		t.Errorf("denied %q, want each on its own", denied)
	}
	if rec := f.get("/api/fleet/runs?repo=o/web-1&repo=o/web-2", carol); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rows := detailsOf(f.auditRows(t, "o"), "carol/carol", "read_runs", "o/web-1"); len(rows) != 1 {
		t.Errorf("a read of two repositories: %q, want each named", rows)
	}
}

func TestFleetRunsRefusesWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, newFakeHub(), nil, Options{}).Handler()
	for _, path := range []string{
		"/api/fleet/runs?status=green", "/api/fleet/runs?limit=many", "/api/fleet/runs?ref=main", "/api/fleet/runs?since=yesterday",
		"/api/fleet/runs?org=a%20b", "/api/fleet/runs?" + strings.Repeat("branch=x&", 301), "/api/fleet/options?limit=many", "/api/fleet/options?" + strings.Repeat("repo=o/r&", 301),
	} {
		if rec := do(h, http.MethodGet, path, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%.60s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	tooMany := do(h, http.MethodGet, "/api/fleet/runs?"+strings.Repeat("repo=o/r&", 301), nil).Body.String()
	if !strings.Contains(tooMany, `"code":"too_many_values"`) || !strings.Contains(tooMany, "a filter takes at most 300 values and repo has 301") {
		t.Errorf("a filter with too many values: %s", tooMany)
	}
}

func TestAFilterTakesHundredsOfValuesInAnyOrder(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	hub, repos := companyHub(now)
	h := New(Deps{Hub: hub, UI: testUI, Store: &fakeStore{}, Now: func() time.Time { return now }}, Options{Repos: repos}).Handler()
	get := func(path string) (int, string) {
		rec := do(h, http.MethodGet, path, nil)
		return rec.Code, rec.Body.String()
	}
	picked := slices.Clone(repos[:300])
	slices.Reverse(picked)
	p := answerOf[figures.Page](t, get, "/api/fleet/runs?limit=1000&repo="+strings.Join(picked, "&repo="))
	if p.Repos != len(picked) || p.Total != len(picked)*rowsEach {
		t.Errorf("%d runs of %d repositories, want %d of %d", p.Total, p.Repos, len(picked)*rowsEach, len(picked))
	}
	want, workflows, branches := 0, []string{"Release", "CI"}, []string{"main", "feat/change-1-2"}
	for _, rows := range hub.runs {
		for i := range rows {
			if slices.Contains(workflows, rows[i].Workflow) && slices.Contains(branches, rows[i].Branch) {
				want++
			}
		}
	}
	p = answerOf[figures.Page](t, get, "/api/fleet/runs?workflow="+strings.Join(workflows, "&workflow=")+"&branch="+strings.Join(branches, "&branch="))
	if p.Total != want {
		t.Errorf("%d runs of two workflows on two branches, want %d", p.Total, want)
	}
}
