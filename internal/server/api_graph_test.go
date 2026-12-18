package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

type fakeWorkflows struct {
	jobs  []model.WorkflowJob
	err   error
	calls int
}

func (f *fakeWorkflows) WorkflowJobs(ctx context.Context, run model.Run) ([]model.WorkflowJob, error) {
	f.calls++
	return f.jobs, f.err
}

func graphView(repo string) model.RunView {
	jv := func(id int64, name string) model.JobView {
		return model.JobView{Job: model.Job{ID: id, Name: name, Status: model.StatusCompleted}}
	}
	return model.RunView{
		Run:  model.Run{RunRef: model.RunRef{Repo: repo, ID: 5, Attempt: 1}},
		Jobs: []model.JobView{jv(1, "build"), jv(2, "test"), jv(3, "deploy")},
	}
}

func TestGraphHandlerUsesWorkflowNeeds(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = graphView("o/r")
	wf := &fakeWorkflows{jobs: []model.WorkflowJob{
		{ID: "build"}, {ID: "test", Needs: []string{"build"}}, {ID: "deploy", Needs: []string{"test"}},
	}}
	s := New(Deps{Hub: hub, UI: testUI, Workflows: wf}, Options{Repos: []string{"o/r"}})
	rec := do(s.Handler(), http.MethodGet, "/api/run/graph?repo=o/r&id=5&attempt=1", nil)
	var g model.Graph
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if len(g.Nodes) != 3 || len(g.Edges) != 2 || len(g.Lanes) != 3 {
		t.Fatalf("graph = %+v", g)
	}
}

func TestGraphHandlerWithoutWorkflowFile(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = graphView("o/r")
	wf := &fakeWorkflows{err: errors.New("down")}
	s := New(Deps{Hub: hub, UI: testUI, Workflows: wf}, Options{Repos: []string{"o/r"}})
	rec := do(s.Handler(), http.MethodGet, "/api/run/graph?repo=o/r&id=5", nil)
	var g model.Graph
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil || rec.Code != 200 || len(g.Nodes) != 3 || len(g.Edges) != 0 || len(g.Lanes) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestGraphHandlerLocalSkipsWorkflowAndEnforcesAccess(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = graphView("local/app")
	wf := &fakeWorkflows{}
	s := New(Deps{Hub: hub, UI: testUI, Workflows: wf}, Options{Repos: []string{"o/r"}, LocalRuns: true})
	if rec := do(s.Handler(), http.MethodGet, "/api/run/graph?repo=local/app&id=5", nil); rec.Code != 200 || wf.calls != 0 {
		t.Fatalf("local: %d calls=%d", rec.Code, wf.calls)
	}
	for target, want := range map[string]int{
		"/api/run/graph?repo=o/other&id=5": 404,
		"/api/run/graph?repo=o/r&id=x":     400,
	} {
		if rec := do(s.Handler(), http.MethodGet, target, nil); rec.Code != want {
			t.Errorf("%s: %d, want %d", target, rec.Code, want)
		}
	}
}
