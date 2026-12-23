package server

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func queueServer(hub *fakeHub, src model.Source) *Server {
	return New(Deps{Hub: hub, UI: testUI, Source: src, Now: func() time.Time { return statsBase.Add(time.Hour) }}, Options{Repos: []string{"o/r"}})
}

func TestQueueEndpointSplitsWaitFromExecutionAndCountsOpenRuns(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, CreatedAt: statsBase},
		{RunRef: model.RunRef{Repo: "o/r", ID: 2, Attempt: 1}, Workflow: "ci", Status: model.StatusInProgress, CreatedAt: statsBase},
	}
	hub.view = statsView(1,
		statsJob(1, "a", "ubuntu-latest", model.ConclusionSuccess, 30, 60, 1),
		statsJob(2, "b", "ubuntu-latest", model.ConclusionSuccess, 90, 120, 2),
	)
	rep := ask[model.QueueReport](t, queueServer(hub, nil), "/api/queue?since=24h")
	if rep.Coverage.RunsConsidered != 2 || len(rep.Labels) != 1 || len(rep.Repos) != 1 {
		t.Fatalf("report = %+v", rep)
	}
	got := rep.Labels[0]
	if got.Label != "linux" || got.Kind != "github-hosted" || got.WaitP50S != 30 || got.WaitP95S != 90 || got.ExecP95S != 120 {
		t.Fatalf("label = %+v", got)
	}
	if rep.Saturation.RunnersOnline != nil || len(rep.Saturation.Series) != 1 {
		t.Fatalf("saturation = %+v", rep.Saturation)
	}
}

func TestQueueEndpointRejectsBadInput(t *testing.T) {
	t.Parallel()
	srv := newTestServer(t, newFakeHub(), nil, Options{})
	for target, want := range map[string]int{
		"/api/queue?until=bad":   http.StatusBadRequest,
		"/api/queue?since=400d":  http.StatusBadRequest,
		"/api/queue?repo=x/y":    http.StatusNotFound,
		"/api/queue?org=bad%20o": http.StatusBadRequest,
	} {
		if got := do(srv.Handler(), http.MethodGet, target, nil).Code; got != want {
			t.Errorf("%s = %d, want %d", target, got, want)
		}
	}
}

type runnerSource struct {
	model.Source
	runners []model.RunnerInfo
	err     error
}

func (r runnerSource) Runners(context.Context, string) ([]model.RunnerInfo, error) {
	return r.runners, r.err
}

func (runnerSource) ListRuns(context.Context, string, model.ListOptions) ([]model.Run, error) {
	return nil, nil
}

func queueWithRunners(t *testing.T, src model.Source) model.QueueReport {
	t.Helper()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, CreatedAt: statsBase}}
	hub.view = statsView(1, statsJob(1, "a", "self-hosted", model.ConclusionSuccess, 30, 60, 0))
	return ask[model.QueueReport](t, queueServer(hub, src), "/api/queue?since=24h")
}

func TestTheQueueAndItsPlanReadTheSameRuns(t *testing.T) {
	t.Parallel()
	o := newOrg(200, 30*time.Minute, evenly(100))
	o.change(0, func(r *model.Run) {
		r.Status, r.Conclusion, r.CompletedAt = model.StatusInProgress, "", nil
		waits := &r.Jobs[len(r.Jobs)-1]
		waits.Status, waits.Conclusion, waits.StartedAt, waits.CompletedAt = model.StatusQueued, "", nil, nil
	})
	s := o.server(t, Options{})
	rep, plan := ask[model.QueueReport](t, s, "/api/queue?since=7d"), ask[model.QueuePlan](t, s, "/api/queue/plan?since=7d")
	if rep.Coverage != plan.Coverage || rep.Coverage.RunsConsidered != 200 || rep.Coverage.RunsAnalysed != 150 || !rep.Coverage.Truncated || rep.Reads != plan.Reads || rep.Reads.Read != 1 {
		t.Errorf("queue %+v %+v, plan %+v %+v", rep.Coverage, rep.Reads, plan.Coverage, plan.Reads)
	}
	if !rep.Saturation.Since.Equal(plan.ReplayedSince) || !plan.ReplayedSince.After(orgNow.Add(-7*24*time.Hour)) {
		t.Errorf("the load starts at %v, the replay at %v", rep.Saturation.Since, plan.ReplayedSince)
	}
	byHour := 0
	for _, day := range plan.Heat.Jobs {
		for _, n := range day {
			byHour += n
		}
	}
	if rep.Labels[0].Jobs != byHour || byHour != 150*3-1 || rep.Skipped.Unstarted != 1 {
		t.Errorf("%d jobs by label, %d by hour, %d not started; want 449, 449 and the one of the open run", rep.Labels[0].Jobs, byHour, rep.Skipped.Unstarted)
	}
	if i := slices.Index(rep.Saturation.Series[0].Running, 0); i >= 0 {
		t.Errorf("nothing ran in part %d of the load, although a run started every half hour", i)
	}
}

func TestTheQueueOfOneRepositoryCountsItsJobsAlone(t *testing.T) {
	t.Parallel()
	o := newOrg(12, time.Hour, evenly(100))
	o.runs["o/s"] = []model.Run{orgRun("o/s", 7001, orgNow.Add(-2*time.Hour), 40), orgRun("o/s", 7002, orgNow.Add(-3*time.Hour), 40)}
	s := o.server(t, Options{Repos: []string{"o/r", "o/s"}})
	for query, want := range map[string]struct {
		runs, jobs int
		repos      []string
	}{
		"since=7d":           {14, 42, []string{"o/r", "o/s"}},
		"since=7d&repo=o/s":  {2, 6, []string{"o/s"}},
		"since=7d&org=other": {0, 0, nil},
	} {
		rep, plan := ask[model.QueueReport](t, s, "/api/queue?"+query), ask[model.QueuePlan](t, s, "/api/queue/plan?"+query)
		jobs, hours := 0, 0
		for _, l := range rep.Labels {
			jobs += l.Jobs
		}
		for _, day := range plan.Heat.Jobs {
			for _, n := range day {
				hours += n
			}
		}
		var repos []string
		for _, r := range rep.Repos {
			repos = append(repos, r.Repo)
		}
		slices.Sort(repos)
		if rep.Coverage.RunsConsidered != want.runs || plan.Coverage.RunsConsidered != want.runs || jobs != want.jobs || hours != want.jobs || !slices.Equal(repos, want.repos) {
			t.Errorf("%s: %d and %d runs, %d and %d jobs of %v; want %+v", query, rep.Coverage.RunsConsidered, plan.Coverage.RunsConsidered, jobs, hours, repos, want)
		}
	}
}

func TestQueueEndpointFillsRunnersOnlineFromTheInventory(t *testing.T) {
	t.Parallel()
	rep := queueWithRunners(t, runnerSource{runners: []model.RunnerInfo{
		{ID: 1, Name: "a", Online: true, Busy: true, Labels: []string{"self-hosted"}},
		{ID: 2, Name: "b", Online: true, Labels: []string{"self-hosted"}},
		{ID: 3, Name: "c", Online: false, Labels: []string{"self-hosted"}},
	}})
	s := rep.Saturation.Series[0]
	if rep.Runners.Read != 1 || rep.Runners.Unavailable != 0 || rep.Saturation.RunnersOnline == nil || *rep.Saturation.RunnersOnline != 2 {
		t.Fatalf("runners = %+v online = %v", rep.Runners, rep.Saturation.RunnersOnline)
	}
	if s.RunnersOnline == nil || *s.RunnersOnline != 2 || *s.RunnersBusy != 1 {
		t.Fatalf("series = %+v", s)
	}
}

func TestQueueEndpointKeepsRunnersNullAndSaysWhyWhenTheTokenIsRefused(t *testing.T) {
	t.Parallel()
	rep := queueWithRunners(t, runnerSource{err: &github.APIError{Status: http.StatusForbidden, Message: "Resource not accessible"}})
	if rep.Saturation.RunnersOnline != nil || rep.Runners.Read != 0 || rep.Runners.Unavailable != 1 || !strings.Contains(rep.Runners.Reason, "HTTP 403") {
		t.Fatalf("runners = %+v online = %v", rep.Runners, rep.Saturation.RunnersOnline)
	}
	none := queueWithRunners(t, nil)
	if none.Runners.Reason == "" || none.Saturation.RunnersOnline != nil {
		t.Fatalf("a source without runners must say so: %+v", none.Runners)
	}
}
