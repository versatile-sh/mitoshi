package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
)

func TestRunsAndTrendsAcceptSpans(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{ID: 3}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: now.Add(-time.Hour), DurationS: 60},
		{RunRef: model.RunRef{ID: 2}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CreatedAt: now.Add(-48 * time.Hour), DurationS: 90},
		{RunRef: model.RunRef{ID: 1}, Workflow: "lint", Status: model.StatusInProgress, CreatedAt: now.Add(-time.Minute)},
	}
	s := newTestServer(t, hub, nil, Options{})

	rec := do(s.Handler(), http.MethodGet, "/api/runs?repo=o/r&since=24h", nil)
	var runs []model.RunSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("runs: %d %v", rec.Code, err)
	}
	if len(runs) != 2 || runs[0].ID != 3 || runs[1].ID != 1 {
		t.Fatalf("runs in the last 24h = %+v", runs)
	}

	rec = do(s.Handler(), http.MethodGet, "/api/runs?repo=o/r", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil || rec.Code != http.StatusOK || len(runs) != 3 {
		t.Fatalf("runs without a range must be unbounded: %d %v %+v", rec.Code, err, runs)
	}

	rec = do(s.Handler(), http.MethodGet, "/api/trends?repo=o/r&since=7d", nil)
	var points []api.TrendPoint
	if err := json.Unmarshal(rec.Body.Bytes(), &points); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("trends: %d %v", rec.Code, err)
	}
	if len(points) != 2 || points[0].RunID != 2 || points[1].RunID != 3 || points[1].DurationS != 60 {
		t.Fatalf("trend points from the hub = %+v", points)
	}

	rec = do(s.Handler(), http.MethodGet, "/api/runs?repo=o/r&since=soon", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad since must be 400, got %d", rec.Code)
	}
}
