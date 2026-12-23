package mcp

import (
	"strconv"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
)

func TestARunThatWasPartlyRunAgainTellsAnAgentWhatThisAttemptRan(t *testing.T) {
	t.Parallel()
	src := github.NewSource(github.NewClient("t", githubtest.Again(t).URL))
	run, err := src.GetRun(t.Context(), githubtest.AgainRepo, githubtest.AgainID, 2)
	if err != nil {
		t.Fatal(err)
	}
	v, err := engine.New(src, nil).View(t.Context(), run)
	if err != nil {
		t.Fatal(err)
	}
	b := newBackend()
	url := "https://github.com/" + githubtest.AgainRepo + "/actions/runs/" + strconv.Itoa(githubtest.AgainID)
	b.views[url] = v
	out, isErr := start(t, b).call(1, "get_run", `{"url":"`+url+`"}`)
	if isErr {
		t.Fatalf("answer = %v", out)
	}
	view := out["run_view"].(map[string]any)
	totals := view["analysis"].(map[string]any)["totals"].(map[string]any)
	if totals["runner_s"] != float64(41) || totals["wall_s"] != float64(72) {
		t.Errorf("totals = %v, want 41 s of machines in 72 s", totals)
	}
	ran, seconds := 0, 0.0
	for _, raw := range view["jobs"].([]any) {
		j := raw.(map[string]any)
		took, _ := j["duration_s"].(float64)
		seconds += took
		if j["kept"] != true {
			ran++
		}
	}
	if ran != 2 || seconds != 41 {
		t.Errorf("%d jobs ran for %v s, want 2 for 41 s", ran, seconds)
	}
}
