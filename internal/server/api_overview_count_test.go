package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type countingSource struct {
	model.Source
	calls atomic.Int32
	count model.RunCount
}

func (c *countingSource) CountRuns(context.Context, string, time.Time) (model.RunCount, error) {
	c.calls.Add(1)
	return c.count, nil
}

func overviewOf(t *testing.T, s *Server, query string) model.Overview {
	t.Helper()
	rec := do(s.Handler(), http.MethodGet, "/api/overview"+query, nil)
	var ov model.Overview
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	return ov
}

func TestOverviewCountsRunsBeyondTheHubWindowFromTheStore(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	hub := newFakeHub()
	for i := range 200 {
		created := now.Add(-time.Duration(i+1) * 40 * time.Minute)
		run := model.Run{
			RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: int64(i + 1), Attempt: 1}, Status: model.StatusCompleted,
			Conclusion: model.ConclusionSuccess, CreatedAt: created,
		}
		if i%10 == 0 {
			run.Conclusion = model.ConclusionFailure
		}
		if err := st.PutRun(context.Background(), run); err != nil {
			t.Fatal(err)
		}
		if i < 30 {
			hub.runs["o/r"] = append(hub.runs["o/r"], model.RunSummary{RunRef: run.RunRef, Status: run.Status, Conclusion: run.Conclusion, CreatedAt: created})
		}
	}
	s := New(Deps{Hub: hub, UI: testUI, Store: st, Now: func() time.Time { return now }}, Options{Repos: []string{"o/r"}})
	ov := overviewOf(t, s, "?since=7d")
	if len(ov.Repos) != 1 || ov.Repos[0].Runs != 200 || ov.Summary.Runs != 200 {
		t.Fatalf("runs = %+v summary = %+v", ov.Repos, ov.Summary)
	}
	if ov.Repos[0].FailedRuns != 20 {
		t.Fatalf("failed runs = %d, want 20", ov.Repos[0].FailedRuns)
	}
}

func TestOverviewCountComesFromTheSourceAndIsCached(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	src := &countingSource{count: model.RunCount{Total: 412, Failed: 9}}
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Source: src, Now: func() time.Time { return now }}, Options{Repos: []string{"o/r"}})
	for range 3 {
		ov := overviewOf(t, s, "?since=30d")
		if ov.Repos[0].Runs != 412 || ov.Repos[0].FailedRuns != 9 {
			t.Fatalf("card = %+v", ov.Repos[0])
		}
	}
	if src.calls.Load() != 1 {
		t.Fatalf("source counted %d times inside the cache window", src.calls.Load())
	}
}

type coveringHub struct {
	*fakeHub
	from time.Time
}

func (h coveringHub) Covers(_ string, since time.Time) bool { return !since.Before(h.from) }

func TestRunsThatAreAllListedAreCountedHere(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	src := &countingSource{count: model.RunCount{Total: 412, Failed: 9}}
	hub := coveringHub{newFakeHub(), now.Add(-48 * time.Hour)}
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{ID: 2}, CreatedAt: now.Add(-time.Hour), Status: model.StatusCompleted, Conclusion: model.ConclusionFailure},
		{RunRef: model.RunRef{ID: 1}, CreatedAt: now.Add(-2 * time.Hour), Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess},
	}
	s := New(Deps{Hub: hub, UI: testUI, Source: src, Now: func() time.Time { return now }}, Options{Repos: []string{"o/r"}})
	for since, want := range map[string]struct{ runs, failed, asked int }{"24h": {2, 1, 0}, "7d": {412, 9, 1}} {
		before := int(src.calls.Load())
		card := overviewOf(t, s, "?since="+since).Repos[0]
		if asked := int(src.calls.Load()) - before; card.Runs != want.runs || card.FailedRuns != want.failed || asked != want.asked {
			t.Errorf("since %s: %d runs, %d failed after %d counts of GitHub, want %+v", since, card.Runs, card.FailedRuns, asked, want)
		}
	}
}

type failingCounter struct{ model.Source }

func (failingCounter) CountRuns(context.Context, string, time.Time) (model.RunCount, error) {
	return model.RunCount{}, errors.ErrUnsupported
}

func TestOverviewFallsBackToHubRowsWhenCountingFails(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{{RunRef: model.RunRef{ID: 1}, CreatedAt: now.Add(-time.Hour)}, {RunRef: model.RunRef{ID: 2}, CreatedAt: now.Add(-2 * time.Hour)}}
	s := New(Deps{Hub: hub, UI: testUI, Source: failingCounter{}, Now: func() time.Time { return now }}, Options{Repos: []string{"o/r"}})
	if ov := overviewOf(t, s, "?since=7d"); ov.Repos[0].Runs != 2 {
		t.Fatalf("runs = %d, want 2", ov.Repos[0].Runs)
	}
}
