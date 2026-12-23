package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/answers"
)

const (
	pageSHA      = "1111111111111111111111111111111111111111"
	pageWorkflow = "name: ci\non: pull_request\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go test ./...\n"
)

type pageGitHub struct {
	*httptest.Server

	ended time.Time

	mu    sync.Mutex
	title string
	going bool
	gate  chan struct{}
	asked []string
	more  map[string][]byte
}

func newPageGitHub(t *testing.T) *pageGitHub {
	t.Helper()
	g := &pageGitHub{title: "Before", ended: time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Hour)}
	g.Server = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.Close)
	t.Cleanup(g.open)
	return g
}

func (g *pageGitHub) block() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.gate = make(chan struct{})
}

func (g *pageGitHub) open() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.gate != nil {
		close(g.gate)
		g.gate = nil
	}
}

func (g *pageGitHub) rename(title string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.title = title
}

func (g *pageGitHub) goOn(going bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.going = going
}

func (g *pageGitHub) times(path string) (n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range g.asked {
		if p == path {
			n++
		}
	}
	return n
}

func (g *pageGitHub) serve(w http.ResponseWriter, r *http.Request) {
	query, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	g.mu.Lock()
	g.asked = append(g.asked, r.URL.Path)
	gate, title, going := g.gate, g.title, g.going
	body, found := g.more[r.URL.Path]
	g.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
		g.mu.Lock()
		title, going = g.title, g.going
		g.mu.Unlock()
	}
	if !found {
		body, found = pageBody(r.URL.Path, string(query), title, going, g.ended)
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256(body)
	tag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(body)
}

func pageBody(path, query, title string, going bool, ended time.Time) ([]byte, bool) {
	type obj = map[string]any
	started := ended.Add(-5 * time.Minute)
	status, conclusion, completed := "completed", any("failure"), any(ended)
	if going {
		status, conclusion, completed = "in_progress", nil, nil
	}
	run := obj{
		"id": 100, "name": "ci", "display_title": "one", "path": ".github/workflows/ci.yml", "workflow_id": 7, "head_branch": "feat", "head_sha": pageSHA,
		"event": "pull_request", "status": status, "conclusion": conclusion, "run_attempt": 1, "run_number": 1,
		"created_at": started, "run_started_at": started, "updated_at": ended, "html_url": "https://github.test/o/r/actions/runs/100",
		"head_repository": obj{"full_name": "o/r"}, "head_commit": obj{"message": "one"},
	}
	step := obj{"name": "Run go test ./...", "number": 1, "status": status, "conclusion": conclusion, "started_at": started, "completed_at": completed}
	job := obj{"id": 11, "run_id": 100, "name": "test", "status": status, "conclusion": conclusion, "started_at": started, "completed_at": completed, "steps": []any{step}}
	check := obj{
		"id": 11, "name": "test", "status": "completed", "conclusion": "failure", "started_at": started, "completed_at": ended,
		"html_url": "https://github.test/o/r/actions/runs/100/job/11", "app": obj{"name": "GitHub Actions"},
	}
	pull := obj{
		"number": 7, "title": title, "state": "open", "user": obj{"login": "amy"}, "html_url": "https://github.test/o/r/pull/7", "changed_files": 1,
		"head": obj{"ref": "feat", "sha": pageSHA, "repo": obj{"full_name": "o/r"}}, "base": obj{"ref": "main"}, "created_at": started, "updated_at": ended,
	}
	listed := obj{
		"number": 7, "title": title, "state": "OPEN", "author": obj{"login": "amy"}, "url": "https://github.test/o/r/pull/7", "updatedAt": ended,
		"headRefName": "feat", "headRefOid": pageSHA, "baseRefName": "main",
	}
	answers := map[string]any{
		"/user":                                           obj{"login": "amy"},
		"/rate_limit":                                     obj{"resources": obj{"core": obj{"limit": 5000, "remaining": 4990, "reset": time.Now().Add(time.Hour).Unix()}}},
		"/repos/o/r":                                      obj{"full_name": "o/r", "default_branch": "main", "pushed_at": started, "open_issues_count": 1},
		"/repos/o/r/actions/workflows":                    obj{"total_count": 1, "workflows": []any{obj{"id": 7, "name": "ci", "path": ".github/workflows/ci.yml", "state": "active"}}},
		"/repos/o/r/actions/runs":                         obj{"total_count": 1, "workflow_runs": []any{run}},
		"/repos/o/r/actions/runs/100":                     run,
		"/repos/o/r/actions/jobs/11/logs":                 "2026-12-20T10:00:00.0000000Z --- FAIL: TestCheckout (0.01s)\n2026-12-20T10:00:01.0000000Z FAIL\n",
		"/repos/o/r/check-runs/11/annotations":            []any{obj{"path": "a.go", "start_line": 1, "annotation_level": "failure", "message": "exit code 1"}},
		"/repos/o/r/pulls/7":                              pull,
		"/repos/o/r/pulls/7/files":                        []any{obj{"filename": "a.go", "status": "modified", "additions": 1, "changes": 1, "patch": "@@ -1 +1 @@"}},
		"/repos/o/r/actions/runs/100/attempts/1":          run,
		"/repos/o/r/actions/runs/100/attempts/1/jobs":     obj{"total_count": 1, "jobs": []any{job}},
		"/repos/o/r/actions/runs/100/artifacts":           obj{"total_count": 1, "artifacts": []any{obj{"id": 5, "name": "coverage", "size_in_bytes": 10, "created_at": ended, "expires_at": ended.Add(720 * time.Hour)}}},
		"/repos/o/r/contents/.github/workflows/ci.yml":    obj{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(pageWorkflow))},
		"/repos/o/r/commits/" + pageSHA + "/check-runs":   obj{"total_count": 1, "check_runs": []any{check}},
		"/repos/o/r/commits/" + pageSHA + "/check-suites": obj{"total_count": 1, "check_suites": []any{obj{"id": 3, "status": "completed", "latest_check_runs_count": 1, "created_at": started, "app": obj{"slug": "github-actions"}}}},
		"/repos/o/r/commits/" + pageSHA + "/status":       obj{"state": "pending", "statuses": []any{}},
	}
	out, found := answers[path]
	switch {
	case path != "/graphql":
	case strings.Contains(query, "mergeStateStatus"):
		out = obj{"repository": obj{"pullRequest": obj{"mergeable": "MERGEABLE", "mergeStateStatus": "CLEAN"}}}
	case strings.Contains(query, "closed: pullRequests"):
		out = obj{"repository": obj{"open": obj{"totalCount": 1}, "closed": obj{"totalCount": 0}, "all": obj{"totalCount": 1}}}
	case strings.Contains(query, "r0: repository"):
		out = obj{"r0": obj{"pullRequests": obj{"nodes": []any{listed}}}}
	default:
		out = obj{"repository": obj{"pullRequests": obj{"totalCount": 1}}}
	}
	if path == "/graphql" {
		out, found = obj{"data": out}, true
	}
	if text, ok := out.(string); ok {
		return []byte(text), true
	}
	raw, err := json.Marshal(out)
	return raw, found && err == nil
}

type localServer struct {
	base string
	stop func()
	log  func() string
}

func serveFor(t *testing.T, github, storeDir string, more ...string) *localServer {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	out, errb := &lockedBuf{}, &lockedBuf{}
	done := make(chan int, 1)
	go func() {
		done <- MainServe(ctx, append([]string{"--addr", "127.0.0.1:0", "--open=false", "--discover=false", "--repo", "o/r", "--sync", "on-demand", "--store", "file:" + storeDir, "--api-url", github}, more...), out, errb)
	}()
	s := &localServer{log: errb.String, stop: sync.OnceFunc(func() {
		cancel()
		if code := <-done; code != 0 {
			t.Errorf("exit %d: %s", code, errb.String())
		}
	})}
	t.Cleanup(s.stop)
	for deadline := time.Now().Add(15 * time.Second); s.base == ""; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the server does not listen: %q %q", out.String(), errb.String())
		}
		for line := range strings.Lines(out.String()) {
			if at, ok := strings.CutPrefix(line, "mitoshi listening on "); ok && strings.HasSuffix(line, "\n") {
				s.base = strings.TrimSpace(at)
			}
		}
	}
	return s
}

func (s *localServer) get(t *testing.T, path, how string) (int, string) {
	t.Helper()
	code, _, body := s.answer(t, path, how)
	return code, body
}

func (s *localServer) answer(t *testing.T, path, how string) (int, http.Header, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if how != "" {
		req.Header.Set(answers.Header, how)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s waits for GitHub: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, string(body)
}

func (s *localServer) refresh(t *testing.T, query string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.base+"/api/refresh?"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if body, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh %s = %d %s", query, resp.StatusCode, body)
	}
}

var localPages = []struct{ path, shows string }{
	{"/api/setup", `"connected":true`},
	{"/api/overview", `"o/r"`},
	{"/api/runs?repo=o/r", `"id":100`},
	{"/api/run?repo=o/r&id=100&attempt=1", `"name":"test"`},
	{"/api/run?repo=o/r&id=100", `"name":"test"`},
	{"/api/run/attempts?repo=o/r&id=100&attempt=1", `"attempt":1`},
	{"/api/run/artifacts?repo=o/r&id=100&attempt=1", `"coverage"`},
	{"/api/run/annotations?repo=o/r&id=100&attempt=1", `"exit code 1"`},
	{"/api/run/workflow?repo=o/r&id=100&attempt=1", `go test`},
	{"/api/run/graph?repo=o/r&id=100&attempt=1", `"test"`},
	{"/api/run/diagnosis?repo=o/r&id=100&attempt=1", `TestCheckout`},
	{"/api/run/logs?repo=o/r&id=100&attempt=1&job=11", `TestCheckout`},
	{"/api/repo/workflows?repo=o/r", `workflows/ci.yml"`},
	{"/api/pr?repo=o/r&number=7", `"title":"Before"`},
	{"/api/pr/context?repo=o/r&number=7", `"mergeable":"MERGEABLE"`},
	{"/api/pr/files?repo=o/r&number=7&head=" + pageSHA, `"a.go"`},
	{"/api/pr/runs?repo=o/r&number=7", `"id":100`},
	{"/api/pr/e2e?repo=o/r&number=7", `"number":7`},
	{"/api/prs/page?repo=o/r", `"title":"Before"`},
	{"/api/prs/counts?repo=o/r", `"open":1`},
}

func openEveryPage(t *testing.T, s *localServer, round string) {
	t.Helper()
	for _, p := range localPages {
		if code, body := s.get(t, p.path, ""); code != http.StatusOK || !strings.Contains(body, p.shows) {
			t.Errorf("%s: %s = %d %.300s, want %s", round, p.path, code, body, p.shows)
		}
	}
}

func keptAnswer(path string) (head, body []byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, err
	}
	raw, err := io.ReadAll(zr)
	head, body, _ = bytes.Cut(raw, []byte("\n"))
	return head, body, err
}

func anHourLater(t *testing.T, dir string) {
	t.Helper()
	at, _ := json.Marshal(time.Now().Add(-time.Hour))
	n := 0
	err := filepath.WalkDir(filepath.Join(dir, "~cache"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		head, body, err := keptAnswer(path)
		if err != nil {
			return err
		}
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(head, &entry); err != nil {
			return err
		}
		entry["at"] = at
		if head, err = json.Marshal(entry); err != nil {
			return err
		}
		var packed bytes.Buffer
		zw := gzip.NewWriter(&packed)
		_, _ = zw.Write(append(append(head, '\n'), body...))
		if err := zw.Close(); err != nil {
			return err
		}
		n++
		return os.WriteFile(path, packed.Bytes(), 0o600)
	})
	if err != nil || n == 0 {
		t.Fatalf("%d answers in the store: %v", n, err)
	}
}

func ownFolders(t *testing.T) {
	t.Helper()
	for _, dir := range []string{"XDG_STATE_HOME", "XDG_RUNTIME_DIR", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(dir, t.TempDir())
	}
	t.Setenv("MITOSHI_TOKEN", "token")
}

func TestEveryPageThatWasReadOnceIsAnsweredWithoutGitHub(t *testing.T) {
	ownFolders(t)
	gh, dir := newPageGitHub(t), t.TempDir()
	first := serveFor(t, gh.URL, dir)
	first.refresh(t, "repo=o/r")
	openEveryPage(t, first, "first view")
	first.stop()

	anHourLater(t, dir)
	gh.block()
	again := serveFor(t, gh.URL, dir)
	openEveryPage(t, again, "after a restart, while GitHub does not answer")
	openEveryPage(t, again, "once more, while GitHub does not answer")

	const pull = "/api/pr?repo=o/r&number=7"
	rd, closeStream, resp := openStreamAt(t, http.DefaultClient, again.base+"/api/stream?answers=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream: %d", resp.StatusCode)
	}
	defer time.AfterFunc(20*time.Second, closeStream).Stop()
	rd.next(t)
	gh.rename("After")
	gh.open()
	want := fmt.Sprintf(`"path":"%s"`, strings.ReplaceAll(strings.TrimPrefix(pull, "/api/"), "&", `\u0026`))
	for told := rd.answer(t); !strings.Contains(told, want); told = rd.answer(t) {
	}
	asked := gh.times("/repos/o/r/pulls/7")
	if code, body := again.get(t, pull, answers.Held); code != http.StatusOK || !strings.Contains(body, `"title":"After"`) {
		t.Errorf("the page reads %d %.200s after it was told of the change", code, body)
	}
	if n := gh.times("/repos/o/r/pulls/7"); n != asked {
		t.Errorf("GitHub was asked %d times more for what the page was told of", n-asked)
	}
	gh.rename("Later")
	if code, body := again.get(t, pull, answers.Fresh); code != http.StatusOK || !strings.Contains(body, `"title":"Later"`) {
		t.Errorf("a person who presses refresh gets %d %.200s", code, body)
	}
}

func (s *localServer) deliver(t *testing.T, event, body string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.base+"/api/webhook", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-GitHub-Event", event)
	req.Header.Set("X-Hub-Signature-256", sign([]byte(localSecret), []byte(body)))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if said, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("delivery of %s = %d %s", event, resp.StatusCode, said)
	}
}

const localSecret = "sixteen characters or more"

func TestAWebhookIsOnTheOpenPageOfAPullRequestWhileGitHubIsNotAsked(t *testing.T) {
	ownFolders(t)
	t.Setenv("MITOSHI_WEBHOOK_SECRET", localSecret)
	gh := newPageGitHub(t)
	s := serveFor(t, gh.URL, t.TempDir())
	s.refresh(t, "repo=o/r")
	openEveryPage(t, s, "first view")
	rd, closeStream, resp := openStreamAt(t, http.DefaultClient, s.base+"/api/stream?answers=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream: %d", resp.StatusCode)
	}
	defer time.AfterFunc(30*time.Second, closeStream).Stop()
	rd.next(t)
	gh.block()

	const pull = "/api/pr?repo=o/r&number=7"
	var others []string
	until := func(shows string) {
		t.Helper()
		for {
			told := rd.answer(t)
			if !strings.Contains(told, `"path":"pr?repo=o/r\u0026number=7"`) {
				others = append(others, told)
				continue
			}
			if code, body := s.get(t, pull, answers.Held); code == http.StatusOK && strings.Contains(body, shows) {
				return
			}
		}
	}
	job := func(status, conclusion string) string {
		return fmt.Sprintf(`{"action":%q,"repository":{"full_name":"o/r"},"workflow_job":{"id":12,"run_id":100,"run_attempt":1,"name":"lint","head_sha":%q,"status":%q,"conclusion":%s}}`, status, pageSHA, status, conclusion)
	}
	s.deliver(t, "pull_request", fmt.Sprintf(`{"action":"edited","repository":{"full_name":"o/r"},"pull_request":{"number":7,"title":"After","state":"open","updated_at":%q,"head":{"ref":"feat","sha":%q,"repo":{"full_name":"o/r"}},"base":{"ref":"main"}}}`, time.Now().UTC().Format(time.RFC3339), pageSHA))
	until(`"title":"After"`)
	s.deliver(t, "workflow_job", job("in_progress", "null"))
	until(`"name":"lint","app":"GitHub Actions","status":"in_progress"`)
	s.deliver(t, "workflow_job", job("completed", `"success"`))
	until(`"name":"lint","app":"GitHub Actions","status":"completed","conclusion":"success"`)
	for _, path := range []string{"setup", "repo/workflows", "run/workflow", "run/logs"} {
		for _, told := range others {
			if strings.Contains(told, `"path":"`+path+`?`) || strings.Contains(told, `"path":"`+path+`"`) {
				t.Errorf("an event about something else told %s", told)
			}
		}
	}
}
