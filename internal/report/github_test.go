package report

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const headSHA = "027eb08fcc201b05f17f74b4dcfaa562da221b53"

type pwTest struct {
	spec, group, title string
	results            []string
	err                string
}

func playwrightReport(shard, shards int, tests ...pwTest) string {
	type obj = map[string]any
	var suites []obj
	for _, t := range tests {
		var results []obj
		for i, status := range t.results {
			r := obj{"status": status, "retry": i, "duration": 1000, "errors": []obj{}}
			if status == "failed" {
				r["errors"] = []obj{{"message": t.err}}
			}
			results = append(results, r)
		}
		spec := obj{"title": t.title, "tests": []obj{{"expectedStatus": "passed", "projectName": "chromium", "results": results}}}
		suites = append(suites, obj{"title": t.spec, "file": t.spec, "suites": []obj{{"title": t.group, "specs": []obj{spec}}}})
	}
	config := obj{"rootDir": "/w", "version": "1.66.1"}
	if shards > 0 {
		config["shard"] = obj{"current": shard, "total": shards}
	}
	raw, _ := json.Marshal(obj{
		"config": config, "suites": suites, "errors": []obj{}, "stats": obj{"startTime": "2026-12-20T10:00:00.000Z", "duration": 65000},
	})
	return string(raw)
}

type fakeJob struct{ name, status, conclusion string }

type fakeRun struct {
	id, attempt, number        int
	branch, sha, event, status string
	conclusion, created        string
	pulls                      string
	jobs                       []fakeJob
	artifacts                  map[string]string
	artifactsStatus            int
}

func (r fakeRun) times() (created, started, ended string) {
	at, err := time.Parse(time.RFC3339, r.created)
	if err != nil {
		panic(err)
	}
	stamp := func(d time.Duration) string { return at.Add(d).Format(time.RFC3339) }
	return stamp(0), stamp(2 * time.Second), stamp(3 * time.Minute)
}

func (r fakeRun) json(api string) string {
	created, started, ended := r.times()
	pulls := r.pulls
	if pulls == "" {
		pulls = "[]"
	}
	return fmt.Sprintf(`{"id":%d,"name":"E2E","path":".github/workflows/e2e.yml","run_attempt":%d,"run_number":%d,"head_branch":%q,"head_sha":%q,"event":%q,"status":%q,
		"conclusion":%q,"workflow_id":5,"html_url":"https://github.com/o/r/actions/runs/%d","created_at":%q,"run_started_at":%q,"updated_at":%q,
		"repository":{"full_name":"o/r"},"head_repository":{"owner":{"login":"someone"}},"pull_requests":%s}`,
		r.id, r.attempt, r.number, r.branch, r.sha, r.event, r.status, r.conclusion, r.id, created, started, ended, strings.ReplaceAll(pulls, "API", api))
}

func (r fakeRun) jobsJSON() string {
	_, started, ended := r.times()
	var out []string
	for i, j := range r.jobs {
		done := "null"
		if j.status == "completed" {
			done = fmt.Sprintf("%q", ended)
		}
		out = append(out, fmt.Sprintf(`{"id":%d,"name":%q,"status":%q,"conclusion":%q,"labels":["ubuntu-latest"],"started_at":%q,"completed_at":%s,"steps":[]}`,
			r.id*10+i, j.name, j.status, j.conclusion, started, done))
	}
	return `{"jobs":[` + strings.Join(out, ",") + `]}`
}

type gitHub struct {
	*httptest.Server
	runs  []fakeRun
	pages map[string]string
	fail  map[string]int

	mu   sync.Mutex
	sent []call
}

func serveGitHub(t *testing.T, runs ...fakeRun) *gitHub {
	t.Helper()
	g := &gitHub{runs: runs, pages: map[string]string{"/repos/o/r": `{"default_branch":"main"}`}, fail: map[string]int{}}
	g.Server = httptest.NewServer(http.HandlerFunc(g.answer))
	t.Cleanup(g.Close)
	return g
}

func (g *gitHub) answer(w http.ResponseWriter, r *http.Request) {
	if code := g.fail[r.Method+" "+r.URL.Path]; code != 0 {
		w.WriteHeader(code)
		return
	}
	if r.Method != http.MethodGet {
		body, _ := io.ReadAll(r.Body)
		g.mu.Lock()
		g.sent = append(g.sent, call{r.Method, r.URL.Path, string(body)})
		g.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "{}")
		return
	}
	if page, ok := g.pages[r.URL.Path]; ok {
		_, _ = io.WriteString(w, page)
		return
	}
	if r.URL.Path == "/repos/o/r/actions/workflows/e2e.yml/runs" {
		_, _ = io.WriteString(w, g.list(r.URL.Query().Get("branch"), r.URL.Query().Get("status")))
		return
	}
	for _, run := range g.runs {
		if g.ofRun(w, r, run) {
			return
		}
	}
	http.NotFound(w, r)
}

func (g *gitHub) list(branch, status string) string {
	var out []string
	for _, run := range g.runs {
		if run.branch == branch && (run.status == status || run.conclusion == status) {
			out = append(out, run.json(g.URL))
		}
	}
	return `{"total_count":` + fmt.Sprint(len(out)) + `,"workflow_runs":[` + strings.Join(out, ",") + `]}`
}

func (g *gitHub) ofRun(w http.ResponseWriter, r *http.Request, run fakeRun) bool {
	root := fmt.Sprintf("/repos/o/r/actions/runs/%d", run.id)
	attempt := fmt.Sprintf("%s/attempts/%d", root, run.attempt)
	names := make([]string, 0, len(run.artifacts))
	for name := range run.artifacts {
		names = append(names, name)
	}
	slices.Sort(names)
	switch r.URL.Path {
	case root, attempt:
		_, _ = io.WriteString(w, run.json(g.URL))
		return true
	case attempt + "/jobs":
		_, _ = io.WriteString(w, run.jobsJSON())
		return true
	case root + "/artifacts":
		if run.artifactsStatus != 0 {
			w.WriteHeader(run.artifactsStatus)
			return true
		}
		_, started, _ := run.times()
		var out []string
		for i, name := range names {
			out = append(out, fmt.Sprintf(`{"id":%d,"name":%q,"size_in_bytes":900,"created_at":%q}`, run.id*10+i, name, started))
		}
		_, _ = io.WriteString(w, `{"total_count":`+fmt.Sprint(len(out))+`,"artifacts":[`+strings.Join(out, ",")+`]}`)
		return true
	}
	for i, name := range names {
		id := run.id*10 + i
		switch r.URL.Path {
		case fmt.Sprintf("/repos/o/r/actions/artifacts/%d/zip", id):
			http.Redirect(w, r, fmt.Sprintf("%s/storage/%d", g.URL, id), http.StatusFound)
			return true
		case fmt.Sprintf("/storage/%d", id):
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(zipped(run.artifacts[name])))
			return true
		}
	}
	return false
}

func zipped(report string) []byte {
	if strings.HasPrefix(report, "PK") {
		return []byte(report)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	name := "results.json"
	if strings.HasPrefix(report, "<") {
		name = "report.xml"
	}
	f, err := zw.Create(name)
	if err == nil {
		_, err = io.WriteString(f, report)
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		panic(err)
	}
	return buf.Bytes()
}

type ran struct {
	code        int
	out, stderr string
	sent        []call
}

func (r ran) to(path string) (map[string]string, bool) {
	for _, c := range r.sent {
		if c.method == http.MethodPost && c.path == path {
			var body map[string]string
			return body, json.Unmarshal([]byte(c.body), &body) == nil
		}
	}
	return nil, false
}

func (g *gitHub) analyze(t *testing.T, config string, args ...string) ran {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "mitoshi.yaml")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MITOSHI_TOKEN", "test-token")
	var out, stderr bytes.Buffer
	code := Main(context.Background(), append([]string{"https://github.com/o/r/actions/runs/71", "--api-url", g.URL, "--config", path}, args...), &out, &stderr)
	g.mu.Lock()
	defer g.mu.Unlock()
	return ran{code: code, out: out.String(), stderr: stderr.String(), sent: slices.Clone(g.sent)}
}
