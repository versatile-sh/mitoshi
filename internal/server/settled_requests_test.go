package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/sampler"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type countedGitHub struct {
	*httptest.Server
	pushed  time.Time
	mu      sync.Mutex
	runs    []map[string]any
	charged map[string]int
	uploads []upload
	jobs    []any
}

func newCountedGitHub(t *testing.T) *countedGitHub {
	t.Helper()
	g := &countedGitHub{pushed: time.Now(), charged: map[string]int{}}
	g.Server = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.Close)
	return g
}

func (g *countedGitHub) add(id int, conclusion string, ended time.Time) {
	started := ended.Add(-5 * time.Minute)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.runs = append([]map[string]any{{
		"id": id, "name": "ci", "path": ".github/workflows/ci.yml", "workflow_id": 7, "head_branch": "main", "head_sha": fmt.Sprintf("%040d", id),
		"event": "push", "status": "completed", "conclusion": conclusion, "run_attempt": 1, "run_number": id,
		"created_at": started, "run_started_at": started, "updated_at": ended, "html_url": "https://github.test/o/r/actions/runs/1",
	}}, g.runs...)
}

var requestKinds = []struct {
	name string
	path *regexp.Regexp
}{
	{"jobs", regexp.MustCompile(`/actions/runs/(\d+)/attempts/\d+/jobs$`)},
	{"artifact list", regexp.MustCompile(`/actions/runs/(\d+)/artifacts$`)},
	{"run", regexp.MustCompile(`/actions/runs/(\d+)(/attempts/\d+)?$`)},
	{"workflow runs", regexp.MustCompile(`/actions/workflows/ci.yml/runs$`)},
	{"run list", regexp.MustCompile(`/actions/runs$`)},
	{"workflow file", regexp.MustCompile(`/contents/`)},
	{"check runs", regexp.MustCompile(`/check-runs$`)},
	{"annotations", regexp.MustCompile(`/annotations$`)},
	{"job log", regexp.MustCompile(`/logs$`)},
	{"pull request", regexp.MustCompile(`/pulls/\d+$`)},
	{"graphql", regexp.MustCompile(`/graphql$`)},
}

func (g *countedGitHub) serve(w http.ResponseWriter, r *http.Request) {
	if g.download(w, r) {
		return
	}
	kind, id := "other", ""
	for _, k := range requestKinds {
		if m := k.path.FindStringSubmatch(r.URL.Path); m != nil {
			if kind = k.name; len(m) > 1 {
				id = m[1]
			}
			break
		}
	}
	body := g.body(kind, id)
	sum := sha256.Sum256(body)
	tag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	g.mu.Lock()
	g.charged[kind]++
	g.mu.Unlock()
	_, _ = w.Write(body)
}

func (g *countedGitHub) body(kind, id string) []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	run := func() map[string]any {
		i := slices.IndexFunc(g.runs, func(r map[string]any) bool { return fmt.Sprint(r["id"]) == id })
		return g.runs[max(i, 0)]
	}
	var out any
	switch kind {
	case "run list":
		out = map[string]any{"total_count": len(g.runs), "workflow_runs": g.runs}
	case "workflow runs":
		green := []map[string]any{}
		for _, r := range g.runs {
			if r["conclusion"] == "success" {
				green = append(green, r)
			}
		}
		out = map[string]any{"total_count": len(green), "workflow_runs": green}
	case "run":
		out = run()
	case "jobs":
		r := run()
		out = map[string]any{"jobs": []any{
			map[string]any{"id": 10, "name": "build", "status": "completed", "conclusion": "success", "started_at": r["run_started_at"], "completed_at": r["updated_at"]},
			map[string]any{"id": 11, "name": "browser", "status": "completed", "conclusion": r["conclusion"], "started_at": r["run_started_at"], "completed_at": r["updated_at"]},
		}}
		if g.jobs != nil {
			out = map[string]any{"jobs": g.jobs}
		}
	case "annotations":
		out = []any{}
	case "artifact list":
		list := g.artifactsOf(id)
		out = map[string]any{"total_count": len(list), "artifacts": list}
	case "check runs":
		out = map[string]any{"total_count": 0, "check_runs": []any{}}
	case "job log":
		return []byte("2026-12-20T10:00:00Z --- FAIL: TestCheckout (0.01s)\n")
	default:
		out = map[string]any{"full_name": "o/r", "pushed_at": g.pushed, "total_count": 1}
	}
	raw, _ := json.Marshal(out)
	return raw
}

func (g *countedGitHub) take() map[string]int {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := maps.Clone(g.charged)
	clear(g.charged)
	return out
}

func (g *countedGitHub) settle(t *testing.T) map[string]int {
	t.Helper()
	total := map[string]int{}
	for quiet := 0; quiet < 25; quiet++ {
		time.Sleep(10 * time.Millisecond)
		for k, n := range g.take() {
			total[k] += n
			quiet = 0
		}
	}
	return total
}

func oneCompletedRun(t *testing.T, actionsYAML, conclusion string) map[string]int {
	t.Helper()
	gh := newCountedGitHub(t)
	for i := range 12 {
		gh.add(i+1, "success", time.Now().Add(-time.Duration(30-i)*time.Hour))
	}
	path := filepath.Join(t.TempDir(), "actions.yaml")
	if err := os.WriteFile(path, []byte(actionsYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	act, err := loadActions(ctx, path, ".", extensionsPlace{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(act.close)
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	client := github.NewClient("token", gh.URL)
	src := github.NewDiagSource(github.NewSource(client), client, nil)
	eng := engine.New(src, sampler.GitHubSamples(client))
	eng.Store = st
	if err := act.configure(eng); err != nil {
		t.Fatal(err)
	}
	browser := act.browserTests(e2e.Config{Source: src, Store: st, MediaDir: t.TempDir()}, "memory")
	poller := live.New(live.Options{
		Repos: []string{"o/r"}, Source: src, Engine: eng, Fast: 5 * time.Millisecond, Slow: 5 * time.Millisecond, MinGap: time.Millisecond,
		Settler: act.settler, OnSettled: act.settled(eng), OnCompleted: browser.Completed(nil),
	})
	var wg sync.WaitGroup
	wg.Go(func() { _ = poller.Run(ctx) })
	wg.Go(func() { browser.Work(ctx) })
	wg.Go(func() { act.settler.Run(ctx) })
	t.Cleanup(func() {
		cancel()
		wg.Wait()
		browser.Close()
	})
	gh.settle(t)
	gh.add(100, conclusion, time.Now().Add(time.Second))
	poller.Refresh(ctx, "o/r")
	return gh.settle(t)
}

func TestWhatOneCompletedRunCostsInGitHubRequests(t *testing.T) {
	receiver := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(receiver.Close)
	t.Setenv("HOOK_URL", receiver.URL)
	t.Setenv("HOOK_URL_SECRET", "secret")
	sink := func(on string) string { return "sinks:\n  - { type: webhook, url_env: HOOK_URL, on: [" + on + "] }\n" }
	exports := "exports: { prometheus: { enabled: true } }\n"
	for _, c := range []struct {
		name, yaml, conclusion string
		want                   int
	}{
		{"nothing configured", "", "failure", 3},
		{"a failure sink, green run", sink("failure"), "success", 3},
		{"a failure sink, failed run", sink("failure"), "failure", 10},
		{"a sink on browser tests, failed run", sink(`broken_test, "flaky_rate:20"`), "failure", 3},
		{"a regression sink, green run", sink("regression"), "success", 7},
		{"an export, green run", exports, "success", 7},
		{"an export, failed run", exports, "failure", 10},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, total := oneCompletedRun(t, c.yaml, c.conclusion), 0
			var parts []string
			for _, kind := range slices.Sorted(maps.Keys(got)) {
				total += got[kind]
				parts = append(parts, fmt.Sprintf("%s %d", kind, got[kind]))
			}
			t.Logf("%d requests: %s", total, strings.Join(parts, ", "))
			if total != c.want {
				t.Errorf("%d requests, want %d", total, c.want)
			}
		})
	}
}
