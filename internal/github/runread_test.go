package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type runServer struct {
	jobs     string
	jobsCode int
	files    atomic.Int32
	askJobs  chan struct{}
	askFile  chan struct{}
	left     chan struct{}
}

func (s *runServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/jobs"):
		close(s.askJobs)
		if s.jobsCode != 0 {
			<-s.askFile
			w.WriteHeader(s.jobsCode)
			return
		}
		<-s.askFile
		_, _ = w.Write([]byte(s.jobs))
	case strings.Contains(r.URL.Path, "/contents/"):
		s.files.Add(1)
		close(s.askFile)
		if s.jobsCode != 0 {
			<-r.Context().Done()
			close(s.left)
			return
		}
		<-s.askJobs
		_ = json.NewEncoder(w).Encode(map[string]string{
			"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(timeoutWorkflow)),
		})
	default:
		_, _ = w.Write([]byte(`{"id":1,"run_attempt":1,"status":"completed","conclusion":"success","head_sha":"abc","path":".github/workflows/ci.yml@refs/heads/main","created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:10:00Z"}`))
	}
}

func newRunServer(jobs string) *runServer {
	return &runServer{jobs: jobs, askJobs: make(chan struct{}), askFile: make(chan struct{}), left: make(chan struct{})}
}

func TestGetRunReadsTheWorkflowFileBesideTheJobs(t *testing.T) {
	t.Parallel()
	h := newRunServer(`{"total_count":1,"jobs":[{"id":5,"name":"lint","status":"completed","conclusion":"success"}]}`)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	run, err := NewSource(NewClient("t", srv.URL)).GetRun(ctx, "o/r", 1, 0)
	if err != nil {
		t.Fatalf("the jobs and the workflow file wait for each other: %v", err)
	}
	if run.WorkflowPath != ".github/workflows/ci.yml" || len(run.Jobs) != 1 || run.Jobs[0].TimeoutMinutes != 10 {
		t.Fatalf("run = %+v", run)
	}
	if h.files.Load() != 1 {
		t.Fatalf("workflow file read %d times, want 1", h.files.Load())
	}
}

func TestGetRunLeavesTheWorkflowFileWhenTheJobsFail(t *testing.T) {
	t.Parallel()
	h := newRunServer("")
	h.jobsCode = http.StatusNotFound
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	if _, err := NewSource(NewClient("t", srv.URL)).GetRun(context.Background(), "o/r", 1, 0); err == nil {
		t.Fatal("the jobs were refused and the run was read")
	}
	select {
	case <-h.left:
	case <-time.After(5 * time.Second):
		t.Fatal("the read of the workflow file goes on after the run failed")
	}
}
