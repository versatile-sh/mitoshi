package github

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const repoRunners = `{"total_count":2,"runners":[{"id":1,"name":"box-1","status":"online","busy":true,"labels":[{"name":"self-hosted"},{"name":"gpu"}]},{"id":2,"name":"box-2","status":"offline","busy":false,"labels":[{"name":"self-hosted"}]}]}`

const orgRunners = `{"total_count":2,"runners":[{"id":2,"name":"box-2","status":"offline","busy":false,"labels":[{"name":"self-hosted"}]},{"id":3,"name":"org-1","status":"online","busy":false,"labels":[{"name":"self-hosted"}]}]}`

func runnerSourceOf(t *testing.T, h http.Handler) (model.RunnerSource, *time.Time) {
	t.Helper()
	s, _ := newSource(t, h)
	clock := time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC)
	s.(*source).now = func() time.Time { return clock }
	return s.(model.RunnerSource), &clock
}

func TestRunnersMergesRepositoryAndOrganizationAndCachesForThePollInterval(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	rs, clock := runnerSourceOf(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/repos/o/r/actions/runners":
			_, _ = w.Write([]byte(repoRunners))
		case "/orgs/o/actions/runners":
			_, _ = w.Write([]byte(orgRunners))
		default:
			http.NotFound(w, r)
		}
	}))
	got, err := rs.Runners(context.Background(), "o/r")
	if err != nil || len(got) != 3 {
		t.Fatalf("runners = %+v err = %v", got, err)
	}
	if !got[0].Online || !got[0].Busy || got[0].Labels[1] != "gpu" || got[1].Online {
		t.Fatalf("decoded = %+v", got)
	}
	if _, err := rs.Runners(context.Background(), "o/r"); err != nil || calls.Load() != 2 {
		t.Fatalf("calls inside the cache window = %d err = %v", calls.Load(), err)
	}
	*clock = clock.Add(2 * time.Minute)
	if _, err := rs.Runners(context.Background(), "o/r"); err != nil || calls.Load() != 4 {
		t.Fatalf("calls after the window = %d err = %v", calls.Load(), err)
	}
}

func TestRunnersKeepsTheOtherListWhenOneIsRefused(t *testing.T) {
	t.Parallel()
	rs, _ := runnerSourceOf(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/orgs/o/actions/runners" {
			_, _ = w.Write([]byte(orgRunners))
			return
		}
		http.Error(w, `{"message":"Must have admin rights to Repository."}`, http.StatusForbidden)
	}))
	got, err := rs.Runners(context.Background(), "o/r")
	if err != nil || len(got) != 2 {
		t.Fatalf("runners = %+v err = %v", got, err)
	}
}

func TestRunnersReportsTheRefusalWhenNothingCanBeRead(t *testing.T) {
	t.Parallel()
	rs, _ := runnerSourceOf(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}))
	_, err := rs.Runners(context.Background(), "o/r")
	if !unreadable(err) {
		t.Fatalf("err = %v", err)
	}
}
