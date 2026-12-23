// Package githubtest stands in for GitHub in tests: one repository whose last run failed, with the log of its red job.
package githubtest

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

// What Serve answers for.
const (
	Repo      = "o/calc"
	RunID     = 71
	PassedID  = 70
	RunURL    = "https://github.com/o/calc/actions/runs/71"
	JobName   = "unit"
	StepName  = "Run the tests"
	FailedAt  = "calc_test.go"
	FailedFor = "TestAdd"
	LogLine   = "add_test: got 3, want 4"
	Private   = "o/secret"
	Pull      = 12
)

const steps = `[
	{"number":1,"name":"Set up job","status":"completed","conclusion":"success","started_at":"2026-12-20T10:00:02Z","completed_at":"2026-12-20T10:00:04Z"},
	{"number":2,"name":"Check out","status":"completed","conclusion":"success","started_at":"2026-12-20T10:00:04Z","completed_at":"2026-12-20T10:00:08Z"},
	{"number":3,"name":"Run the tests","status":"completed","conclusion":"failure","started_at":"2026-12-20T10:00:08Z","completed_at":"2026-12-20T10:02:50Z"}]`

const log = `2026-12-20T10:00:02.0000000Z Current runner version: '2.330.0'
2026-12-20T10:00:04.0000000Z ##[group]Run actions/checkout@v7
2026-12-20T10:00:04.1000000Z ##[endgroup]
2026-12-20T10:00:08.0000000Z ##[group]Run go test ./...
2026-12-20T10:00:08.1000000Z go test ./...
2026-12-20T10:00:08.2000000Z ##[endgroup]
2026-12-20T10:02:40.0000000Z --- FAIL: TestAdd (0.01s)
2026-12-20T10:02:40.0000000Z     calc_test.go:12: add_test: got 3, want 4
2026-12-20T10:02:40.0000000Z FAIL
2026-12-20T10:02:40.0000000Z FAIL	example.com/calc	0.015s
2026-12-20T10:02:41.0000000Z FAIL
2026-12-20T10:02:41.0000000Z ##[error]Process completed with exit code 1.
`

func run(id int, conclusion string) string {
	return fmt.Sprintf(`{"id":%d,"name":"CI","path":".github/workflows/ci.yml","run_attempt":1,"run_number":%d,"head_branch":"main","head_sha":"027eb08fcc201b05f17f74b4dcfaa562da221b53",
		"event":"push","status":"completed","conclusion":%q,"workflow_id":5,"display_title":"Add numbers","html_url":"https://github.com/o/calc/actions/runs/%d",
		"created_at":"2026-12-20T10:00:00Z","run_started_at":"2026-12-20T10:00:00Z","updated_at":"2026-12-20T10:03:00Z",
		"repository":{"full_name":"o/calc"},"actor":{"login":"ana"},"pull_requests":[]}`, id, id-50, conclusion, id)
}

func jobs(id int, conclusion, steps string) string {
	return fmt.Sprintf(`{"total_count":1,"jobs":[{"id":%d,"name":"unit","status":"completed","conclusion":%q,"labels":["ubuntu-latest"],"html_url":"https://github.com/o/calc/actions/runs/%d/job/%d",
		"created_at":"2026-12-20T10:00:00Z","started_at":"2026-12-20T10:00:02Z","completed_at":"2026-12-20T10:02:52Z","steps":%s}]}`, id*10, conclusion, id, id*10, steps)
}

// Clone returns a new folder that is a git repository of Repo with the branch main checked out.
func Clone(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"remote", "add", "origin", "https://github.com/" + Repo + ".git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	return dir
}

// Serve starts a GitHub that knows one public repository with a failed and an earlier passed run; it answers 404 for everything else, as GitHub does for what a token may not see.
func Serve(t testing.TB) *httptest.Server {
	t.Helper()
	red, green := run(RunID, "failure"), run(PassedID, "success")
	pages := map[string]string{
		"":                                 `{"full_name":"o/calc","default_branch":"main","permissions":{"pull":true}}`,
		"/actions/runs":                    `{"total_count":2,"workflow_runs":[` + red + `,` + green + `]}`,
		"/actions/workflows":               `{"total_count":1,"workflows":[{"id":5,"name":"CI","path":".github/workflows/ci.yml","state":"active"}]}`,
		"/actions/workflows/5/runs":        `{"total_count":2,"workflow_runs":[` + red + `,` + green + `]}`,
		"/actions/workflows/ci.yml/runs":   `{"total_count":2,"workflow_runs":[` + red + `,` + green + `]}`,
		"/actions/runs/71":                 red,
		"/actions/runs/71/attempts/1":      red,
		"/actions/runs/71/jobs":            jobs(RunID, "failure", steps),
		"/actions/runs/71/artifacts":       `{"total_count":0,"artifacts":[]}`,
		"/actions/runs/70":                 green,
		"/actions/runs/70/attempts/1":      green,
		"/actions/runs/70/jobs":            jobs(PassedID, "success", strings.ReplaceAll(steps, "failure", "success")),
		"/actions/runs/70/artifacts":       `{"total_count":0,"artifacts":[]}`,
		"/actions/jobs/710/logs":           log,
		"/check-runs/710/annotations":      `[]`,
		"/pulls/12":                        `{"number":12,"title":"Add numbers","state":"open","user":{"login":"ana"},"head":{"ref":"main","sha":"027eb08fcc201b05f17f74b4dcfaa562da221b53"},"base":{"ref":"main"}}`,
		"/actions/runs/71/attempts/1/jobs": jobs(RunID, "failure", steps),
		"/actions/runs/70/attempts/1/jobs": jobs(PassedID, "success", strings.ReplaceAll(steps, "failure", "success")),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, ok := pages[strings.TrimPrefix(r.URL.Path, "/repos/"+Repo)]
		if !ok || !strings.HasPrefix(r.URL.Path, "/repos/"+Repo) || r.Method != http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"Not Found"}`)
			return
		}
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	return srv
}
