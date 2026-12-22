package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const teamPull = `{"number":7,"title":"feat","state":"open","user":{"login":"amy"},"head":{"ref":"feat","sha":"abc1234","repo":{"full_name":"o/r"}},"base":{"ref":"main"},"updated_at":"2026-01-03T00:00:00Z","html_url":"u7"}`

func teamGitHub(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/pulls/7":
			_, _ = w.Write([]byte(teamPull))
		case r.URL.Path == "/repos/o/r/pulls/7/files":
			_, _ = w.Write([]byte(`[{"filename":"main.go","status":"modified","additions":1,"deletions":0,"changes":1,"patch":"@@ -1 +1 @@"}]`))
		case r.URL.Path == "/repos/o/r/actions/runs":
			_, _ = w.Write([]byte(`{"total_count":1,"workflow_runs":[{"id":31,"run_attempt":1,"name":"ci","head_branch":"feat","head_sha":"abc1234","event":"pull_request","status":"completed","conclusion":"success","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:01:00Z","head_repository":{"full_name":"o/r"},"head_commit":{"message":"one"}}]}`))
		case r.URL.Path == "/repos/o/r/commits/abc1234/check-runs":
			_, _ = w.Write([]byte(`{"total_count":1,"check_runs":[{"id":11,"name":"test","status":"completed","conclusion":"success","started_at":"2026-01-01T00:00:00Z","completed_at":"2026-01-01T00:01:30Z","html_url":"https://github.com/o/r/actions/runs/31/job/11","app":{"name":"GitHub Actions"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/graphql"):
			_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequest":{"mergeable":"CONFLICTING","mergeStateStatus":"DIRTY"}}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTeamSourceReadsEverythingAPullRequestPageShows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	src := &rotating{token: func(context.Context) (string, error) { return "t", nil }, apiURL: teamGitHub(t).URL}
	if pr, checks, err := src.PullRequestDetail(ctx, "o/r", 7); err != nil || pr.Number != 7 || len(checks) != 1 || checks[0].RunID != 31 {
		t.Errorf("detail = %+v %+v %v", pr, checks, err)
	}
	if f, err := src.PullRequestFiles(ctx, "o/r", 7, ""); err != nil || len(f.Files) != 1 {
		t.Errorf("files = %+v %v", f, err)
	}
	if c, err := src.PullRequestContext(ctx, "o/r", 7); err != nil || c.Mergeable != "CONFLICTING" {
		t.Errorf("context = %+v %v", c, err)
	}
	if b, err := src.PullRequestBranch(ctx, "o/r", 7); err != nil || len(b.Runs) != 1 || b.Runs[0].ID != 31 {
		t.Errorf("branch = %+v %v", b, err)
	}
	if runs, err := src.CommitRuns(ctx, "o/r", "abc1234"); err != nil || len(runs) != 1 {
		t.Errorf("commit runs = %+v %v", runs, err)
	}
}

func TestTeamSourceReportsAMissingTokenOnEveryPullRequestRead(t *testing.T) {
	t.Parallel()
	ctx, gone := context.Background(), errors.New("no token")
	src := &rotating{token: func(context.Context) (string, error) { return "", gone }}
	_, _, detail := src.PullRequestDetail(ctx, "o/r", 7)
	_, files := src.PullRequestFiles(ctx, "o/r", 7, "")
	_, about := src.PullRequestContext(ctx, "o/r", 7)
	_, branch := src.PullRequestBranch(ctx, "o/r", 7)
	_, commit := src.CommitRuns(ctx, "o/r", "abc1234")
	for name, err := range map[string]error{"detail": detail, "files": files, "context": about, "branch": branch, "commit": commit} {
		if !errors.Is(err, gone) {
			t.Errorf("%s: %v, want the token error", name, err)
		}
	}
}
