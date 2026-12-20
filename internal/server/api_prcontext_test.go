package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type contextPRs struct {
	fakePRs
	files   model.PRFiles
	context model.PRContext
	heads   []string
}

func (f *contextPRs) PullRequestFiles(ctx context.Context, repo string, number int, head string) (model.PRFiles, error) {
	f.heads = append(f.heads, head)
	return f.files, f.err
}

func (f *contextPRs) PullRequestContext(ctx context.Context, repo string, number int) (model.PRContext, error) {
	return f.context, f.err
}

type textWorkflows struct {
	fakeWorkflows
	text string
}

func (f *textWorkflows) WorkflowText(ctx context.Context, run model.Run) (string, error) {
	f.calls++
	return f.text, nil
}

func TestPRFilesAndContextEndpoints(t *testing.T) {
	t.Parallel()
	prs := &contextPRs{
		files:   model.PRFiles{HeadSHA: "a", Files: []model.PRFile{{Filename: "main.go", Status: "modified", Additions: 2, Patch: "@@ -1 +1,2 @@"}}},
		context: model.PRContext{Available: true, ReviewDecision: "APPROVED", Body: "Fixes the shard plan.", Labels: []model.PRLabel{{Name: "perf", Color: "a2eeef"}}, Commits: 2, Closing: []model.PRIssueRef{{Number: 12, Title: "Bug", State: "OPEN", URL: "https://github.com/o/r/issues/12"}}, Reviews: []model.PRReview{{Author: "amy", State: "APPROVED"}}},
	}
	s := prServer(t, newFakeHub(), prs, Options{}, nil)
	h := s.Handler()
	var f model.PRFiles
	rec := do(h, http.MethodGet, "/api/pr/files?repo=o/r&number=3", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &f); err != nil || rec.Code != 200 || len(f.Files) != 1 || f.Files[0].Filename != "main.go" {
		t.Fatalf("files: %d %s", rec.Code, rec.Body.String())
	}
	var c model.PRContext
	rec = do(h, http.MethodGet, "/api/pr/context?repo=o/r&number=3", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != 200 || c.ReviewDecision != "APPROVED" || len(c.Closing) != 1 || c.Closing[0].Number != 12 || c.Body != "Fixes the shard plan." || len(c.Labels) != 1 || c.Commits != 2 {
		t.Fatalf("context: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, http.MethodGet, "/api/pr/files?repo=o/r&number=3&head="+strings.Repeat("c", 40), nil); rec.Code != 200 || prs.heads[len(prs.heads)-1] != strings.Repeat("c", 40) {
		t.Fatalf("head not forwarded: %d %v", rec.Code, prs.heads)
	}
	for target, want := range map[string]int{
		"/api/pr/files?repo=o/r&number=x":         400,
		"/api/pr/files?repo=o/r&number=3&head=zz": 400,
		"/api/pr/files?repo=o/other&number=3":     404,
		"/api/pr/context?repo=o/r&number=0":       400,
		"/api/pr/context?repo=o/other&number=3":   404,
		"/api/pr/files?repo=local/app&number=3":   404,
		"/api/pr/context?repo=local/app&number=3": 404,
		"/api/run/workflow?repo=o/other&id=5":     404,
		"/api/run/workflow?repo=o/r&id=x":         400,
	} {
		if rec := do(h, http.MethodGet, target, nil); rec.Code != want {
			t.Errorf("%s: %d, want %d", target, rec.Code, want)
		}
	}
}

func TestPRFilesNeedSourceSupport(t *testing.T) {
	t.Parallel()
	s := prServer(t, newFakeHub(), &fakePRs{}, Options{}, nil)
	if rec := do(s.Handler(), http.MethodGet, "/api/pr/files?repo=o/r&number=3", nil); rec.Code != 404 {
		t.Fatalf("source without files support: %d", rec.Code)
	}
}

func TestRunWorkflowServesCappedTextWithLink(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = graphView("o/r")
	hub.view.Run.WorkflowPath = ".github/workflows/ci.yml"
	hub.view.Run.SHA = strings.Repeat("a", 40)
	hub.view.Run.URL = "https://github.com/o/r/actions/runs/5"
	wf := &textWorkflows{text: "name: ci\n"}
	s := New(Deps{Hub: hub, UI: testUI, Workflows: wf}, Options{Repos: []string{"o/r"}})
	var out model.WorkflowFile
	rec := do(s.Handler(), http.MethodGet, "/api/run/workflow?repo=o/r&id=5&attempt=1", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 || out.Text != "name: ci\n" || out.Truncated || out.Path != ".github/workflows/ci.yml" {
		t.Fatalf("workflow: %d %s", rec.Code, rec.Body.String())
	}
	if want := "https://github.com/o/r/blob/" + hub.view.Run.SHA + "/.github/workflows/ci.yml"; out.URL != want {
		t.Fatalf("url = %q, want %q", out.URL, want)
	}
	wf.text = strings.Repeat("key: value\n", 40000)
	rec = do(s.Handler(), http.MethodGet, "/api/run/workflow?repo=o/r&id=5&attempt=1", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.Truncated || len(out.Text) > 256<<10 || !strings.HasSuffix(out.Text, "value") {
		t.Fatalf("cap: %d truncated=%v len=%d", rec.Code, out.Truncated, len(out.Text))
	}
}

func TestRunWorkflowLocalAndMissing(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = graphView("local/app")
	hub.view.Run.WorkflowPath = "ci.yml"
	wf := &textWorkflows{text: "x"}
	s := New(Deps{Hub: hub, UI: testUI, Workflows: wf}, Options{Repos: []string{"o/r"}, LocalRuns: true})
	if rec := do(s.Handler(), http.MethodGet, "/api/run/workflow?repo=local/app&id=5", nil); rec.Code != 404 || wf.calls != 0 {
		t.Fatalf("local: %d calls=%d", rec.Code, wf.calls)
	}
	hub2 := newFakeHub()
	hub2.view = graphView("o/r")
	s = New(Deps{Hub: hub2, UI: testUI, Workflows: &textWorkflows{text: "x"}}, Options{Repos: []string{"o/r"}})
	if rec := do(s.Handler(), http.MethodGet, "/api/run/workflow?repo=o/r&id=5", nil); rec.Code != 404 {
		t.Fatalf("no workflow path: %d", rec.Code)
	}
}

func TestPRContextRoutesRejectAnonymousInTeamMode(t *testing.T) {
	t.Parallel()
	f, _ := govAdmin(t)
	for _, target := range []string{"/api/pr/files?repo=o/web&number=1", "/api/pr/context?repo=o/web&number=1", "/api/run/workflow?repo=o/web&id=1"} {
		if code := do(f.h, http.MethodGet, target, nil).Code; code != http.StatusUnauthorized {
			t.Errorf("anonymous GET %s: %d, want 401", target, code)
		}
	}
}

type workflowLister struct {
	model.Source
	list []model.RepoWorkflow
}

func (w workflowLister) RepoWorkflows(context.Context, string) ([]model.RepoWorkflow, error) {
	return w.list, nil
}

func TestRepoWorkflowsServesTheListAndRefusesLocalRepos(t *testing.T) {
	t.Parallel()
	src := workflowLister{list: []model.RepoWorkflow{{ID: 1, Name: "ci", Path: ".github/workflows/ci.yml", State: "active"}}}
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Source: src}, Options{Repos: []string{"o/r"}, LocalRuns: true})
	var out []model.RepoWorkflow
	rec := do(s.Handler(), http.MethodGet, "/api/repo/workflows?repo=o/r", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 || len(out) != 1 || out[0].Name != "ci" {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(s.Handler(), http.MethodGet, "/api/repo/workflows?repo=local/app", nil); rec.Code != 404 {
		t.Fatalf("local: %d", rec.Code)
	}
}
