package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type fakePRs struct {
	mu       sync.Mutex
	list     []model.PRSummary
	checks   []model.Check
	branch   string
	open     int
	err      error
	listHits int
	metaHits int
	counts   model.PRCounts
	countHit int
	cursors  []string
}

func (f *fakePRs) PullRequestsPage(ctx context.Context, repo, state string, limit int, cursor string) (model.PRPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listHits++
	f.cursors = append(f.cursors, cursor)
	if cursor == "" {
		return model.PRPage{PRs: f.list, HasMore: true, Next: "c1"}, f.err
	}
	return model.PRPage{PRs: []model.PRSummary{{Repo: repo, Number: 1, State: "closed"}}}, f.err
}

func (f *fakePRs) PRCounts(ctx context.Context, repo string) (model.PRCounts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.countHit++
	return f.counts, f.err
}

func (f *fakePRs) PullRequests(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listHits++
	return f.list, f.err
}

func (f *fakePRs) PullRequest(ctx context.Context, repo string, number int) (model.PRSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.list {
		if p.Number == number {
			return p, f.err
		}
	}
	return model.PRSummary{}, errors.New("missing")
}

func (f *fakePRs) Checks(ctx context.Context, repo, sha, base string) ([]model.Check, error) {
	return f.checks, nil
}

func (f *fakePRs) OpenPRCount(ctx context.Context, repo string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.metaHits++
	return f.open, nil
}

func (f *fakePRs) DefaultBranch(ctx context.Context, repo string) (string, error) {
	return f.branch, nil
}

func prServer(t *testing.T, hub *fakeHub, prs model.PRSource, opt Options, now func() time.Time) *Server {
	t.Helper()
	if opt.Repos == nil {
		opt.Repos = []string{"o/r"}
	}
	if now == nil {
		now = func() time.Time { return time.Unix(1700000000, 0) }
	}
	return New(Deps{Hub: hub, UI: testUI, Now: now, PRs: prs}, opt)
}

func TestPRsListCachedAndValidated(t *testing.T) {
	t.Parallel()
	prs := &fakePRs{list: []model.PRSummary{{Repo: "o/r", Number: 7, State: "open", Checks: model.Rollup(nil)}}}
	clock := time.Unix(1700000000, 0)
	var mu sync.Mutex
	s := prServer(t, newFakeHub(), prs, Options{}, func() time.Time { mu.Lock(); defer mu.Unlock(); return clock })
	h := s.Handler()
	for range 2 {
		rec := do(h, http.MethodGet, "/api/prs?repo=o/r", nil)
		var got []model.PRSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || len(got) != 1 || got[0].Number != 7 {
			t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
		}
	}
	if prs.listHits != 1 {
		t.Fatalf("source hit %d times inside the cache window", prs.listHits)
	}
	mu.Lock()
	clock = clock.Add(31 * time.Second)
	mu.Unlock()
	do(h, http.MethodGet, "/api/prs?repo=o/r", nil)
	if prs.listHits != 2 {
		t.Fatalf("source hits after expiry = %d", prs.listHits)
	}
	for target, want := range map[string]int{
		"/api/prs?repo=o/r&state=bogus": 400,
		"/api/prs?repo=o/other":         404,
		"/api/prs":                      400,
		"/api/pr?repo=o/r&number=x":     400,
		"/api/pr?repo=o/r&number=99":    502,
	} {
		if rec := do(h, http.MethodGet, target, nil); rec.Code != want {
			t.Errorf("%s: %d, want %d", target, rec.Code, want)
		}
	}
}

func TestPRsUpstreamRateLimit(t *testing.T) {
	t.Parallel()
	s := prServer(t, newFakeHub(), &fakePRs{err: limitError{time.Unix(1700000000, 0).Add(12 * time.Second)}}, Options{}, nil)
	rec := do(s.Handler(), http.MethodGet, "/api/prs?repo=o/r", nil)
	p := decodeProblem(t, rec)
	if rec.Code != 429 || p.Code != model.CodeRateLimited || p.RetryAfterS != 12 {
		t.Fatalf("%d %+v", rec.Code, p)
	}
}

func TestPRsEmptyForLocalRepos(t *testing.T) {
	t.Parallel()
	prs := &fakePRs{list: []model.PRSummary{{Number: 1}}}
	s := prServer(t, newFakeHub(), prs, Options{LocalRuns: true}, nil)
	rec := do(s.Handler(), http.MethodGet, "/api/prs?repo=local/app", nil)
	if rec.Code != 200 || rec.Body.String() != "[]\n" || prs.listHits != 0 {
		t.Fatalf("%d %q hits=%d", rec.Code, rec.Body.String(), prs.listHits)
	}
	if rec := do(s.Handler(), http.MethodGet, "/api/pr?repo=local/app&number=1", nil); rec.Code != 404 {
		t.Fatalf("local pr detail: %d", rec.Code)
	}
}

func TestPRDetailJoinsRunsAndRollup(t *testing.T) {
	t.Parallel()
	prs := &fakePRs{
		list: []model.PRSummary{{Repo: "o/r", Number: 3, HeadSHA: "abcdef1", Base: "main"}},
		checks: []model.Check{
			{ID: 1, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, RunID: 11, JobID: 1, Required: true},
			{ID: 2, Name: "lint", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, RunID: 11, JobID: 2},
			{ID: 3, Name: "external", Status: model.StatusInProgress},
		},
	}
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{{RunRef: model.RunRef{ID: 11}}, {RunRef: model.RunRef{ID: 12}}}
	s := prServer(t, hub, prs, Options{}, nil)
	rec := do(s.Handler(), http.MethodGet, "/api/pr?repo=o/r&number=3", nil)
	var d model.PRDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if len(d.Runs) != 1 || d.Runs[0].ID != 11 || len(d.Checks) != 3 {
		t.Fatalf("runs %+v checks %d", d.Runs, len(d.Checks))
	}
	c := d.PR.Checks
	if c.Total != 3 || c.Failure != 1 || c.Success != 1 || c.Running != 1 || c.State != "failure" || len(c.RequiredFailing) != 1 || c.RequiredFailing[0] != "test" {
		t.Fatalf("rollup = %+v", c)
	}
}

func TestPRsPagePagesAndCachesPerCursor(t *testing.T) {
	t.Parallel()
	prs := &fakePRs{list: []model.PRSummary{{Repo: "o/r", Number: 7, State: "closed", Checks: model.Rollup(nil)}}}
	h := prServer(t, newFakeHub(), prs, Options{}, nil).Handler()
	var first, second model.PRPage
	for range 2 {
		rec := do(h, http.MethodGet, "/api/prs/page?repo=o/r&state=closed&limit=100", nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil || rec.Code != 200 || !first.HasMore || first.Next != "c1" || len(first.PRs) != 1 {
			t.Fatalf("first: %d %s", rec.Code, rec.Body.String())
		}
	}
	rec := do(h, http.MethodGet, "/api/prs/page?repo=o/r&state=closed&limit=100&cursor=c1", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &second); err != nil || second.HasMore || second.PRs[0].Number != 1 {
		t.Fatalf("second: %d %s", rec.Code, rec.Body.String())
	}
	if len(prs.cursors) != 2 || prs.cursors[0] != "" || prs.cursors[1] != "c1" {
		t.Fatalf("upstream reads = %q, want one per distinct cursor", prs.cursors)
	}
	if rec := do(h, http.MethodGet, "/api/prs?repo=o/r&state=closed&limit=100", nil); rec.Code != 200 || rec.Body.String()[0] != '[' {
		t.Fatalf("legacy list: %d %s", rec.Code, rec.Body.String())
	}
	if prs.listHits != 2 {
		t.Fatalf("legacy list missed the shared cache: %d reads", prs.listHits)
	}
}

func TestPRCountsCachedOneQueryPerWindow(t *testing.T) {
	t.Parallel()
	prs := &fakePRs{counts: model.PRCounts{Open: 3, Closed: 185, All: 188}}
	h := prServer(t, newFakeHub(), prs, Options{}, nil).Handler()
	for range 3 {
		rec := do(h, http.MethodGet, "/api/prs/counts?repo=o/r", nil)
		var got model.PRCounts
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || got != prs.counts {
			t.Fatalf("counts: %d %s", rec.Code, rec.Body.String())
		}
	}
	if prs.countHit != 1 {
		t.Fatalf("count queries = %d, want 1", prs.countHit)
	}
	if rec := do(h, http.MethodGet, "/api/prs/counts?repo=o/other", nil); rec.Code != 404 {
		t.Fatalf("unfollowed repo: %d", rec.Code)
	}
}
