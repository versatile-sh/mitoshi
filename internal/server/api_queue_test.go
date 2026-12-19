package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestQueueEndpointSplitsWaitFromExecutionAndCountsOpenRuns(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted},
		{RunRef: model.RunRef{Repo: "o/r", ID: 2, Attempt: 1}, Workflow: "ci", Status: model.StatusInProgress},
	}
	hub.view = statsView(1,
		statsJob(1, "a", "ubuntu-latest", model.ConclusionSuccess, 30, 60, 1),
		statsJob(2, "b", "ubuntu-latest", model.ConclusionSuccess, 90, 120, 2),
	)
	srv := newTestServer(t, hub, nil, Options{})
	rec := do(srv.Handler(), http.MethodGet, "/api/queue?until=2026-12-18T13:00:00Z", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var rep model.QueueReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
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

func queueWithRunners(t *testing.T, src model.Source) model.QueueReport {
	t.Helper()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted}}
	hub.view = statsView(1, statsJob(1, "a", "self-hosted", model.ConclusionSuccess, 30, 60, 0))
	s := New(Deps{Hub: hub, UI: testUI, Source: src, Now: func() time.Time { return time.Unix(1700000000, 0) }}, Options{Repos: []string{"o/r"}})
	rec := do(s.Handler(), http.MethodGet, "/api/queue?until=2026-12-18T13:00:00Z", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var rep model.QueueReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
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
