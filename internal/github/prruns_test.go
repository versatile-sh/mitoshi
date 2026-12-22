package github

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const branchRunsBody = `{"total_count":140,"workflow_runs":[
{"id":31,"run_attempt":1,"run_number":7,"name":"ci","head_branch":"feat","head_sha":"aaa1111","event":"pull_request","status":"completed","conclusion":"cancelled","created_at":"2026-01-01T00:00:00Z","run_started_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:01:00Z","head_repository":{"full_name":"Amy/r"},"head_commit":{"message":"first line\n\nlong body"}},
{"id":33,"run_attempt":2,"run_number":9,"name":"ci","head_branch":"feat","head_sha":"bbb2222","event":"pull_request","status":"completed","conclusion":"success","created_at":"2026-01-01T00:03:00Z","run_started_at":"2026-01-01T00:03:00Z","updated_at":"2026-01-01T00:04:00Z","head_repository":{"full_name":"amy/r"},"head_commit":{"message":"second"}},
{"id":32,"run_attempt":1,"run_number":8,"name":"ci","head_branch":"feat","head_sha":"ccc3333","event":"pull_request","status":"completed","conclusion":"success","created_at":"2026-01-01T00:02:00Z","head_repository":{"full_name":"bob/r"},"head_commit":{"message":"the same branch name in another fork"}}
]}`

func branchHandler(t *testing.T, asked *[]string, status int) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/7":
			_, _ = w.Write([]byte(`{"number":7,"title":"feat","state":"open","user":{"login":"amy"},"head":{"ref":"feat","sha":"ddd4444","repo":{"full_name":"amy/r"}},"base":{"ref":"main"},"updated_at":"2026-01-03T00:00:00Z","html_url":"u7"}`))
		case "/repos/o/r/actions/runs":
			*asked = append(*asked, r.URL.RawQuery)
			if status != http.StatusOK {
				w.WriteHeader(status)
				return
			}
			_, _ = w.Write([]byte(branchRunsBody))
		default:
			http.NotFound(w, r)
		}
	})
}

func runIDs(runs []model.Run) []int64 {
	out := make([]int64, 0, len(runs))
	for _, r := range runs {
		out = append(out, r.ID)
	}
	return out
}

func TestPullRequestBranchListsTheRunsOfItsOwnBranchNewestFirst(t *testing.T) {
	t.Parallel()
	var asked []string
	p := newPRTestSource(t, branchHandler(t, &asked, http.StatusOK))
	b, err := p.PullRequestBranch(context.Background(), "o/r", 7)
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "feat" || b.HeadSHA != "ddd4444" || !b.More {
		t.Fatalf("branch = %+v", b)
	}
	if got := runIDs(b.Runs); !slices.Equal(got, []int64{33, 31}) {
		t.Fatalf("runs = %v, want the ones of amy/r, newest first", got)
	}
	newest := b.Runs[0]
	if newest.Repo != "o/r" || newest.Attempt != 2 || newest.Number != 9 || newest.Workflow != "ci" || newest.Conclusion != model.ConclusionSuccess || !newest.CreatedAt.Equal(time.Date(2026, 1, 1, 0, 3, 0, 0, time.UTC)) {
		t.Fatalf("run = %+v", newest)
	}
	if b.Subjects["aaa1111"] != "first line" || b.Subjects["bbb2222"] != "second" || len(b.Subjects) != 2 {
		t.Fatalf("subjects = %v", b.Subjects)
	}
	if !slices.Equal(asked, []string{"branch=feat&per_page=100"}) {
		t.Fatalf("asked %v, want one request", asked)
	}
}

func TestCommitRunsAsksForOneCommit(t *testing.T) {
	t.Parallel()
	var asked []string
	p := newPRTestSource(t, branchHandler(t, &asked, http.StatusOK))
	runs, err := p.CommitRuns(context.Background(), "o/r", "bbb2222")
	if err != nil || !slices.Equal(runIDs(runs), []int64{33, 32, 31}) {
		t.Fatalf("runs = %v err = %v", runIDs(runs), err)
	}
	if !slices.Equal(asked, []string{"head_sha=bbb2222&per_page=100"}) {
		t.Fatalf("asked %v", asked)
	}
}

func TestPullRequestRunsReportAFailedRead(t *testing.T) {
	t.Parallel()
	var asked []string
	p := newPRTestSource(t, branchHandler(t, &asked, http.StatusForbidden))
	if _, err := p.PullRequestBranch(context.Background(), "o/r", 7); err == nil {
		t.Error("a refused listing gave no error")
	}
	if _, err := p.PullRequestBranch(context.Background(), "o/r", 8); err == nil {
		t.Error("an unknown pull request gave no error")
	}
	if _, err := p.CommitRuns(context.Background(), "nonsense", "bbb2222"); err == nil {
		t.Error("a wrong repository name gave no error")
	}
}
