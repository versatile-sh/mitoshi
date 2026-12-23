package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestPassedOnCommitAsksOnceForEachRunThatPassed(t *testing.T) {
	t.Parallel()
	row := func(id, path, conclusion string) string {
		return `{"id":` + id + `,"path":"` + path + `","run_attempt":2,"status":"completed","conclusion":"` + conclusion + `","head_sha":"` + headSHA + `"}`
	}
	const ci = ".github/workflows/ci.yml"
	list := `{"total_count":6,"workflow_runs":[` + row("9", ci, "failure") + `,` + row("8", ci, "success") + `,` + row("7", ".github/workflows/lint.yml", "success") + `,` +
		row("6", ci, "cancelled") + `,` + row("5", ci, "success") + `,` + row("4", ci, "success") + `]}`
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path == "/repos/o/r/actions/runs" {
			_, _ = w.Write([]byte(list))
			return
		}
		_, _ = w.Write([]byte(`{"total_count":1,"jobs":[{"id":1,"name":"unit","status":"completed","conclusion":"success"}]}`))
	}))
	t.Cleanup(srv.Close)
	c := NewClient("tok", srv.URL)
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9, Attempt: 2}, WorkflowPath: ci, SHA: headSHA}
	got, err := NewDiagSource(NewSource(c), c, nil).PassedOnCommit(context.Background(), run, 2)
	if err != nil || len(got) != 2 || got[0].ID != 8 || got[1].ID != 5 || len(got[0].Jobs) != 1 || got[1].Conclusion != model.ConclusionSuccess {
		t.Errorf("runs = %+v, %v", got, err)
	}
	if want := []string{"/repos/o/r/actions/runs", "/repos/o/r/actions/runs/8/attempts/2/jobs", "/repos/o/r/actions/runs/5/attempts/2/jobs"}; !slices.Equal(asked, want) {
		t.Errorf("asked for %q, want %q", asked, want)
	}
}
