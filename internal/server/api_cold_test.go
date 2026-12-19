package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type slowHub struct {
	*fakeHub
	delay time.Duration
}

func (h slowHub) View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	select {
	case <-time.After(h.delay):
	case <-ctx.Done():
		return model.RunView{}, ctx.Err()
	}
	return h.fakeHub.View(ctx, repo, id, attempt)
}

func coldFleet(delay time.Duration) (slowHub, []string) {
	hub := newFakeHub()
	repos := []string{"o/a", "o/b", "o/c"}
	for _, repo := range repos {
		for range 20 {
			hub.runs[repo] = append(hub.runs[repo], model.RunSummary{
				RunRef: model.RunRef{Repo: repo, ID: int64(len(hub.runs[repo]) + 1), Attempt: 1}, Status: model.StatusCompleted, Findings: 1,
			})
		}
	}
	hub.view = findingView(1, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), shard("s", model.SeverityHigh, 30, 0.3))
	return slowHub{fakeHub: hub, delay: delay}, repos
}

func findings(t *testing.T, srv *Server) model.FindingsReport {
	t.Helper()
	rec := do(srv.Handler(), "GET", "/api/findings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var rep model.FindingsReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func coldServer(hub slowHub, repos []string) *Server {
	return New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return time.Unix(1700000000, 0) }}, Options{Repos: repos})
}

func TestFindingsFirstLoadStaysUnderTheColdBudgetAndConvergesToTheWarmAnswer(t *testing.T) {
	t.Parallel()
	hub, repos := coldFleet(250 * time.Millisecond)
	srv := coldServer(hub, repos)
	start := time.Now()
	first := findings(t, srv)
	if took := time.Since(start); took >= 2*time.Second {
		t.Fatalf("cold first load took %v, budget 2s", took)
	}
	if first.Coverage.Pending == 0 || first.Coverage.RunsAnalysed+first.Coverage.Pending != first.Coverage.RunsConsidered {
		t.Fatalf("a partial answer must say what is pending: %+v", first.Coverage)
	}
	warmHub, _ := coldFleet(0)
	warm := findings(t, coldServer(warmHub, repos))
	deadline := time.Now().Add(15 * time.Second)
	var rep model.FindingsReport
	for {
		if rep = findings(t, srv); rep.Coverage.Pending == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("still pending: %+v", rep.Coverage)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if fmt.Sprint(rep.Totals, rep.Coverage) != fmt.Sprint(warm.Totals, warm.Coverage) {
		t.Fatalf("converged %+v %+v, warm %+v %+v", rep.Totals, rep.Coverage, warm.Totals, warm.Coverage)
	}
	if rep.Totals.Findings != rep.Coverage.RunsConsidered {
		t.Fatalf("totals = %+v, coverage = %+v", rep.Totals, rep.Coverage)
	}
}

type slowCounter struct {
	model.Source
	delay time.Duration
	count model.RunCount
}

func (c slowCounter) CountRuns(ctx context.Context, _ string, _ time.Time) (model.RunCount, error) {
	select {
	case <-time.After(c.delay):
	case <-ctx.Done():
		return model.RunCount{}, ctx.Err()
	}
	return c.count, nil
}

func TestOverviewFirstLoadStaysUnderTheColdBudgetAndConvergesToTheWarmAnswer(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	var repos []string
	for i := range 12 {
		repo := fmt.Sprintf("o/r%d", i)
		repos = append(repos, repo)
		hub.runs[repo] = []model.RunSummary{{RunRef: model.RunRef{Repo: repo, ID: 1, Attempt: 1}, Status: model.StatusCompleted}}
	}
	src := slowCounter{delay: 600 * time.Millisecond, count: model.RunCount{Total: 40, Failed: 4}}
	srv := New(Deps{Hub: hub, UI: testUI, Source: src, Now: func() time.Time { return time.Unix(1700000000, 0) }}, Options{Repos: repos})
	start := time.Now()
	first := overviewOf(t, srv, "?since=24h")
	if took := time.Since(start); took >= 2*time.Second {
		t.Fatalf("cold first load took %v, budget 2s", took)
	}
	if first.Pending == 0 || len(first.Repos) != len(repos) {
		t.Fatalf("a partial answer must say what is pending: pending=%d repos=%d", first.Pending, len(first.Repos))
	}
	deadline := time.Now().Add(15 * time.Second)
	ov := first
	for ov.Pending > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("still pending: %d", ov.Pending)
		}
		time.Sleep(50 * time.Millisecond)
		ov = overviewOf(t, srv, "?since=24h")
	}
	if ov.Summary.Runs != 12*40 {
		t.Fatalf("converged runs = %d, want %d", ov.Summary.Runs, 12*40)
	}
}
