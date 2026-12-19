package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
)

var statsBase = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func statsJob(id int64, name, runner string, conclusion model.Conclusion, queueS, durationS float64, billed int) model.JobView {
	started := statsBase.Add(time.Duration(queueS) * time.Second)
	done := started.Add(time.Duration(durationS) * time.Second)
	j := model.Job{
		ID: id, Name: name, Status: model.StatusCompleted, Conclusion: conclusion,
		Labels: []string{runner}, OS: "linux", CreatedAt: statsBase, StartedAt: &started, CompletedAt: &done,
	}
	return model.JobView{Job: j, QueueS: queueS, DurationS: durationS, BilledMin: billed}
}

func statsView(id int64, jobs ...model.JobView) model.RunView {
	return model.RunView{
		Run:  model.Run{RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, CreatedAt: statsBase},
		Jobs: jobs,
		At:   statsBase.Add(10 * time.Minute),
	}
}

func TestBuildStatsRanksJobsByP95AndFoldsMatrixExpansions(t *testing.T) {
	t.Parallel()
	views := []model.RunView{
		statsView(1,
			statsJob(1, "unit (ubuntu, 1)", "ubuntu-latest", model.ConclusionSuccess, 4, 100, 2),
			statsJob(2, "unit (ubuntu, 2)", "ubuntu-latest", model.ConclusionFailure, 6, 200, 4),
			statsJob(3, "lint", "ubuntu-latest", model.ConclusionSuccess, 2, 30, 1),
		),
		statsView(2,
			statsJob(4, "unit (ubuntu, 1)", "ubuntu-latest", model.ConclusionCancelled, 8, 50, 1),
			statsJob(5, "skipped", "ubuntu-latest", model.ConclusionSkipped, 0, 0, 0),
		),
	}
	rep := api.BuildStats(views, cost.New(nil))
	if len(rep.Jobs) != 2 {
		t.Fatalf("jobs = %+v", rep.Jobs)
	}
	unit, lint := rep.Jobs[0], rep.Jobs[1]
	if unit.Job != "unit" || unit.Runs != 3 || unit.Failed != 1 || unit.Cancelled != 1 || unit.P50S != 100 || unit.P95S != 200 || unit.BilledMin != 7 || unit.QueueP50S != 6 {
		t.Fatalf("unit = %+v", unit)
	}
	if lint.Job != "lint" || lint.Runs != 1 || lint.P95S != 30 {
		t.Fatalf("lint = %+v", lint)
	}
}

func TestBuildStatsGroupsRunnersByClassAndOS(t *testing.T) {
	t.Parallel()
	views := []model.RunView{statsView(1,
		statsJob(1, "a", "ubuntu-latest", model.ConclusionSuccess, 2, 600, 10),
		statsJob(2, "b", "ubuntu-latest", model.ConclusionSuccess, 4, 60, 1),
		statsJob(3, "c", "self-hosted", model.ConclusionSuccess, 1, 900, 15),
	)}
	rep := api.BuildStats(views, cost.New(nil))
	if len(rep.Runners) != 2 {
		t.Fatalf("runners = %+v", rep.Runners)
	}
	self, hosted := rep.Runners[0], rep.Runners[1]
	if self.Runner != "self-hosted" || self.Jobs != 1 || self.RunnerS != 900 || self.CostUSD == nil || *self.CostUSD != 0 {
		t.Fatalf("self-hosted = %+v", self)
	}
	if hosted.Jobs != 2 || hosted.RunnerS != 660 || hosted.BilledMin != 11 || hosted.OS != "linux" || hosted.QueueP50S != 2 {
		t.Fatalf("hosted = %+v", hosted)
	}
	if hosted.CostUSD == nil || *hosted.CostUSD <= 0 {
		t.Fatalf("hosted jobs must be priced: %+v", hosted)
	}
}

func TestBuildStatsOfNothingIsEmptyListsNotNull(t *testing.T) {
	t.Parallel()
	out, err := json.Marshal(api.BuildStats(nil, cost.New(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"jobs":[]`) || !strings.Contains(string(out), `"runners":[]`) {
		t.Fatalf("json = %s", out)
	}
}

func TestStatsEndpointFiltersByRefClassAndReportsCoverage(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, RefClass: model.RefPR},
		{RunRef: model.RunRef{Repo: "o/r", ID: 2, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, RefClass: model.RefDefault},
		{RunRef: model.RunRef{Repo: "o/r", ID: 3, Attempt: 1}, Workflow: "ci", Status: model.StatusInProgress, RefClass: model.RefPR},
	}
	hub.view = statsView(1, statsJob(1, "build", "ubuntu-latest", model.ConclusionSuccess, 3, 120, 2))
	srv := newTestServer(t, hub, nil, Options{})
	rec := do(srv.Handler(), http.MethodGet, "/api/stats?ref=pr", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var rep model.StatsReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Coverage.RunsConsidered != 1 || rep.Coverage.RunsAnalysed != 1 || rep.Coverage.Truncated || len(rep.Jobs) != 1 || rep.Jobs[0].Job != "build" || len(rep.Runners) != 1 {
		t.Fatalf("report = %+v", rep)
	}
	all := do(srv.Handler(), http.MethodGet, "/api/stats", nil)
	var both model.StatsReport
	if err := json.Unmarshal(all.Body.Bytes(), &both); err != nil {
		t.Fatal(err)
	}
	if both.Coverage.RunsConsidered != 2 {
		t.Fatalf("without a ref both completed runs count: %+v", both.Coverage)
	}
}

func TestStatsEndpointRejectsBadInput(t *testing.T) {
	t.Parallel()
	srv := newTestServer(t, newFakeHub(), nil, Options{})
	for target, want := range map[string]int{
		"/api/stats?ref=main":    http.StatusBadRequest,
		"/api/stats?until=bad":   http.StatusBadRequest,
		"/api/stats?repo=x/y":    http.StatusNotFound,
		"/api/stats?org=bad%20o": http.StatusBadRequest,
	} {
		if got := do(srv.Handler(), http.MethodGet, target, nil).Code; got != want {
			t.Errorf("%s = %d, want %d", target, got, want)
		}
	}
}

func TestRefOfPrefersTheStampedClassThenLearnsTheDefaultBranch(t *testing.T) {
	t.Parallel()
	branches := &model.BranchBook{}
	branches.Set("o/r", "develop")
	srv := New(Deps{Hub: newFakeHub(), UI: testUI, Branches: branches, Now: time.Now}, Options{Repos: []string{"o/r"}})
	stamped := model.RunSummary{RefClass: model.RefPR, Branch: "develop", Event: "push"}
	if got := srv.api.RefOf("o/r", stamped); got != model.RefPR {
		t.Fatalf("stamped = %q", got)
	}
	if got := srv.api.RefOf("o/r", model.RunSummary{Branch: "develop", Event: "push"}); got != model.RefDefault {
		t.Fatalf("develop = %q", got)
	}
	if got := srv.api.RefOf("o/r", model.RunSummary{Branch: "main", Event: "push"}); got != model.RefOther {
		t.Fatalf("main while develop is the default = %q", got)
	}
}

func TestRunsEndpointFiltersByRef(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Branch: "main", Event: "push"},
		{RunRef: model.RunRef{Repo: "o/r", ID: 2, Attempt: 1}, Branch: "feat/x", Event: "pull_request"},
		{RunRef: model.RunRef{Repo: "o/r", ID: 3, Attempt: 1}, Branch: "feat/y", Event: "push", RefClass: model.RefOther},
	}
	srv := newTestServer(t, hub, nil, Options{})
	for ref, want := range map[string]int{"default": 1, "pr": 1, "other": 1, "": 3} {
		rec := do(srv.Handler(), http.MethodGet, "/api/runs?repo=o/r&ref="+ref, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("ref %q: status = %d: %s", ref, rec.Code, rec.Body)
		}
		var rows []model.RunSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != want {
			t.Errorf("ref %q: %d rows, want %d", ref, len(rows), want)
		}
	}
	if do(srv.Handler(), http.MethodGet, "/api/runs?repo=o/r&ref=nope", nil).Code != http.StatusBadRequest {
		t.Fatal("an unknown ref must be 400")
	}
}

func TestConfigListsTheExportsOnlyWhenOneIsOn(t *testing.T) {
	t.Parallel()
	off := exportServer(t, export.Spec{})
	var doc map[string]any
	if err := json.Unmarshal(do(off.Handler(), http.MethodGet, "/api/config", nil).Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if _, has := doc["exports"]; has {
		t.Fatalf("no export is on: %v", doc["exports"])
	}
	on := exportServer(t, export.Spec{Prometheus: true})
	if err := json.Unmarshal(do(on.Handler(), http.MethodGet, "/api/config", nil).Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	ex, ok := doc["exports"].(map[string]any)
	if !ok || ex["prometheus"] != true || ex["otlp"] != false || ex["observed"] != float64(1) || ex["since"] == nil {
		t.Fatalf("exports = %v", doc["exports"])
	}
	if _, has := ex["grafana_url"]; has {
		t.Fatalf("no grafana_url is configured: %v", ex)
	}
}

func TestInFlightCountsQueuedAndRunningRunsPerRepo(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{Status: model.StatusQueued}, {Status: model.StatusWaiting}, {Status: model.StatusInProgress}, {Status: model.StatusCompleted},
	}
	srv := New(Deps{Hub: hub, UI: testUI, Now: time.Now, Export: nil}, Options{Repos: []string{"o/r", "o/*"}})
	got := srv.api.InFlight()
	if len(got) != 1 || got[0] != (export.InFlight{Repo: "o/r", Queued: 2, Running: 1}) {
		t.Fatalf("in flight = %+v", got)
	}
}

func TestExporterWiresTheInFlightGauge(t *testing.T) {
	t.Parallel()
	base := time.Unix(1700000000, 0)
	x, err := export.New(context.Background(), export.Spec{Prometheus: true}, export.Options{Now: func() time.Time { return base }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	hub := newFakeHub()
	hub.runs["acme/app"] = []model.RunSummary{{Status: model.StatusQueued}, {Status: model.StatusInProgress}}
	srv := New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return base }, Export: x}, Options{Repos: []string{"acme/app"}})
	body := do(srv.Handler(), http.MethodGet, "/metrics", nil).Body.String()
	for _, want := range []string{
		`mitoshi_ci_runs_in_flight{org="acme",repo="app",state="queued"} 1`,
		`mitoshi_ci_runs_in_flight{org="acme",repo="app",state="running"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics missing %q in:\n%s", want, body)
		}
	}
}

type branchSource struct {
	model.PRSource
	branches map[string]string
	served   *atomic.Int32
	stop     context.CancelFunc
}

func (b branchSource) DefaultBranch(_ context.Context, repo string) (string, error) {
	if b.served != nil && int(b.served.Add(1)) == len(b.branches) {
		defer b.stop()
	}
	return b.branches[repo], nil
}

func TestLearnDefaultBranchesFillsTheBookFromTheSource(t *testing.T) {
	t.Parallel()
	branches := &model.BranchBook{}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	srv := New(Deps{
		Hub: newFakeHub(), UI: testUI, Now: time.Now, Branches: branches,
		PRs: branchSource{branches: map[string]string{"o/r": "develop", "o/p": "trunk"}, served: &atomic.Int32{}, stop: stop},
	}, Options{Repos: []string{"o/r", "o/p", "o/*"}})
	srv.LearnDefaultBranches(ctx)
	if got := branches.Get("o/r"); got != "develop" {
		t.Fatalf("o/r = %q", got)
	}
	if got := branches.Get("o/p"); got != "trunk" {
		t.Fatalf("o/p = %q", got)
	}
}
