package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type artifactDiag struct {
	*fakeDiag
	list  []model.Artifact
	more  bool
	err   error
	calls atomic.Int32
}

func (a *artifactDiag) RunArtifacts(context.Context, string, int64) ([]model.Artifact, bool, error) {
	a.calls.Add(1)
	return a.list, a.more, a.err
}

func extrasServer(t *testing.T, src model.Source) http.Handler {
	t.Helper()
	hub := newFakeHub()
	hub.view = diagView("o/r")
	hub.view.Run.URL = "https://github.com/o/r/actions/runs/1"
	hub.view.Run.SHA = strings.Repeat("a", 40)
	srv := newTestServer(t, hub, nil, Options{})
	srv.deps.Source = src
	srv.resyncAPI()
	return srv.Handler()
}

func TestRunArtifactsServesListAndRunLink(t *testing.T) {
	t.Parallel()
	exp := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	src := &artifactDiag{fakeDiag: newDiagFake(), list: []model.Artifact{{ID: 1, Name: "dist", SizeBytes: 10, ExpiresAt: &exp}}, more: true}
	rec := do(extrasServer(t, src), http.MethodGet, "/api/run/artifacts?repo=o/r&id=1&attempt=1", nil)
	var out model.RunArtifacts
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("artifacts: %d %s", rec.Code, rec.Body.String())
	}
	if len(out.Artifacts) != 1 || !out.Truncated || out.URL != "https://github.com/o/r/actions/runs/1#artifacts" {
		t.Fatalf("body = %+v", out)
	}
}

func TestRunArtifactsEmptyIsAnArrayAndUnsupportedIs404(t *testing.T) {
	t.Parallel()
	rec := do(extrasServer(t, &artifactDiag{fakeDiag: newDiagFake()}), http.MethodGet, "/api/run/artifacts?repo=o/r&id=1&attempt=1", nil)
	if !strings.Contains(rec.Body.String(), `"artifacts":[]`) {
		t.Fatalf("empty list: %s", rec.Body.String())
	}
	if rec := do(extrasServer(t, newDiagFake()), http.MethodGet, "/api/run/artifacts?repo=o/r&id=1&attempt=1", nil); rec.Code != 404 {
		t.Fatalf("unsupported: %d", rec.Code)
	}
}

func TestRunArtifactsUpstreamFailureIsAProblem(t *testing.T) {
	t.Parallel()
	src := &artifactDiag{fakeDiag: newDiagFake(), err: errors.New("boom")}
	if rec := do(extrasServer(t, src), http.MethodGet, "/api/run/artifacts?repo=o/r&id=1&attempt=1", nil); rec.Code < 500 {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestRunAnnotationsListsPerJobWithFileLinks(t *testing.T) {
	t.Parallel()
	src := newDiagFake()
	src.anns = map[int64][]model.Annotation{
		10: {{JobID: 10, Level: "warning", Path: "pkg/a b.go", StartLine: 3, EndLine: 5, Title: "T", Message: "m"}, {JobID: 10, Level: "notice", Message: "n"}},
		12: {{JobID: 12, Level: "failure", Path: "x.go", StartLine: 9, EndLine: 9, Message: "f"}},
	}
	rec := do(extrasServer(t, src), http.MethodGet, "/api/run/annotations?repo=o/r&id=1&attempt=1", nil)
	var out model.RunAnnotations
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("annotations: %d %s", rec.Code, rec.Body.String())
	}
	if len(out.Jobs) != 2 || out.Jobs[0].JobID != 10 || out.Jobs[0].Count != 2 || out.Jobs[1].JobID != 12 {
		t.Fatalf("jobs = %+v", out.Jobs)
	}
	sha := strings.Repeat("a", 40)
	if got := out.Jobs[0].Annotations[0].URL; got != "https://github.com/o/r/blob/"+sha+"/pkg/a%20b.go#L3-L5" {
		t.Errorf("url = %q", got)
	}
	if got := out.Jobs[0].Annotations[1].URL; got != "" {
		t.Errorf("pathless annotation url = %q", got)
	}
	if got := out.Jobs[1].Annotations[0].URL; !strings.HasSuffix(got, "/x.go#L9") {
		t.Errorf("single line url = %q", got)
	}
}

func TestRunAnnotationsSkipsQueuedJobsAndCapsJobs(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = diagView("o/r")
	for i := 0; i < 60; i++ {
		hub.view.Run.Jobs = append(hub.view.Run.Jobs, model.Job{ID: int64(100 + i), Name: "m", Status: model.StatusCompleted})
	}
	src := &countingDiag{fakeDiag: newDiagFake()}
	srv := newTestServer(t, hub, nil, Options{})
	srv.deps.Source = src
	srv.resyncAPI()
	rec := do(srv.Handler(), http.MethodGet, "/api/run/annotations?repo=o/r&id=1&attempt=1", nil)
	var out model.RunAnnotations
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.Truncated {
		t.Fatalf("cap: %d %s", rec.Code, rec.Body.String())
	}
	if n := src.calls.Load(); n != 40 {
		t.Fatalf("annotation reads = %d, want 40", n)
	}
	if src.sawQueued.Load() {
		t.Error("a queued job was read")
	}
}

type countingDiag struct {
	*fakeDiag
	calls     atomic.Int32
	sawQueued atomic.Bool
}

func (c *countingDiag) Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error) {
	c.calls.Add(1)
	if jobID == 11 {
		c.sawQueued.Store(true)
	}
	return nil, nil
}

func TestRunAnnotationsAllFailuresAreAProblem(t *testing.T) {
	t.Parallel()
	src := &failingDiag{fakeDiag: newDiagFake()}
	if rec := do(extrasServer(t, src), http.MethodGet, "/api/run/annotations?repo=o/r&id=1&attempt=1", nil); rec.Code < 500 {
		t.Fatalf("status %d", rec.Code)
	}
}

type failingDiag struct{ *fakeDiag }

func (f *failingDiag) Annotations(context.Context, string, int64) ([]model.Annotation, error) {
	return nil, errors.New("boom")
}
