package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func init() { configEvery = 20 * time.Millisecond }

type running struct {
	t    *testing.T
	gh   *countedGitHub
	base string
	home string
	file string
	out  *lockedBuf
	err  *lockedBuf
}

func startServe(t *testing.T, yaml string, args ...string) *running {
	t.Helper()
	r := &running{t: t, gh: newCountedGitHub(t), home: t.TempDir(), out: &lockedBuf{}, err: &lockedBuf{}}
	r.file = filepath.Join(r.home, "config", "mitoshi", "mitoshi.yaml")
	for name, value := range map[string]string{
		"MITOSHI_TOKEN": "token", "MITOSHI_DATABASE_URL": "",
		"XDG_CONFIG_HOME": filepath.Join(r.home, "config"), "XDG_STATE_HOME": filepath.Join(r.home, "state"),
		"XDG_CACHE_HOME": filepath.Join(r.home, "cache"), "XDG_RUNTIME_DIR": filepath.Join(r.home, "run"),
	} {
		t.Setenv(name, value)
	}
	if err := os.MkdirAll(filepath.Join(r.home, "run"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.save(r.file, yaml)
	r.gh.add(1, "failure", time.Now().Add(-time.Hour))
	args = append([]string{
		"--addr", "127.0.0.1:0", "--config", r.file, "--repo", "o/r", "--discover=false", "--store", "memory", "--api-url", r.gh.URL, "--github-budget", "100",
	}, args...)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- MainServe(ctx, args, r.out, r.err) }()
	t.Cleanup(func() {
		cancel()
		if code := <-done; code != 0 {
			t.Errorf("exit %d: %s", code, r.err.String())
		}
	})
	address := regexp.MustCompile(`http://127\.0\.0\.1:\d+`)
	r.until("the server listens", func() bool {
		r.base = address.FindString(r.out.String())
		return r.base != ""
	})
	return r
}

func (r *running) save(path, text string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path+".new", []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		r.t.Fatal(err)
	}
}

func (r *running) until(what string, ok func() bool) {
	r.t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	r.t.Fatalf("not reached: %s\nstderr: %s", what, r.err.String())
}

func (r *running) ask(method, path, body string) (int, map[string]any) {
	r.t.Helper()
	req, err := http.NewRequestWithContext(r.t.Context(), method, r.base+path, strings.NewReader(body))
	if err != nil {
		r.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	doc := map[string]any{}
	if bytes.HasPrefix(raw, []byte("{")) {
		if err := json.Unmarshal(raw, &doc); err != nil {
			r.t.Fatalf("%s: %v", path, err)
		}
	} else {
		doc["text"] = string(raw)
	}
	return resp.StatusCode, doc
}

func (r *running) get(path string) map[string]any {
	r.t.Helper()
	code, doc := r.ask(http.MethodGet, path, "")
	if code != http.StatusOK {
		r.t.Fatalf("GET %s: %d %v", path, code, doc)
	}
	return doc
}

func (r *running) finish(id int, conclusion string) {
	r.t.Helper()
	r.gh.add(id, conclusion, time.Now().Add(time.Second))
	r.until("run "+strconv.Itoa(id)+" is read", func() bool {
		if code, doc := r.ask(http.MethodPost, "/api/refresh?repo=o/r", ""); code != http.StatusOK {
			r.t.Fatalf("refresh: %d %v", code, doc)
		}
		_, doc := r.ask(http.MethodGet, "/api/runs?repo=o/r", "")
		return strings.Contains(doc["text"].(string), `"id":`+strconv.Itoa(id)+",")
	})
}

func (r *running) found(detector string) bool {
	r.t.Helper()
	analysis, _ := r.get("/api/run?repo=o/r&id=1&attempt=1")["analysis"].(map[string]any)
	list, _ := analysis["findings"].([]any)
	return slices.ContainsFunc(list, func(f any) bool { return f.(map[string]any)["detector"] == detector })
}

func (r *running) loaded() map[string]any {
	r.t.Helper()
	return r.get("/api/settings")["config"].(map[string]any)
}

func rowsOf(v any, key string) []string {
	var out []string
	list, _ := v.([]any)
	for _, row := range list {
		if s, ok := row.(string); ok {
			out = append(out, s)
		} else if m, ok := row.(map[string]any); ok {
			s, _ := m[key].(string)
			out = append(out, s)
		}
	}
	return out
}
