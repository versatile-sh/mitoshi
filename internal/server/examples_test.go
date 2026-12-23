package server

import (
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type edit struct{ file, from, to string }

func (e edit) of(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	out := maps.Clone(files)
	if !strings.Contains(out[e.file], e.from) {
		t.Fatalf("%s has no %q", e.file, e.from)
	}
	out[e.file] = strings.Replace(out[e.file], e.from, e.to, 1)
	return out
}

func exampleFiles(t *testing.T, name string) map[string]string {
	t.Helper()
	root := filepath.Join("..", "..", "examples", "extensions", name)
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		files[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func (r *running) longTestJob() {
	ended := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	started := ended.Add(-20 * time.Minute)
	r.gh.mu.Lock()
	defer r.gh.mu.Unlock()
	r.gh.jobs = []any{map[string]any{
		"id": 10, "name": "test", "status": "completed", "conclusion": "failure", "started_at": started, "completed_at": ended,
		"steps": []any{map[string]any{"number": 1, "name": "Run the tests", "status": "completed", "conclusion": "failure", "started_at": started.Add(5 * time.Second), "completed_at": ended}},
	}}
}

func (r *running) linkOf(id string) string {
	r.t.Helper()
	x, _ := r.get("/api/config")["extensions"].(map[string]any)
	if i := slices.Index(rowsOf(x["links"], "id"), id); i >= 0 {
		return rowsOf(x["links"], "url")[i]
	}
	return ""
}

func TestTheChatExampleHasNoLinkToARunWithoutAnAddress(t *testing.T) {
	room := newChatRoom(t)
	t.Setenv("MITOSHI_EXT_GOOGLE_CHAT_URL", room.URL+"/space")
	r := startServe(t, "# nothing yet\n")
	r.install("google-chat", exampleFiles(t, "google-chat"))
	r.until("it is there", func() bool { return r.state("google-chat") == "ok" })
	code, sent := r.ask(http.MethodPost, "/api/settings/sinks/google-chat:space/test", "{}")
	if code != http.StatusOK || sent["outcome"] != "sent" || room.said("/space", "*Test message*") != 1 || room.said("/space", "Open the run") != 0 {
		t.Errorf("the test message: %d %v, %v", code, sent, room.got)
	}
}

func TestTheExamplesWorkChangeBreakAndGoWhileTheServerRuns(t *testing.T) {
	room := newChatRoom(t)
	t.Setenv("MITOSHI_EXT_GOOGLE_CHAT_URL", room.URL+"/space")
	run := 1
	fail := func(r *running) { run++; r.finish(run, "failure") }
	for _, x := range []struct {
		name           string
		args           []string
		before, act    func(r *running)
		works, changed func(r *running) bool
		change, breaks edit
		gone           func(r *running) bool
		program        string
	}{
		{
			name:    "slow-tests",
			before:  (*running).longTestJob,
			works:   func(r *running) bool { return r.found("slow-tests:TESTS001") },
			change:  edit{"extension.yaml", "TESTS001", "TESTS002"},
			changed: func(r *running) bool { return r.found("slow-tests:TESTS002") && !r.found("slow-tests:TESTS001") },
			breaks:  edit{"extension.yaml", `">600"`, `"long"`},
			gone:    func(r *running) bool { return !r.found("slow-tests:TESTS001") && !r.found("slow-tests:TESTS002") },
		},
		{
			name:    "one-long-step",
			program: "python3",
			before:  (*running).longTestJob,
			works:   func(r *running) bool { return r.found("one-long-step:one-long-step") },
			change:  edit{"check.py", "LONG_JOB_S = 300", "LONG_JOB_S = 3000"},
			changed: func(r *running) bool { return !r.found("one-long-step:one-long-step") },
			breaks:  edit{"extension.yaml", "./check.py", "./gone.py"},
			gone:    func(r *running) bool { return !r.found("one-long-step:one-long-step") },
		},
		{
			name: "robot-framework",
			before: func(r *running) {
				r.gh.upload(t, 1, "robot-results", map[string]string{"output.xml": exampleFiles(t, "robot-framework")["samples/output.xml"]})
			},
			works:   func(r *running) bool { return slices.Equal(r.failing(), []string{"Adds up the total"}) },
			change:  edit{"extension.yaml", "passed: PASS\n      failed: FAIL", "passed: FAIL\n      failed: PASS"},
			changed: func(r *running) bool { return slices.Equal(r.failing(), []string{"Adds a product"}) },
			breaks:  edit{"extension.yaml", "format: xml", "format: excel"},
			gone:    func(r *running) bool { return len(r.failing()) == 0 },
		},
		{
			name:    "google-chat",
			args:    []string{"--sync", "background", "--fast", "1s", "--slow", "1s"},
			act:     fail,
			works:   func(*running) bool { return room.said("/space", "*ci* of o/r ended with failure") >= 1 },
			change:  edit{"message.json", "ended with", "stopped with"},
			changed: func(*running) bool { return room.said("/space", "*ci* of o/r stopped with failure") >= 1 },
			breaks:  edit{"message.json", "{{end}}", "{{en}}"},
			gone:    func(r *running) bool { return len(r.get("/api/alerting")["sinks"].([]any)) == 0 },
		},
		{
			name: "log-search",
			works: func(r *running) bool {
				return strings.HasPrefix(r.linkOf("log-search:run"), "https://logs.example.com/search?q=commit:{sha}")
			},
			change: edit{"extension.yaml", "q=commit:{sha}", "q=run:{run_id}"},
			changed: func(r *running) bool {
				return strings.HasPrefix(r.linkOf("log-search:run"), "https://logs.example.com/search?q=run:{run_id}")
			},
			breaks: edit{"extension.yaml", "https://logs.example.com/search?q=host:{runner}", "javascript:alert(1)//{runner}"},
			gone:   func(r *running) bool { return r.linkOf("log-search:run") == "" },
		},
	} {
		t.Run(x.name, func(t *testing.T) {
			if x.program != "" {
				if _, err := exec.LookPath(x.program); err != nil {
					t.Skipf("no %s here", x.program)
				}
			}
			act := func(r *running) {
				if x.act != nil {
					x.act(r)
				}
			}
			run = 1
			r := startServe(t, "# nothing yet\n", x.args...)
			if x.before != nil {
				x.before(r)
			}
			files := exampleFiles(t, x.name)
			r.install(x.name, files)
			r.until("it is there", func() bool { return r.state(x.name) == "ok" })
			act(r)
			r.until("it works", func() bool { return x.works(r) })
			digest := r.extension(x.name)["digest"]

			files = x.change.of(t, files)
			r.install(x.name, files)
			r.until("the change is read", func() bool { return r.state(x.name) == "ok" && r.extension(x.name)["digest"] != digest })
			act(r)
			r.until("the change is in force", func() bool { return x.changed(r) })

			r.install(x.name, x.breaks.of(t, files))
			r.until("it says that it is broken", func() bool { return r.state(x.name) == "broken" })
			if bad := r.extension(x.name); len(bad["problems"].([]any)) == 0 || bad["running"] == nil || !x.changed(r) {
				t.Fatalf("a broken one does not keep its last good version: %v", bad)
			}

			r.uninstall(x.name)
			r.until("the folder is empty", func() bool { return len(r.get("/api/extensions")["extensions"].([]any)) == 0 })
			r.until("nothing of it stays", func() bool { return x.gone(r) })
			said := room.said("/space", "")
			act(r)
			if n := room.said("/space", ""); n != said {
				t.Fatalf("%d messages after it was taken away", n-said)
			}
		})
	}
}
