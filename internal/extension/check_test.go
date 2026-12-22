package extension

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryTemplatePassesItsCheck(t *testing.T) {
	t.Parallel()
	if os.Getenv("MITOSHI_SKIP_PYTHON") != "" {
		t.Skip("MITOSHI_SKIP_PYTHON is set")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatalf("this test runs the templates that are programs: install python3 or set MITOSHI_SKIP_PYTHON=1: %v", err)
	}
	want := map[string]string{
		"detector": "my-tool:INSTALL001", "detector-program": "98% of the job test", "test-reader": "expected 12, got 11", "test-reader-program": "keeps the cart of a guest",
		"sink": "CI of acme/shop: failure on main", "panel": "Slowest workflows", "prices": "build-16-cores", "link": "q=acme%2Fshop%2041877",
	}
	list := Templates()
	if len(list) != len(want) {
		t.Fatalf("%d templates, want %d", len(list), len(want))
	}
	for _, tmpl := range list {
		kind := tmpl.Kind
		if tmpl.Program {
			kind += programKind
		}
		made, err := TemplateOf(tmpl.Kind, "my-tool", tmpl.Program)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		home, err := made.Write(filepath.Join(dir, "extensions"), "my-tool")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := made.Write(filepath.Join(dir, "extensions"), "my-tool"); err == nil || !strings.Contains(err.Error(), "is there already") {
			t.Errorf("%s was written over: %v", kind, err)
		}
		r := Check(context.Background(), home, CheckOptions{Run: true, Getenv: os.Getenv})
		text, _ := json.Marshal(r)
		if len(r.Problems) > 0 || !strings.Contains(string(text), want[kind]) || strings.Contains(string(text), "my-extension") {
			t.Errorf("%s: %s, want %q in it", kind, text, want[kind])
		}
	}
}

func TestATemplateThatIsNotThere(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind, name, want string
		program          bool
	}{{"theme", "x", "must be one of detector, test-reader", false}, {"sink", "X", "the name", false}, {"link", "x", "brings no program", true}} {
		if _, err := TemplateOf(tc.kind, tc.name, tc.program); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestACheckNamesTheProblemsAndSendsNoSecret(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	drop(t, dir, "chat", map[string]string{"extension.yaml": chat})
	r := Check(context.Background(), filepath.Join(dir, "chat"), CheckOptions{Run: true, Getenv: func(k string) string { return map[string]string{"MITOSHI_EXT_ROOM": "https://chat.test/T0PSECRET"}[k] }})
	text, _ := json.Marshal(r)
	if len(r.Problems) != 0 || len(r.Messages) != 2 || strings.Contains(string(text), "T0PSECRET") || r.Messages[0].Headers[0] != "Authorization: Bearer (the value in token)" {
		t.Errorf("report = %s", text)
	}
	drop(t, dir, "chat", map[string]string{"extension.yaml": strings.Replace(chat, "plain .run.title", "shout .run.title", 1)})
	if r := Check(context.Background(), filepath.Join(dir, "chat"), CheckOptions{Run: true}); len(r.Problems) != 1 || !strings.Contains(r.Problems[0].Error(), "extension.yaml:9: sink room: function \"shout\" not defined") {
		t.Errorf("problems = %+v", r.Problems)
	}
	if r := Check(context.Background(), filepath.Join(dir, "nothing"), CheckOptions{}); len(r.Problems) != 1 {
		t.Errorf("a folder that is not there: %+v", r)
	}
	drop(t, dir, "slow-pull", map[string]string{"extension.yaml": slowPull})
	list, err := List(context.Background(), dir, CheckOptions{})
	if err != nil || len(list) != 2 || list[0].Name != "chat" || len(list[1].Findings) != 0 || !strings.HasPrefix(list[1].Digest, "sha256:") {
		t.Errorf("list = %+v, %v", list, err)
	}
}

func TestACheckReadsTheReportItIsGiven(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	made, err := TemplateOf(KindReader, "probe", false)
	if err != nil {
		t.Fatal(err)
	}
	home, err := made.Write(dir, "probe")
	if err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "mine.json")
	if err := os.WriteFile(report, []byte(`{"suites": [{"name": "s", "tests": [{"title": "a", "outcome": "purple"}, {"title": "b", "outcome": "ok"}]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Check(context.Background(), home, CheckOptions{Run: true, Report: report})
	if len(r.Results) != 1 || len(r.Results[0].Cases) != 1 || len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "purple") {
		t.Errorf("report = %+v", r)
	}
	if r := Check(context.Background(), home, CheckOptions{Run: true, Report: filepath.Join(dir, "none.json")}); len(r.Problems) != 1 {
		t.Errorf("a report that is not there: %+v", r.Problems)
	}
}
