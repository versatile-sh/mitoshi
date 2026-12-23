package mcp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
)

func startGitHub(t *testing.T, dir string) *client {
	t.Helper()
	t.Setenv("MITOSHI_TOKEN", "test-token")
	return start(t, &githubBackend{apiURL: githubtest.Serve(t).URL, dir: dir})
}

func TestStdioSaysWhyARunFailed(t *testing.T) {
	c := startGitHub(t, t.TempDir())
	tools := NewCore(&githubBackend{}, "test").Tools()
	if !slices.ContainsFunc(tools, func(d ToolDef) bool { return d.Name == "get_diagnosis" }) {
		t.Fatal("the stdio server does not offer get_diagnosis")
	}
	args := `{"url":"` + githubtest.RunURL + `"}`
	for name, wants := range map[string][]string{
		"get_diagnosis":  {githubtest.FailedFor, githubtest.LogLine, `"line":12`, `"job":"unit"`, `"step":"Run the tests"`, `"conclusion":"failure"`, "/actions/runs/71/job/710"},
		"get_fix_prompt": {githubtest.FailedFor, githubtest.LogLine, githubtest.StepName},
	} {
		out, isErr := c.call(1, name, args)
		raw, _ := json.Marshal(out)
		if isErr {
			t.Fatalf("%s: %s", name, raw)
		}
		for _, want := range wants {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s does not say %q: %s", name, want, raw)
			}
		}
	}
}

func TestStdioDiagnosisOfAPassedRunIsEmpty(t *testing.T) {
	c := startGitHub(t, t.TempDir())
	out, isErr := c.call(1, "get_diagnosis", `{"url":"https://github.com/o/calc/actions/runs/70"}`)
	if fs, ok := out["failures"].([]any); isErr || !ok || len(fs) != 0 {
		t.Fatalf("answer = %v", out)
	}
}
