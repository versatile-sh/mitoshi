package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const slowRule = "rules:\n  - id: SLOW001\n    title: A job above ten seconds\n    severity: high\n    when: { duration_s: \">10\" }\n"

func TestServeAppliesASavedFileWithoutARestart(t *testing.T) {
	var messages atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		messages.Add(1)
	}))
	t.Cleanup(receiver.Close)
	t.Setenv("HOOK_URL", receiver.URL)
	t.Setenv("HOOK_URL_SECRET", "secret")
	r := startServe(t, "# nothing yet\n", "--sync", "background", "--fast", "1s", "--slow", "1s")
	if r.found("SLOW001") {
		t.Fatal("a rule before there was one")
	}

	r.save(r.file, slowRule)
	r.until("the rule finds the slow job", func() bool { return r.found("SLOW001") })
	if got := r.loaded(); !slices.Equal(rowsOf(got["changed"], ""), []string{"rules"}) || got["file"] != r.file || !strings.HasPrefix(got["digest"].(string), "sha256:") {
		t.Fatalf("config = %v", got)
	}

	r.save(r.file, slowRule+"thresholds:\n  PAR001: { ratio: 0 }\n")
	r.until("the settings name the line that is wrong", func() bool { return len(rowsOf(r.loaded()["errors"], "message")) == 1 })
	bad := r.loaded()["errors"].([]any)[0].(map[string]any)
	if bad["line"] != float64(7) || !strings.Contains(bad["message"].(string), "must be >= 1") {
		t.Fatalf("error = %v", bad)
	}
	if !r.found("SLOW001") || !strings.Contains(r.err.String(), "the last good one stays") {
		t.Fatalf("a broken file changed something, or the log is silent: %s", r.err.String())
	}

	r.save(r.file, "repos: [o/second]\nsinks:\n  - { type: webhook, url_env: HOOK_URL }\nexports: { prometheus: { enabled: true } }\ngithub: { actions: { write: true } }\npolling: { fast_s: 5 }\n")
	r.until("the new repository is followed", func() bool { return slices.Contains(rowsOf(r.get("/api/config")["repos"], ""), "o/second") })
	r.until("the rule is gone", func() bool { return !r.found("SLOW001") })
	got := r.loaded()
	if !slices.Equal(rowsOf(got["restart"], "key"), []string{"github.actions.write"}) || !slices.Equal(rowsOf(got["flags"], "key"), []string{"polling.fast_s"}) || len(got["errors"].([]any)) != 0 {
		t.Fatalf("config = %v", got)
	}
	if !strings.Contains(r.err.String(), "waits for a restart") || !strings.Contains(r.err.String(), "github.actions.write") {
		t.Fatalf("the log does not name the key: %s", r.err.String())
	}
	if text := r.get("/metrics")["text"].(string); !strings.Contains(text, "mitoshi_ci_") {
		t.Fatal("the export did not start")
	}
	r.finish(2, "failure")
	r.until("the new sink hears of a failed run", func() bool { return messages.Load() == 1 })

	r.save(r.file, "disable: [PAR001]\n")
	r.until("the repository is dropped", func() bool { return !slices.Contains(rowsOf(r.get("/api/config")["repos"], ""), "o/second") })
	if !slices.Contains(rowsOf(r.get("/api/config")["repos"], ""), "o/r") {
		t.Fatal("the repository of --repo went with it")
	}
	if text := r.get("/metrics")["text"].(string); strings.Contains(text, "mitoshi_ci_") {
		t.Fatal("the export did not stop")
	}
}

func TestARunThatWasAnalysedFollowsTheFileOnDemand(t *testing.T) {
	r := startServe(t, "# nothing yet\n")
	severities := func() []string {
		var out []string
		groups, _ := r.get("/api/findings?repo=o/r")["groups"].([]any)
		for _, g := range groups {
			if g := g.(map[string]any); g["detector"] == "SLOW001" {
				out = append(out, g["severity"].(string))
			}
		}
		return slices.Compact(out)
	}
	if r.found("SLOW001") || len(severities()) != 0 {
		t.Fatal("a rule before there was one")
	}
	r.save(r.file, slowRule)
	r.until("the rule finds the slow job", func() bool { return r.found("SLOW001") && slices.Equal(severities(), []string{"high"}) })
	r.save(r.file, strings.Replace(slowRule, "severity: high", "severity: low", 1))
	r.until("the changed rule is in force", func() bool { return slices.Equal(severities(), []string{"low"}) })
	r.save(r.file, "disable: [PAR001]\n")
	r.until("the rule is gone", func() bool { return !r.found("SLOW001") && len(severities()) == 0 })
}

func TestAPageSaveKeepsWhatTheFileSaysNow(t *testing.T) {
	r := startServe(t, "disable: [PAR001]\n")
	r.save(r.file, slowRule)
	code, doc := r.ask(http.MethodPatch, "/api/settings", `{"detectors":{"PAR004":{"enabled":false}}}`)
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, doc)
	}
	raw, _ := os.ReadFile(r.file)
	if text := string(raw); !strings.Contains(text, "SLOW001") || !strings.Contains(text, "PAR004") || strings.Contains(text, "PAR001") {
		t.Fatalf("the page wrote over the file:\n%s", text)
	}
	r.until("the rule that was saved by hand is in force", func() bool { return r.found("SLOW001") })
	r.save(r.file, "disable: [NOPE]\n")
	if code, doc := r.ask(http.MethodPatch, "/api/settings", `{"detectors":{"PAR004":{"enabled":true}}}`); code != http.StatusConflict || !strings.Contains(doc["detail"].(string), "line 1") {
		t.Fatalf("%d %v", code, doc)
	}
}

func TestSIGHUPReadsAFileThatLooksTheSame(t *testing.T) {
	r := startServe(t, "disable: [PAR001]\n")
	st, err := os.Stat(r.file)
	if err != nil {
		t.Fatal(err)
	}
	before := r.loaded()["digest"]
	next := r.file + ".next"
	if err := os.WriteFile(next, []byte("disable: [PAR004]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(next, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, r.file); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if r.loaded()["digest"] != before {
		t.Fatal("the timer read a file whose size and time are the same")
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	r.until("the file is read", func() bool { return r.loaded()["digest"] != before })
}

func TestSIGHUPStopsOnlyAProcessWhoseTerminalIsGone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		start hangup
		has   bool
		stops bool
	}{
		{"the terminal was closed", hangup{had: true}, false, true},
		{"somebody asks for a reading", hangup{had: true}, true, false},
		{"a service never had one", hangup{}, false, false},
		{"nohup asked to live on", hangup{had: true, ignored: true}, false, false},
	} {
		if got := c.start.stops(c.has); got != c.stops {
			t.Errorf("%s: stops = %v", c.name, got)
		}
	}
}
