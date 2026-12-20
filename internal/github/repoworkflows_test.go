package github

import (
	"context"
	"net/http"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestRepoWorkflowsReadsStateInOneRequest(t *testing.T) {
	t.Parallel()
	var calls int
	s, _ := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/repos/o/r/actions/workflows" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"total_count":2,"workflows":[{"id":1,"name":"ci","path":".github/workflows/ci.yml","state":"active"},{"id":2,"name":"nightly","path":".github/workflows/nightly.yml","state":"disabled_manually"}]}`))
	}))
	got, err := s.(model.RepoWorkflowSource).RepoWorkflows(context.Background(), "o/r")
	if err != nil || len(got) != 2 || calls != 1 {
		t.Fatalf("workflows = %+v err = %v calls = %d", got, err, calls)
	}
	if got[0].Disabled || !got[1].Disabled || got[1].State != "disabled_manually" || got[1].Path != ".github/workflows/nightly.yml" {
		t.Fatalf("decoded = %+v", got)
	}
}
