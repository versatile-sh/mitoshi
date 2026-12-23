package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func listedGitHub(t *testing.T, rec *recorder, listed string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/repos/o/r/actions/runs")
		rec.add(path)
		switch {
		case path == "":
			_, _ = fmt.Fprintf(w, `{"workflow_runs":[%s]}`, listed)
		case strings.HasSuffix(path, "/jobs"):
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":1,"name":"build","status":"completed","conclusion":"success"}]}`)
		default:
			_, _ = fmt.Fprint(w, listed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func listedSource(url string, cache model.Cache) *source {
	c := NewClient("tok", url)
	if cache != nil {
		c.SetCache(cache)
	}
	s := NewSource(c).(*source)
	s.now = func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
	return s
}

func (r *recorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	urls := r.urls
	r.urls = nil
	return urls
}

func TestAReportTakesAFinishedRunFromTheListThatNamedIt(t *testing.T) {
	const run = `{"id":9,"run_attempt":1,"run_number":41,"name":"ci","path":".github/workflows/ci.yml","status":"completed","conclusion":"failure","head_branch":"main","head_sha":"abc",
		"display_title":"Fix it","actor":{"login":"ana"},"created_at":"2026-12-22T10:00:00Z","run_started_at":"2026-12-22T10:00:05Z","updated_at":"2026-12-22T10:04:00Z","repository":{"full_name":"o/r"}}`
	rec, cache := &recorder{}, &memCache{}
	url := listedGitHub(t, rec, run)
	s := listedSource(url, cache)
	if _, err := s.ListRuns(t.Context(), "o/r", model.ListOptions{}); err != nil {
		t.Fatal(err)
	}
	rec.take()
	report := AsListed(WithoutDefs(t.Context()))
	got, err := s.GetRun(report, "o/r", 9, 1)
	if err != nil {
		t.Fatal(err)
	}
	if asked := rec.take(); !slices.Equal(asked, []string{"/9/attempts/1/jobs"}) {
		t.Fatalf("asked for %v, want the jobs alone", asked)
	}
	whole, err := listedSource(url, nil).GetRun(WithoutDefs(t.Context()), "o/r", 9, 1)
	if err != nil || !reflect.DeepEqual(got, whole) {
		t.Fatalf("from the list %+v\nwant what the run itself says %+v, %v", got, whole, err)
	}
	rec.take()
	if _, err := listedSource(url, cache).GetRun(report, "o/r", 9, 1); err != nil || len(rec.take()) != 0 {
		t.Errorf("after a restart the report asked again, %v", err)
	}
	if _, err := s.GetRun(WithoutDefs(t.Context()), "o/r", 9, 1); err != nil {
		t.Fatal(err)
	}
	if asked := rec.take(); !slices.Equal(asked, []string{"/9/attempts/1"}) {
		t.Errorf("a page of the run asked for %v, want the run itself", asked)
	}
}

func TestAReportAsksForTheRunWhenTheListCannotTellIt(t *testing.T) {
	asked := func(t *testing.T, listed string, attempt int, cache model.Cache, before func(*Client)) []string {
		t.Helper()
		rec := &recorder{}
		s := listedSource(listedGitHub(t, rec, listed), cache)
		if before != nil {
			before(s.c)
		}
		if _, err := s.ListRuns(t.Context(), "o/r", model.ListOptions{}); err != nil {
			t.Fatal(err)
		}
		rec.take()
		if _, err := s.GetRun(AsListed(WithoutDefs(t.Context())), "o/r", 9, attempt); err != nil {
			t.Fatal(err)
		}
		return rec.take()
	}
	one := func(attempt int, status string) string {
		return fmt.Sprintf(`{"id":9,"run_attempt":%d,"name":"ci","status":%q,"conclusion":"success"}`, attempt, status)
	}
	for name, got := range map[string][]string{
		"a run that goes on":            asked(t, one(1, "in_progress"), 1, &memCache{}, nil),
		"a run that waits for approval": asked(t, `{"id":9,"run_attempt":1,"status":"completed","conclusion":"action_required"}`, 1, &memCache{}, nil),
		"a server without a store":      asked(t, one(1, "completed"), 1, nil, nil),
		"a mark of an older version": asked(t, one(1, "completed"), 1, &memCache{}, func(c *Client) {
			c.finished(context.Background(), "o/r", 9, 1, nil)
		}),
	} {
		if !slices.Equal(got, []string{"/9/attempts/1", "/9/attempts/1/jobs"}) {
			t.Errorf("%s: asked for %v, want the run and its jobs", name, got)
		}
	}
	if got := asked(t, one(2, "completed"), 2, &memCache{}, nil); !slices.Equal(got, []string{"/9/attempts/2", "/9/attempts/2/jobs"}) {
		t.Errorf("a second attempt: asked for %v, want the attempt and its jobs: a list gives it the start of the first one", got)
	}
}
