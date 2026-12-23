package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
)

func ptrEq(p *float64, want float64) bool { return p != nil && *p > want-0.01 && *p < want+0.01 }

func TestBuildCard(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	run := func(id int64, status model.Status, c model.Conclusion, branch string, ago time.Duration, dur float64) model.RunSummary {
		return model.RunSummary{
			RunRef: model.RunRef{ID: id}, Status: status, Conclusion: c, Branch: branch,
			CreatedAt: now.Add(-ago), DurationS: dur,
		}
	}
	runs := []model.RunSummary{
		run(9, model.StatusInProgress, "", "main", time.Minute, 0),
		run(8, model.StatusQueued, "", "feat", time.Minute, 0),
		run(7, model.StatusCompleted, model.ConclusionFailure, "main", time.Hour, 50),
		run(6, model.StatusCompleted, model.ConclusionSuccess, "main", 2*time.Hour, 100),
		run(5, model.StatusCompleted, model.ConclusionSuccess, "main", 3*time.Hour, 100),
		run(4, model.StatusCompleted, model.ConclusionSuccess, "main", 4*time.Hour, 100),
		run(3, model.StatusCompleted, model.ConclusionFailure, "feat", 5*time.Hour, 10),
		run(2, model.StatusCompleted, model.ConclusionSuccess, "main", 10*24*time.Hour, 40),
	}
	c := api.BuildCard("o/r", "github", memo.RepoMeta{DefaultBranch: "main", OpenPRs: 4}, runs, now)
	if c.Running != 1 || c.Queued != 1 || c.OpenPRs != 4 || c.DefaultBranch != "main" || c.Provider != "github" {
		t.Fatalf("counts = %+v", c)
	}
	if c.Failed24h != 1 || c.Health != model.HealthFailing {
		t.Fatalf("failed24h=%d health=%s", c.Failed24h, c.Health)
	}
	if !ptrEq(c.SuccessRate7d, 75) || c.Settled7d != 4 {
		t.Fatalf("success rate = %v of %d runs", c.SuccessRate7d, c.Settled7d)
	}
	if !ptrEq(c.P50DurationS, 100) || c.P50TrendPct != nil {
		t.Fatalf("p50 = %v trend = %v", c.P50DurationS, c.P50TrendPct)
	}
	if c.LastRun == nil || c.LastRun.ID != 9 {
		t.Fatalf("last run = %+v", c.LastRun)
	}
	if len(c.Sparkline) != 5 || c.Sparkline[0].RunID != 2 || c.Sparkline[4].RunID != 7 {
		t.Fatalf("sparkline = %+v", c.Sparkline)
	}
}

func TestBuildCardTrendAndUnknown(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	var runs []model.RunSummary
	for i := range 20 {
		dur := 100.0
		if i >= 10 {
			dur = 80
		}
		runs = append(runs, model.RunSummary{
			RunRef: model.RunRef{ID: int64(100 - i)}, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
			CreatedAt: now.Add(-time.Duration(i+1) * time.Minute), DurationS: dur,
		})
	}
	c := api.BuildCard("o/r", "github", memo.RepoMeta{}, runs, now)
	if !ptrEq(c.P50TrendPct, 25) || c.Health != model.HealthOK || len(c.Sparkline) != 20 {
		t.Fatalf("trend = %v health = %s spark = %d", c.P50TrendPct, c.Health, len(c.Sparkline))
	}
	empty := api.BuildCard("local/x", "local", memo.RepoMeta{}, nil, now)
	if empty.Health != model.HealthUnknown || empty.SuccessRate7d != nil || empty.P50DurationS != nil || empty.Sparkline == nil || empty.LastRun != nil {
		t.Fatalf("empty = %+v", empty)
	}
}

func TestOverviewListsOnlyReadableRepos(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	hub := newFakeHub()
	hub.runs["o/open"] = []model.RunSummary{{RunRef: model.RunRef{ID: 1}, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}}
	hub.runs["o/secret"] = []model.RunSummary{{RunRef: model.RunRef{ID: 2}}}
	s := New(Deps{
		Hub: hub, UI: testUI, Store: &fakeStore{}, Now: func() time.Time { return f.now },
		ExtraRepos: func() []string { return []string{"o/open", "o/secret"} },
	}, Options{Mode: core.ModeServer, Auth: f.auth, Repos: []string{"o/*"}, SecureCookies: true})
	h := s.Handler()
	if rec := do(h, http.MethodGet, "/api/overview", nil); rec.Code != 401 || decodeProblem(t, rec).Code != model.CodeUnauthenticated {
		t.Fatalf("anonymous: %d", rec.Code)
	}
	c := login(t, f, h)
	f.readable["tok-alice|o/open"] = true
	rec := do(h, http.MethodGet, "/api/overview", func(r *http.Request) { r.AddCookie(c) })
	var ov model.Overview
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if len(ov.Repos) != 1 || ov.Repos[0].Repo != "o/open" || ov.Repos[0].Health != model.HealthOK {
		t.Fatalf("repos = %+v", ov.Repos)
	}
}

func TestOverviewPRMetaCachedAndLocalSkipped(t *testing.T) {
	t.Parallel()
	prs := &fakePRs{branch: "main", open: 3}
	s := New(Deps{
		Hub: newFakeHub(), UI: testUI, Now: func() time.Time { return time.Unix(1700000000, 0) }, PRs: prs,
		ExtraRepos: func() []string { return []string{"local/app"} },
	}, Options{Repos: []string{"o/r"}, LocalRuns: true})
	for range 3 {
		rec := do(s.Handler(), http.MethodGet, "/api/overview", nil)
		var ov model.Overview
		if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil || len(ov.Repos) != 2 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		if ov.Repos[0].OpenPRs != 3 || ov.Repos[0].DefaultBranch != "main" || ov.Repos[1].Provider != "local" || ov.Repos[1].OpenPRs != 0 {
			t.Fatalf("cards = %+v", ov.Repos)
		}
	}
	if prs.metaHits != 1 {
		t.Fatalf("open count fetched %d times inside the cache window", prs.metaHits)
	}
}
