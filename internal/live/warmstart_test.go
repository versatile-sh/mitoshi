package live

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type etagFake struct {
	*httptest.Server
	billed, conditional atomic.Int64
}

func newEtagFake() *etagFake {
	f := &etagFake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch p := r.URL.Path; {
		case strings.HasSuffix(p, "/jobs"):
			body = `{"jobs":[{"id":1,"name":"j","status":"completed","conclusion":"success","labels":["ubuntu-latest"]}]}`
		case strings.Contains(p, "/actions/runs/"):
			body = `{"id":7,"name":"ci","status":"completed","conclusion":"success","run_attempt":1,"created_at":"2026-12-19T10:00:00Z","updated_at":"2026-12-19T10:01:00Z"}`
		default:
			http.NotFound(w, r)
			return
		}
		etag := fmt.Sprintf("\"%d\"", len(body))
		if r.Header.Get("If-None-Match") == etag {
			f.conditional.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		f.billed.Add(1)
		w.Header().Set("ETag", etag)
		_, _ = w.Write([]byte(body))
	}))
	return f
}

func TestAReportAsksForTheJobsAloneOfTheRunsAListNamed(t *testing.T) {
	var lists, jobs atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case strings.HasSuffix(p, "/actions/runs"):
			lists.Add(1)
			runs := make([]string, 10)
			for i := range runs {
				runs[i] = fmt.Sprintf(`{"id":%d,"name":"ci","status":"completed","conclusion":"success","run_attempt":1,"created_at":"2026-12-19T10:00:00Z","updated_at":"2026-12-19T10:01:00Z"}`, i+1)
			}
			_, _ = fmt.Fprintf(w, `{"workflow_runs":[%s]}`, strings.Join(runs, ","))
		case strings.HasSuffix(p, "/attempts/1/jobs"):
			jobs.Add(1)
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":1,"name":"j","status":"completed","conclusion":"success"}]}`)
		default:
			t.Errorf("asked for %s", p)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := github.NewClient("tok", srv.URL)
	client.SetCache(&memCache{})
	src := github.NewSource(client)
	runs, err := src.ListRuns(t.Context(), repo, model.ListOptions{})
	if err != nil || len(runs) != 10 {
		t.Fatalf("%d runs, %v", len(runs), err)
	}
	p := New(Options{Repos: []string{repo}, Source: src})
	for _, told := range runs {
		run, err := p.RunJobs(t.Context(), repo, told.ID, told.Attempt)
		if err != nil || len(run.Jobs) != 1 || run.Workflow != "ci" || run.Repo != repo {
			t.Fatalf("run %d = %+v, %v", told.ID, run, err)
		}
	}
	if lists.Load() != 1 || jobs.Load() != 10 {
		t.Fatalf("%d lists and %d questions for jobs, want 1 and 10", lists.Load(), jobs.Load())
	}
}

func TestWarmStartReadsFinishedRunsFromTheStoreWithZeroRequests(t *testing.T) {
	fake := newEtagFake()
	defer fake.Close()
	dir := t.TempDir()
	read := func() {
		st, err := store.Open("file:" + dir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = st.Close() }()
		client := github.NewClient("tok", fake.URL)
		client.SetCache(st.(model.Cache))
		p := New(Options{Repos: []string{repo}, Source: github.NewSource(client)})
		p.v = fakeViewer{}
		for id := int64(1); id <= 10; id++ {
			if _, err := p.RunJobs(context.Background(), repo, id, 1); err != nil {
				t.Fatal(err)
			}
		}
	}
	read()
	if got := fake.billed.Load(); got != 20 {
		t.Fatalf("cold billed = %d, want 20 (run and jobs of 10 runs)", got)
	}
	billed, conditional := fake.billed.Load(), fake.conditional.Load()
	read()
	if fake.billed.Load() != billed || fake.conditional.Load() != conditional {
		t.Fatalf("warm start sent %d billed and %d conditional requests, want none",
			fake.billed.Load()-billed, fake.conditional.Load()-conditional)
	}
}
