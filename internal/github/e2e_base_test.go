package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type baseServer struct {
	mu    sync.Mutex
	asked []string
}

func (b *baseServer) serve(t *testing.T, answers map[string]string) *DiagSource {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		b.asked = append(b.asked, r.URL.Path+"?"+r.URL.Query().Encode())
		b.mu.Unlock()
		body, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
}

func TestPullOfRun(t *testing.T) {
	t.Parallel()
	const attempt = "/repos/o/r/actions/runs/9/attempts/1"
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	pull := func(number int, base, repo string) string {
		return fmt.Sprintf(`{"number":%d,"base":{"ref":%q,"repo":{"url":"https://api.github.com/repos/%s"}}}`, number, base, repo)
	}
	listed := func(number int, base, ref, sha, state, created string) string {
		return fmt.Sprintf(`{"number":%d,"state":%q,"created_at":%q,"base":{"ref":%q},"head":{"ref":%q,"sha":%q}}`, number, state, created, base, ref, sha)
	}
	fork := `{"pull_requests":[],"head_repository":{"owner":{"login":"fan"}}}`
	for name, c := range map[string]struct {
		event   string
		answers map[string]string
		want    model.RunPull
		asks    string
	}{
		"the run names it": {"pull_request", map[string]string{attempt: `{"pull_requests":[` + pull(7, "main", "O/R") + `]}`}, model.RunPull{Number: 7, Base: "main"}, ""},
		"the one into the default branch comes first": {"push", map[string]string{
			attempt: `{"pull_requests":[` + pull(7, "release", "o/r") + `,` + pull(8, "main", "o/r") + `]}`, "/repos/o/r": `{"default_branch":"main"}`,
		}, model.RunPull{Number: 8, Base: "main"}, ""},
		"a pull request of another repository": {"push", map[string]string{
			attempt: `{"pull_requests":[` + pull(7, "main", "up/r") + `]}`, "/repos/o/r/commits/" + headSHA + "/pulls": `[]`,
		}, model.RunPull{}, ""},
		"from a fork": {"pull_request", map[string]string{attempt: fork, "/repos/o/r/pulls": `[` +
			listed(12, "main", "topic", "other", "open", "2026-12-20T09:00:00Z") + `,` + listed(11, "release", "topic", headSHA, "closed", "2026-12-19T09:00:00Z") + `]`},
			model.RunPull{Number: 11, Base: "release"}, "head=fan%3Atopic"},
		"from a fork that has moved on": {"pull_request", map[string]string{attempt: fork, "/repos/o/r/pulls": `[` +
			listed(12, "main", "topic", "x", "open", "2026-12-20T11:00:00Z") + `,` + listed(11, "release", "topic", "y", "open", "2026-12-20T09:59:00Z") + `]`},
			model.RunPull{Number: 11, Base: "release"}, "state=all"},
		"from a fork without one": {"pull_request", map[string]string{attempt: fork, "/repos/o/r/pulls": `[]`}, model.RunPull{}, ""},
		"a push that got one later": {"push", map[string]string{attempt: `{"pull_requests":[]}`, "/repos/o/r/commits/" + headSHA + "/pulls": `[` +
			listed(3, "main", "elsewhere", headSHA, "open", "") + `,` + listed(4, "old", "topic", headSHA, "closed", "") + `,` + listed(5, "main", "topic", headSHA, "open", "") + `]`},
			model.RunPull{Number: 5, Base: "main"}, ""},
	} {
		var srv baseServer
		run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9, Attempt: 1}, Event: c.event, Branch: "topic", SHA: headSHA, CreatedAt: at}
		for path, body := range c.answers {
			c.answers[path] = strings.ReplaceAll(body, `"created_at":"",`, "")
		}
		got, ok, err := srv.serve(t, c.answers).PullOfRun(context.Background(), run)
		if err != nil || got != c.want || ok != (c.want.Number != 0) {
			t.Errorf("%s: %+v %v %v, want %+v", name, got, ok, err, c.want)
		}
		if !slices.ContainsFunc(srv.asked, func(q string) bool { return strings.Contains(q, c.asks) }) {
			t.Errorf("%s: asked %v", name, srv.asked)
		}
	}
	var gone baseServer
	if _, _, err := gone.serve(t, nil).PullOfRun(context.Background(), model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9}}); err == nil {
		t.Error("a run GitHub does not answer for is not a run of no pull request")
	}
}

func TestRunsBeforeKeepsOnlyRealRunsOfTheBranch(t *testing.T) {
	t.Parallel()
	one := func(id int, name, event, branch, conclusion, created, started string) string {
		return fmt.Sprintf(`{"id":%d,"run_number":%d,"run_attempt":1,"name":%q,"path":".github/workflows/e2e.yml","event":%q,"head_branch":%q,"status":"completed","conclusion":%q,"created_at":%q,"run_started_at":%q}`,
			id, id, name, event, branch, conclusion, created, started)
	}
	list := `{"workflow_runs":[` + strings.Join([]string{
		one(9, "e2e", "push", "main", "success", "2026-12-20T09:30:00Z", "2026-12-20T09:30:00Z"),
		one(5, "e2e", "push", "main", "failure", "2026-12-20T08:00:00Z", "2026-12-20T08:00:00Z"),
		one(6, "e2e", "schedule", "main", "cancelled", "2026-12-20T09:00:00Z", "2026-12-20T09:00:00Z"),
		one(7, "e2e", "pull_request", "main", "success", "2026-12-20T09:10:00Z", "2026-12-20T09:10:00Z"),
		one(8, "e2e", "push", "main", "success", "2026-12-20T09:20:00Z", "2026-12-20T12:00:00Z"),
		one(4, "e2e", "push", "main", "skipped", "2026-12-20T07:00:00Z", "2026-12-20T07:00:00Z"),
		one(3, "lint", "push", "main", "success", "2026-12-20T06:00:00Z", "2026-12-20T06:00:00Z"),
		one(2, "e2e", "push", "other", "success", "2026-12-20T05:00:00Z", "2026-12-20T05:00:00Z"),
	}, ",") + `]}`
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9}, Workflow: "e2e", WorkflowPath: ".github/workflows/e2e.yml", CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	for name, c := range map[string]struct {
		path string
		want []int64
	}{
		"/repos/o/r/actions/workflows/e2e.yml/runs": {".github/workflows/e2e.yml", []int64{6, 5, 3}},
		"/repos/o/r/actions/runs":                   {"", []int64{6, 5}},
	} {
		var srv baseServer
		run.WorkflowPath = c.path
		got, err := srv.serve(t, map[string]string{name: list}).RunsBefore(context.Background(), run, "main")
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, r := range got {
			ids = append(ids, r.ID)
			if r.Repo != "o/r" || r.Status != model.StatusCompleted {
				t.Errorf("run = %+v", r)
			}
		}
		if !slices.Equal(ids, c.want) {
			t.Errorf("%s: runs %v, want %v", name, ids, c.want)
		}
		if q := srv.asked[0]; !strings.Contains(q, "branch=main") || !strings.Contains(q, "status=completed") || !strings.Contains(q, "created=%3C2026-12-20T10%3A00%3A00Z") {
			t.Errorf("asked %s", q)
		}
	}
}

func TestRunsOfACommit(t *testing.T) {
	t.Parallel()
	var srv baseServer
	d := srv.serve(t, map[string]string{"/repos/o/r/actions/runs": `{"workflow_runs":[{"id":2,"name":"e2e","status":"in_progress","head_sha":"` + headSHA + `"},{"id":1,"name":"ci","status":"completed","head_sha":"` + headSHA + `"}]}`})
	got, err := d.RunsOf(context.Background(), "o/r", headSHA)
	if err != nil || len(got) != 2 || got[0].ID != 2 || got[0].Repo != "o/r" || got[0].Attempt != 1 || !strings.Contains(srv.asked[0], "head_sha="+headSHA) {
		t.Errorf("runs = %+v, %v, asked %v", got, err, srv.asked)
	}
}

func TestChangedFilesKeepsTheOldNameAndSaysWhenItWasCut(t *testing.T) {
	t.Parallel()
	pr := func(files int) string {
		return `{"number":7,"state":"open","changed_files":` + strconv.Itoa(files) + `,"head":{"sha":"` + headSHA + `"},"base":{"ref":"main"}}`
	}
	var srv baseServer
	d := srv.serve(t, map[string]string{"/repos/o/r/pulls/7": pr(2), "/repos/o/r/pulls/7/files": `[{"filename":"e2e/b.spec.ts","previous_filename":"e2e/a.spec.ts"},{"filename":"c.ts"}]`})
	paths, whole, err := d.ChangedFiles(context.Background(), "o/r", 7)
	if err != nil || !whole || !slices.Equal(paths, []string{"e2e/b.spec.ts", "e2e/a.spec.ts", "c.ts"}) {
		t.Errorf("paths = %v %v %v", paths, whole, err)
	}
	many := `[` + strings.TrimSuffix(strings.Repeat(`{"filename":"x.ts"},`, filesPerPage), ",") + `]`
	d = srv.serve(t, map[string]string{"/repos/o/r/pulls/7": pr(maxPRFiles + 1), "/repos/o/r/pulls/7/files": many})
	if paths, whole, err = d.ChangedFiles(context.Background(), "o/r", 7); err != nil || whole || len(paths) != maxPRFiles {
		t.Errorf("%d paths, whole %v, %v", len(paths), whole, err)
	}
}
