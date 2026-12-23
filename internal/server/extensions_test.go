package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

func (r *running) folder(name string) string {
	return filepath.Join(filepath.Dir(r.file), "extensions", name)
}

func (r *running) install(name string, files map[string]string) {
	r.t.Helper()
	dir := r.folder(name)
	next := filepath.Join(r.home, "next-"+name)
	for file, text := range files {
		path := filepath.Join(next, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			r.t.Fatal(err)
		}
		mode := os.FileMode(0o600)
		if strings.HasPrefix(text, "#!") {
			mode = 0o700
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			r.t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		r.t.Fatal(err)
	}
	r.uninstall(name)
	if err := os.Rename(next, dir); err != nil {
		r.t.Fatal(err)
	}
}

func (r *running) uninstall(name string) {
	r.t.Helper()
	if err := os.RemoveAll(r.folder(name)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *running) extension(name string) map[string]any {
	r.t.Helper()
	list, _ := r.get("/api/extensions")["extensions"].([]any)
	for _, e := range list {
		if e := e.(map[string]any); e["name"] == name {
			return e
		}
	}
	return map[string]any{}
}

func (r *running) state(name string) string {
	s, _ := r.extension(name)["state"].(string)
	return s
}

func manifest(name, version, rest string) string {
	return "schema: mitoshi.extension/1\nname: " + name + "\nversion: " + version + "\ndescription: An extension of a test.\n" + rest
}

const slowJobRule = "rules:\n  - id: SLOW001\n    title: A job above ten seconds\n    severity: high\n    when: { duration_s: \">10\" }\n"

func TestAnExtensionWorksChangesBreaksAndGoesWithoutARestart(t *testing.T) {
	r := startServe(t, "# nothing yet\n")
	v := r.get("/api/extensions")
	if v["dir"] != filepath.Join(filepath.Dir(r.file), "extensions") || v["exists"] != false || v["enabled"] != true || v["programs"] != true || len(v["templates"].([]any)) == 0 {
		t.Fatalf("an empty folder: %v", v)
	}

	r.install("slow", map[string]string{"extension.yaml": manifest("slow", "1.0.0", slowJobRule)})
	r.until("the rule finds the slow job", func() bool { return r.found("slow:SLOW001") })
	first := r.extension("slow")
	if first["state"] != "ok" || first["version"] != "1.0.0" || first["did"].(map[string]any)["findings"] == float64(0) {
		t.Fatalf("extension = %v", first)
	}

	r.install("slow", map[string]string{"extension.yaml": manifest("slow", "1.1.0", strings.ReplaceAll(slowJobRule, "SLOW001", "SLOW002"))})
	r.until("the changed rule works", func() bool { return r.found("slow:SLOW002") })
	if r.found("slow:SLOW001") || r.extension("slow")["digest"] == first["digest"] {
		t.Fatal("the version before is still there")
	}

	r.install("slow", map[string]string{"extension.yaml": manifest("slow", "1.2.0", strings.Replace(slowJobRule, ">10", "above ten", 1))})
	r.until("the page names what is wrong", func() bool { return r.state("slow") == "broken" })
	bad := r.extension("slow")
	problem := bad["problems"].([]any)[0].(map[string]any)
	if problem["file"] != "extension.yaml" || problem["line"] != float64(6) || bad["running"].(map[string]any)["version"] != "1.1.0" {
		t.Fatalf("problem = %v, running = %v", problem, bad["running"])
	}
	if !r.found("slow:SLOW002") {
		t.Fatal("the last good version does not work any more")
	}

	r.uninstall("slow")
	r.until("the folder is empty", func() bool { return len(r.get("/api/extensions")["extensions"].([]any)) == 0 })
	if r.found("slow:SLOW002") {
		t.Fatal("a finding stayed behind")
	}
	if log := r.err.String(); !strings.Contains(log, "was broken") || !strings.Contains(log, "extension.yaml:6") {
		t.Errorf("the log does not say what broke:\n%s", log)
	}
}

func TestTheListOfExtensionsWaitsForAChangeThatIsBeingApplied(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "actions.yaml")
	if err := os.WriteFile(file, []byte("# nothing yet\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	act, err := loadActions(t.Context(), file, ".", extensionsPlace{team: true, store: settings.NewMemory(time.Now)}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(act.close)
	inForce := make(chan struct{}, 1)
	if err := act.configure(&engine.Engine{OnReconfigure: func() {
		inForce <- struct{}{}
		time.Sleep(60 * time.Millisecond)
	}}); err != nil {
		t.Fatal(err)
	}
	hooks, dir := act.extensionHooks(nil), filepath.Join(filepath.Dir(file), "extensions", "slow")
	for _, step := range []struct {
		what   string
		change func()
		listed int
	}{
		{"its rule works", func() {
			writeExtension(t, dir, map[string]string{"extension.yaml": manifest("slow", "1.0.0", slowJobRule)})
		}, 1},
		{"its rule is gone", func() { _ = os.RemoveAll(dir) }, 0},
	} {
		step.change()
		done := make(chan error, 1)
		go func() { done <- act.look(false) }()
		<-inForce
		if got, rules := len(hooks.View().List), len(hooks.Current().Extra.Detectors); got != step.listed || rules != step.listed {
			t.Errorf("%s, and the list holds %d extensions with %d rules, want %d", step.what, got, rules, step.listed)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnExtensionIsSwitchedOffAndOn(t *testing.T) {
	r := startServe(t, "# nothing yet\n")
	r.install("slow", map[string]string{"extension.yaml": manifest("slow", "1.0.0", slowJobRule)})
	r.until("the rule finds the slow job", func() bool { return r.found("slow:SLOW001") && r.state("slow") == "ok" })
	if code, doc := r.ask(http.MethodPatch, "/api/extensions/slow", `{"enabled":false}`); code != http.StatusOK || r.state("slow") != "off" || r.found("slow:SLOW001") {
		t.Fatalf("%d %v", code, doc)
	}
	if raw, err := os.ReadFile(filepath.Join(r.home, "state", "mitoshi", switchesFile)); err != nil || !strings.Contains(string(raw), "slow") {
		t.Fatalf("the switch is not kept: %s %v", raw, err)
	}
	if code, doc := r.ask(http.MethodPost, "/api/extensions/reload", `{}`); code != http.StatusOK || r.state("slow") != "off" {
		t.Fatalf("read again: %d %v", code, doc)
	}
	if code, _ := r.ask(http.MethodPatch, "/api/extensions/slow", `{"enabled":true}`); code != http.StatusOK || r.state("slow") != "ok" || !r.found("slow:SLOW001") {
		t.Fatalf("switched on: %d, %s", code, r.state("slow"))
	}
	for path, want := range map[string]int{"/api/extensions/other": http.StatusNotFound, "/api/extensions/slow": http.StatusUnprocessableEntity} {
		if code, _ := r.ask(http.MethodPatch, path, `{}`); code != want {
			t.Errorf("%s: %d, want %d", path, code, want)
		}
	}
}

func TestTheConfigurationSaysWhatAnExtensionMayDo(t *testing.T) {
	r := startServe(t, "extensions: { programs: false }\n")
	r.install("prog", map[string]string{
		"extension.yaml": manifest("prog", "1.0.0", "detectors:\n  - id: one\n    exec: ./find.sh\n"),
		"find.sh":        "#!/bin/sh\ncat >/dev/null\necho '{\"title\":\"found\",\"target\":\"build\",\"severity\":\"low\"}'\n",
	})
	r.until("it is refused", func() bool { return r.state("prog") == "refused" })
	r.save(r.file, "extensions: { programs: true }\n")
	r.until("it works", func() bool { return r.found("prog:one") })
	digest, _ := r.extension("prog")["digest"].(string)
	r.save(r.file, "extensions: { pinned_only: true, pins: { prog: \"sha256:"+strings.Repeat("0", 64)+"\" } }\n")
	r.until("another digest is refused", func() bool { return r.state("prog") == "refused" && !r.found("prog:one") })
	r.save(r.file, "extensions: { pinned_only: true, pins: { prog: \""+digest+"\" } }\n")
	r.until("its digest is allowed", func() bool { return r.found("prog:one") && r.extension("prog")["pinned"] == true })
	r.save(r.file, "extensions: { enabled: false }\n")
	r.until("no extension is read", func() bool { return r.get("/api/extensions")["enabled"] == false && !r.found("prog:one") })
}

func TestPanelsAndLinksOfAnExtensionReachThePages(t *testing.T) {
	r := startServe(t, "# nothing yet\n")
	if _, ok := r.get("/api/config")["extensions"]; ok {
		t.Fatal("extensions before there is one")
	}
	r.install("extra", map[string]string{"extension.yaml": manifest("extra", "1.0.0", `panels:
  - id: failed
    title: Failed runs
    on: [home, repository]
    query: { from: runs, measure: failures, by: workflow }
    chart: rank
  - id: jobs
    title: Jobs of the run
    on: [run]
    query: { from: jobs, measure: duration_max, by: job }
    chart: rank
links:
  - id: logs
    title: Logs
    on: [run]
    url: https://logs.example.com/?q={run_id}
`)})
	r.until("the pages know it", func() bool { return r.get("/api/config")["extensions"] != nil })
	x := r.get("/api/config")["extensions"].(map[string]any)
	if got := rowsOf(x["panels"], "id"); !slices.Equal(got, []string{"extra:failed", "extra:jobs"}) || !slices.Equal(rowsOf(x["links"], "url"), []string{"https://logs.example.com/?q={run_id}"}) {
		t.Fatalf("extensions = %v", x)
	}
	r.until("the runs are read", func() bool { return r.get("/api/panel?panel=extra:failed")["counted"] == float64(1) })
	for _, path := range []string{"/api/panel?panel=extra:failed", "/api/panel?panel=extra:failed&repo=o/r"} {
		if got := r.get(path); !slices.Equal(rowsOf(got["cols"], ""), []string{"ci"}) && !slices.Equal(rowsOf(got["rows"], ""), []string{"ci"}) || got["counted"] != float64(1) {
			t.Errorf("%s = %v", path, got)
		}
	}
	if got := r.get("/api/panel?panel=extra:jobs&repo=o/r&id=1&attempt=1"); got["counted"] != float64(2) || got["unit"] != "seconds" {
		t.Errorf("a run: %v", got)
	}
	for path, want := range map[string]int{
		"/api/panel?panel=extra:jobs": http.StatusNotFound, "/api/panel?panel=other:x": http.StatusNotFound, "/api/panel?panel=extra:failed&repo=x/y": http.StatusNotFound,
		"/api/panel?panel=extra:failed&zone_min=x": http.StatusBadRequest,
	} {
		if code, _ := r.ask(http.MethodGet, path, ""); code != want {
			t.Errorf("%s: %d, want %d", path, code, want)
		}
	}
}

func TestASinkOfAnExtensionHearsOfAFailedRun(t *testing.T) {
	got := make(chan string, 10)
	receiver := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got <- string(raw)
	}))
	t.Cleanup(receiver.Close)
	t.Setenv("MITOSHI_EXT_CHAT_URL", receiver.URL)
	r := startServe(t, "# nothing yet\n", "--sync", "background", "--fast", "1s", "--slow", "1s")
	r.install("chat", map[string]string{
		"extension.yaml": manifest("chat", "1.0.0", "sinks:\n  - id: room\n    url_env: MITOSHI_EXT_CHAT_URL\n    on: [failure]\n    body: '{\"text\":\"{{.run.workflow}} {{.run.conclusion}}\"}'\n"),
	})
	r.until("the sink is there", func() bool { return r.state("chat") == "ok" })
	r.finish(2, "failure")
	select {
	case body := <-got:
		if body != `{"text":"ci failure"}` {
			t.Fatalf("body = %s", body)
		}
	case <-time.After(15 * time.Second):
		t.Fatalf("no message: %s", r.err.String())
	}
	r.until("the page says what it did", func() bool { return r.extension("chat")["did"].(map[string]any)["messages"] == float64(1) })
}

func (r *running) failing() []string {
	r.t.Helper()
	return rowsOf(r.get("/api/tests?repo=o/r")["failing"], "name")
}

func (r *running) brokenIn(run string) (tests, messages []string) {
	r.t.Helper()
	code, doc := r.ask(http.MethodGet, "/api/run/e2e"+run, "")
	if code == http.StatusServiceUnavailable {
		return []string{"still reading"}, nil
	}
	tools, _ := doc["runs"].([]any)
	for _, tool := range tools {
		list, _ := tool.(map[string]any)["tests"].([]any)
		for _, x := range list {
			if test := x.(map[string]any); test["outcome"] == "failed" {
				tests = append(tests, tool.(map[string]any)["framework"].(string)+": "+rowsOf(test["title_path"], "")[0])
				attempts := r.get("/api/run/e2e/test" + run + "&test=" + test["id"].(string))["attempts"].([]any)
				messages = append(messages, rowsOf(attempts[0].(map[string]any)["errors"], "message")...)
			}
		}
	}
	return tests, messages
}

func TestATestReaderOfAnExtensionReadsTheReportsOfARun(t *testing.T) {
	const run = "?repo=o/r&id=1&attempt=1"
	r := startServe(t, "# nothing yet\n")
	r.gh.upload(t, 1, "our-own", map[string]string{"cart.rows.json": `[{"title":"adds up the total","ok":false,"why":"want 3, got 4"},{"title":"adds a product","ok":true}]`})
	r.until("the runs are read", func() bool {
		return r.get("/api/tests?repo=o/r")["coverage"].(map[string]any)["runs_considered"] == float64(1)
	})
	if got := r.failing(); len(got) != 0 {
		t.Fatalf("failing tests before anything reads them: %v", got)
	}
	broken := func(what string, want ...string) {
		t.Helper()
		r.until(what, func() bool {
			tests, _ := r.brokenIn(run)
			return slices.Equal(tests, want)
		})
	}
	broken("the run has no test yet")
	reader := "readers:\n  - id: rows\n    files: [\"*.rows.json\"]\n    artifacts: [\"our-own\"]\n    format: json\n    fields: { name: title, message: why }\n    status: { from: ok, passed: [\"true\"], failed: [\"false\"] }\n"
	r.install("rows", map[string]string{"extension.yaml": manifest("rows", "1.0.0", reader)})
	r.until("the failed test is there", func() bool { return slices.Equal(r.failing(), []string{"adds up the total"}) })
	broken("the run has the failed test", "rows: adds up the total")
	if _, messages := r.brokenIn(run); !slices.Equal(messages, []string{"want 3, got 4"}) {
		t.Errorf("messages = %v", messages)
	}
	if got := rowsOf(r.get("/api/e2e?repo=o/r&framework=rows")["runs"], "framework"); !slices.Equal(got, []string{"rows"}) {
		t.Errorf("the history has %v", got)
	}
	r.install("rows", map[string]string{"extension.yaml": manifest("rows", "1.1.0", strings.Replace(reader, `passed: ["true"], failed: ["false"]`, `passed: ["false"], failed: ["true"]`, 1))})
	r.until("the changed reader reads it again", func() bool { return slices.Equal(r.failing(), []string{"adds a product"}) })
	broken("the run is read with the changed reader", "rows: adds a product")
	r.uninstall("rows")
	r.until("no result stays behind", func() bool { return len(r.failing()) == 0 })
	broken("no result stays in the run")
	if got := rowsOf(r.get("/api/e2e?repo=o/r")["runs"], "framework"); len(got) != 0 {
		t.Errorf("results stay in the history: %v", got)
	}
}
