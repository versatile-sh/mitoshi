package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	manyRepos   = 1000
	rowsEach    = 30
	raceSlowsBy = 8
)

func companyHub(now time.Time) (lendingHub, []string) {
	hub, repos := newFakeHub(), make([]string, manyRepos)
	ends := []model.Conclusion{model.ConclusionSuccess, model.ConclusionSuccess, model.ConclusionFailure, model.ConclusionSuccess, model.ConclusionCancelled}
	for i := range repos {
		repo := fmt.Sprintf("%s/service-%d", []string{"acme", "acme", "globex", "initech"}[i%4], i)
		rows := make([]model.RunSummary, rowsEach)
		for n := range rows {
			r := fleetRow(repo, []string{"main", "main", fmt.Sprintf("feat/change-%d-%d", i, n)}[n%3], int64(i*1000+n+1), now.Add(-time.Duration(n*(1+i%37))*time.Hour-time.Duration(i)*time.Second), ends[(i+n)%len(ends)])
			r.Number, r.Workflow, r.SHA, r.Title = n+1, []string{"CI", "Release", "Nightly"}[(i+n)%3], "0123456789abcdef0123456789abcdef01234567", fmt.Sprintf("Change number %d of service %d", n, i)
			r.URL, r.RefClass, r.DurationS, r.QueueS, r.JobsDone, r.JobsTotal = "https://github.example/"+repo, model.RefDefault, float64(60+(i*n)%900), float64((i+n)%40), 4, 4
			rows[n] = r
		}
		if i%50 == 0 {
			rows[0].Status, rows[0].Conclusion = model.StatusInProgress, ""
		}
		repos[i], hub.runs[repo] = repo, rows
	}
	return lendingHub{hub}, repos
}

type budget struct {
	path   string
	within time.Duration
	bytes  int
	allocs float64
}

func (b budget) check(t *testing.T, h http.Handler) {
	t.Helper()
	ask := func() *httptest.ResponseRecorder { return do(h, http.MethodGet, b.path, nil) }
	rec := ask()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", b.path, rec.Code, rec.Body.String())
	}
	took := make([]time.Duration, 15)
	for i := range took {
		from := time.Now()
		ask()
		took[i] = time.Since(from)
	}
	within, fastest := b.within, slices.Min(took)
	if raceDetector {
		within *= raceSlowsBy
	}
	allocs := testing.AllocsPerRun(5, func() { ask() })
	t.Logf("%s: %v, %d bytes, %.0f allocations", b.path, fastest.Round(10*time.Microsecond), rec.Body.Len(), allocs)
	if fastest > within || rec.Body.Len() > b.bytes || allocs > b.allocs {
		t.Errorf("%s: %v of %v, %d of %d bytes, %.0f of %.0f allocations", b.path, fastest, within, rec.Body.Len(), b.bytes, allocs, b.allocs)
	}
}

func TestAnswersOverAThousandRepositoriesStayInTheirBudget(t *testing.T) {
	now := time.Unix(1700000000, 0)
	hub, repos := companyHub(now)
	h := New(Deps{Hub: hub, UI: testUI, Store: &fakeStore{}, Now: func() time.Time { return now }}, Options{Repos: repos}).Handler()
	for _, b := range []budget{
		{"/api/fleet/runs?since=7d", 25 * time.Millisecond, 60_000, 5_000},
		{"/api/fleet/runs?since=7d&org=acme&workflow=CI&q=number", 25 * time.Millisecond, 60_000, 60_000},
		{"/api/fleet/runs?since=7d&repo=" + strings.Join(repos[:300], "&repo="), 25 * time.Millisecond, 60_000, 5_000},
		{"/api/fleet/options", 25 * time.Millisecond, 10_000, 12_000},
	} {
		b.check(t, h)
	}
}
