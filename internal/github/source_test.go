package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type recorder struct {
	mu   sync.Mutex
	urls []string
}

func (r *recorder) add(u string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.urls = append(r.urls, u)
}

func (r *recorder) has(sub string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.urls {
		if strings.Contains(u, sub) {
			return true
		}
	}
	return false
}

func newSource(t *testing.T, h http.Handler) (model.Source, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	s := NewSource(NewClient("t", srv.URL)).(*source)
	s.now = func() time.Time { return time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC) }
	return s, srv
}

func TestSourceGetRunLatestAttempt(t *testing.T) {
	t.Parallel()
	runJSON, _ := os.ReadFile("testdata/vtc-50322554217.run.api.json")
	jobsJSON, _ := os.ReadFile("testdata/vtc-50322554217.jobs.api.json")
	rec := &recorder{}
	s, _ := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r.URL.RequestURI())
		switch r.URL.Path {
		case "/repos/versatile-sh/vtc/actions/runs/50322554217":
			_, _ = w.Write(runJSON)
		case "/repos/versatile-sh/vtc/actions/runs/50322554217/attempts/2/jobs":
			_, _ = w.Write(jobsJSON)
		default:
			http.NotFound(w, r)
		}
	}))
	run, err := s.GetRun(context.Background(), "versatile-sh/vtc", 50322554217, 0)
	if err != nil {
		t.Fatal(err)
	}
	if run.Attempt != 2 || len(run.Jobs) != 56 || run.Repo != "versatile-sh/vtc" {
		t.Fatalf("run attempt=%d jobs=%d repo=%s", run.Attempt, len(run.Jobs), run.Repo)
	}
	if !rec.has("per_page=100") {
		t.Fatalf("urls = %v", rec.urls)
	}
}

func TestSourceGetRunExplicitAttemptAndJobPages(t *testing.T) {
	t.Parallel()
	var srvURL string
	s, srv := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/actions/runs/9/attempts/1":
			_, _ = fmt.Fprint(w, `{"id":9,"run_attempt":1,"status":"in_progress","name":"ci","path":".github/workflows/ci.yml"}`)
		case "/repos/o/r/actions/runs/9/attempts/1/jobs":
			if r.URL.Query().Get("page") == "2" {
				_, _ = fmt.Fprint(w, `{"jobs":[{"id":2,"name":"b","status":"queued","labels":["ubuntu-latest"]}]}`)
				return
			}
			w.Header().Set("Link", fmt.Sprintf(`<%s/repos/o/r/actions/runs/9/attempts/1/jobs?per_page=100&page=2>; rel="next"`, srvURL))
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":1,"name":"a","status":"in_progress"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	srvURL = srv.URL
	run, err := s.GetRun(context.Background(), "o/r", 9, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Jobs) != 2 || run.Jobs[1].ID != 2 || run.Status != model.StatusInProgress || run.CompletedAt != nil {
		t.Fatalf("run = %+v", run)
	}
}

func TestSourceAsksForSmallerPagesOfJobsWhenGitHubGivesUpOnAWholeOne(t *testing.T) {
	t.Parallel()
	const jobs = 70
	rec := &recorder{}
	status := http.StatusBadGateway
	s, _ := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/jobs") {
			_, _ = fmt.Fprint(w, `{"id":9,"run_attempt":2,"status":"in_progress","name":"ci"}`)
			return
		}
		rec.add(r.URL.RawQuery)
		size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if size > 30 {
			w.WriteHeader(status)
			return
		}
		var list []string
		for id := max(page-1, 0)*size + 1; id <= min(max(page, 1)*size, jobs); id++ {
			list = append(list, fmt.Sprintf(`{"id":%d,"name":"job %d","status":"queued"}`, id, id))
		}
		_, _ = fmt.Fprintf(w, `{"total_count":%d,"jobs":[%s]}`, jobs, strings.Join(list, ","))
	}))
	for read, asks := range [][]string{
		{"per_page=1", "per_page=100", "per_page=30", "per_page=30&page=2", "per_page=30&page=3"},
		{"per_page=30", "per_page=30&page=2", "per_page=30&page=3"},
	} {
		rec.urls = nil
		run, err := s.GetRun(context.Background(), "o/r", 9, 2)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]int64, len(run.Jobs))
		for i, j := range run.Jobs {
			ids[i] = j.ID
		}
		if len(ids) != jobs || !slices.IsSorted(ids) {
			t.Errorf("read %d: jobs %v, want 1 to %d in order", read, ids, jobs)
		}
		slices.Sort(rec.urls)
		slices.Sort(asks)
		if !slices.Equal(rec.urls, asks) {
			t.Errorf("read %d asked for %v, want %v", read, rec.urls, asks)
		}
	}
	status = http.StatusForbidden
	rec.urls = nil
	if _, err := s.GetRun(context.Background(), "o/other", 9, 2); err == nil || len(rec.urls) != 1 {
		t.Errorf("err %v after %v, want the refusal after one question", err, rec.urls)
	}
}

func TestSourceGetRunAsksOnlyForTheJobsOfAListedRun(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	answer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r.URL.Path)
		switch r.URL.Path {
		case "/repos/o/r/actions/runs":
			_, _ = fmt.Fprint(w, `{"workflow_runs":[{"id":9,"run_attempt":2,"name":"ci","status":"completed","conclusion":"success","head_branch":"main"}]}`)
		case "/repos/o/r/actions/runs/9/attempts/2":
			_, _ = fmt.Fprint(w, `{"id":9,"run_attempt":2,"name":"ci","status":"completed","conclusion":"success","head_branch":"main"}`)
		case "/repos/o/r/actions/runs/9/attempts/2/jobs":
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":1,"name":"a","status":"completed","conclusion":"success"}]}`)
		default:
			http.NotFound(w, r)
		}
	})
	s, _ := newSource(t, answer)
	runs, err := s.ListRuns(context.Background(), "o/r", model.ListOptions{})
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %+v err = %v", runs, err)
	}
	got, err := s.GetRun(WithListed(context.Background(), runs[0]), "o/r", 9, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.has("/attempts/2/jobs") || len(rec.urls) != 2 {
		t.Fatalf("asked for %v, want the list and the jobs", rec.urls)
	}
	other, _ := newSource(t, answer)
	whole, err := other.GetRun(context.Background(), "o/r", 9, 2)
	if err != nil {
		t.Fatal(err)
	}
	got.ObservedAt, whole.ObservedAt = time.Time{}, time.Time{}
	if !reflect.DeepEqual(got, whole) {
		t.Fatalf("a listed run with its jobs is\n%+v\nwant what GitHub answers for the run\n%+v", got, whole)
	}
	if _, err := s.GetRun(WithListed(context.Background(), runs[0]), "o/r", 9, 1); err == nil {
		t.Fatal("another attempt was answered from the listed one")
	}
}

func TestSourceGetRunAsksOnlyForTheRunWithoutItsJobs(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	s, _ := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r.URL.Path)
		_, _ = fmt.Fprint(w, `{"id":9,"name":"ci","path":".github/workflows/ci.yml","head_sha":"abc","status":"in_progress","repository":{"full_name":"O/R"}}`)
	}))
	run, err := s.GetRun(WithoutJobs(context.Background()), "o/r", 9, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rec.urls, []string{"/repos/o/r/actions/runs/9"}) {
		t.Errorf("asked for %v, want the run only", rec.urls)
	}
	if run.ID != 9 || run.Attempt != 1 || run.Repo != "o/r" || run.Status != model.StatusInProgress || run.SHA != "abc" || len(run.Jobs) != 0 {
		t.Errorf("run = %+v", run)
	}
}

func TestSourceListRunsFilters(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	s, _ := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r.URL.RequestURI())
		_, _ = fmt.Fprint(w, `{"workflow_runs":[{"id":1,"run_attempt":1,"name":"ci","status":"completed","conclusion":"failure","head_branch":"main"}]}`)
	}))
	runs, err := s.ListRuns(context.Background(), "o/r", model.ListOptions{Workflow: "ci.yml", Branch: "main", Status: "failure", Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Repo != "o/r" || runs[0].Conclusion != model.ConclusionFailure || len(runs[0].Jobs) != 0 {
		t.Fatalf("runs = %+v", runs)
	}
	for _, want := range []string{"/repos/o/r/actions/workflows/ci.yml/runs?", "per_page=100", "branch=main", "status=failure"} {
		if !rec.has(want) {
			t.Errorf("missing %q in %v", want, rec.urls)
		}
	}
	if _, err := s.ListRuns(context.Background(), "bad", model.ListOptions{}); err == nil {
		t.Error("want repo format error")
	}
	if s.Provider() != "github" {
		t.Error("provider")
	}
}

func TestSourceHistory(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	s, _ := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r.URL.RequestURI())
		switch r.URL.Path {
		case "/repos/o/r/actions/workflows/ci.yml/runs":
			_, _ = fmt.Fprint(w, `{"workflow_runs":[
{"id":30,"run_attempt":1,"name":"ci","status":"completed","conclusion":"success","created_at":"2026-12-18T12:00:00Z"},
{"id":20,"run_attempt":2,"name":"ci","status":"completed","conclusion":"success","created_at":"2026-12-18T10:00:00Z"},
{"id":10,"run_attempt":1,"name":"ci","status":"completed","conclusion":"success","created_at":"2026-12-18T09:00:00Z"}]}`)
		case "/repos/o/r/actions/runs/20/attempts/2/jobs":
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":1,"name":"a","status":"completed"}]}`)
		case "/repos/o/r/actions/runs/10/attempts/1/jobs":
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":2,"name":"a","status":"completed"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	cur := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 30, Attempt: 1}, WorkflowPath: ".github/workflows/ci.yml", Branch: "main", CreatedAt: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	h, err := s.History(context.Background(), cur, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 2 || h[0].ID != 20 || h[1].ID != 10 || len(h[0].Jobs) != 1 || h[0].Attempt != 2 {
		t.Fatalf("history = %+v", h)
	}
	if !rec.has("status=success") || !rec.has("branch=main") {
		t.Fatalf("urls = %v", rec.urls)
	}
	one, err := s.History(context.Background(), cur, 1)
	if err != nil || len(one) != 1 {
		t.Fatalf("one=%v err=%v", one, err)
	}
	if _, err := s.History(context.Background(), model.Run{RunRef: model.RunRef{Repo: "o/r"}}, 3); err == nil {
		t.Error("want error without workflow path")
	}
}

func TestSourceCountRunsReadsTotalCountsWithOneRunPerRequest(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var queries []string
	s, _ := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.RawQuery)
		mu.Unlock()
		total := 640
		switch r.URL.Query().Get("status") {
		case "failure":
			total = 31
		case "timed_out":
			total = 4
		}
		_, _ = fmt.Fprintf(w, `{"total_count":%d,"workflow_runs":[]}`, total)
	}))
	got, err := s.(model.RunCounter).CountRuns(context.Background(), "o/r", time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 640 || got.Failed != 35 {
		t.Fatalf("count = %+v, want total 640 failed 35", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(queries) != 3 {
		t.Fatalf("requests = %v", queries)
	}
	for _, q := range queries {
		if !strings.Contains(q, "per_page=1") || !strings.Contains(q, "created=%3E%3D2026-12-11T12%3A00%3A00Z") {
			t.Fatalf("query = %s", q)
		}
	}
}

func TestSourceCountRunsAsksItsThreeCountsTogether(t *testing.T) {
	t.Parallel()
	var arrived atomic.Int32
	all := make(chan struct{})
	s, _ := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if arrived.Add(1) == 3 {
			close(all)
		}
		select {
		case <-all:
			_, _ = fmt.Fprint(w, `{"total_count":5,"workflow_runs":[]}`)
		case <-r.Context().Done():
		}
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := s.(model.RunCounter).CountRuns(ctx, "o/r", time.Unix(0, 0))
	if err != nil || got.Total != 5 || got.Failed != 10 {
		t.Fatalf("count = %+v, err = %v", got, err)
	}
}
