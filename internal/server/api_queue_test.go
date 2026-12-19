package server

import (
	"encoding/json"
	"net/http"
	"testing"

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

