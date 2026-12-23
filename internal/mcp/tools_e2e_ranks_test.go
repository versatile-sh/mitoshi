package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func (insightBackend) E2ETests(_ context.Context, f E2ETestFilter) (model.E2ETests, error) {
	row := model.E2ETestStat{
		Repo: "o/r", Framework: "pytest", ID: "0123456789abcdef0123456789abcdef", Spec: injected, Project: injected, TitlePath: []string{injected, strings.Repeat(injected, 100)},
		Runs: 9, Severity: f.Severity, LastRunID: 7, LastAttempt: 1, LastOutcome: model.E2EFailed,
	}
	rep := model.E2ETests{Total: 120, Sort: f.Sort, Tests: slices.Repeat([]model.E2ETestStat{row}, f.Limit)}
	if f.Sort == "flaky" {
		rep.Severity = &model.E2ESeverity{Often: 1, Rarely: 119}
	}
	return rep, nil
}

func (insightBackend) E2ECauses(_ context.Context, _ string, id int64, _ int) (model.E2ECauses, error) {
	if id == 404 {
		return model.E2ECauses{Causes: []model.E2ECause{}}, nil
	}
	name := model.E2ETestName{ID: "0123456789abcdef0123456789abcdef", Spec: injected, Project: injected, TitlePath: []string{injected}}
	cause := model.E2ECause{
		ID: "0123456789abcdef", Framework: "go", Total: 30, Error: model.E2EError{Message: strings.Repeat(injected, 200), Stack: strings.Repeat(injected, 200), File: injected, Line: 12},
		Tests: slices.Repeat([]model.E2ECauseTest{{E2ETestName: name, Outcome: model.E2EFailed, Failure: model.E2EFailureNew, Quarantined: true}}, 20),
	}
	return model.E2ECauses{Total: 60, Causes: slices.Repeat([]model.E2ECause{cause}, 25)}, nil
}

func TestTheRankingOfTestsSaysItsBands(t *testing.T) {
	t.Parallel()
	type answer struct {
		Tests []struct {
			Framework string `json:"framework"`
			Severity  string `json:"severity"`
			LastRunID int64  `json:"last_run_id"`
		} `json:"tests"`
		Total     int                `json:"total"`
		Sort      string             `json:"sort"`
		Truncated bool               `json:"truncated"`
		Severity  *model.E2ESeverity `json:"severity"`
	}
	flaky, _ := callE2E[answer](t, "list_e2e_tests", `{"sort":"flaky","severity":"often","framework":"pytest","limit":2}`)
	if len(flaky.Tests) != 2 || flaky.Total != 120 || !flaky.Truncated || flaky.Severity == nil || flaky.Severity.Rarely != 119 || flaky.Tests[0].Severity != "often" || flaky.Tests[0].Framework != "pytest" || flaky.Tests[0].LastRunID != 7 {
		t.Errorf("%+v", flaky)
	}
	if failing, _ := callE2E[answer](t, "list_e2e_tests", `{}`); len(failing.Tests) != defaultE2ERows || failing.Severity != nil || failing.Sort != "failing" {
		t.Errorf("%+v", failing)
	}
}

func TestTheCausesOfARunAreShortAndUntrusted(t *testing.T) {
	t.Parallel()
	type answer struct {
		Causes []struct {
			Total     int               `json:"tests_total"`
			Line      int               `json:"line"`
			Tests     []json.RawMessage `json:"tests"`
			Untrusted map[string]string `json:"untrusted"`
		} `json:"causes"`
		Total     int  `json:"total"`
		Truncated bool `json:"truncated"`
	}
	got, _ := callE2E[answer](t, "get_e2e_causes", `{"repo":"o/r","run_id":1}`)
	if len(got.Causes) != 25 || got.Total != 60 || !got.Truncated || got.Causes[0].Total != 30 || got.Causes[0].Line != 12 || len(got.Causes[0].Tests) != maxCauseTests || len(got.Causes[0].Untrusted["message"]) > clipMessage+len("…") {
		t.Errorf("%+v", got)
	}
	if none, _ := callE2E[answer](t, "get_e2e_causes", `{"repo":"o/r","run_id":404}`); none.Causes == nil || len(none.Causes) != 0 || none.Truncated {
		t.Errorf("%+v", none)
	}
}

func TestTheFixPromptHasTheFailedTests(t *testing.T) {
	t.Parallel()
	got, _ := callE2E[struct {
		Prompt string `json:"prompt"`
	}](t, "get_fix_prompt", `{"url":"https://github.com/o/r/actions/runs/9"}`)
	if !strings.Contains(got.Prompt, "## Failed tests") {
		t.Errorf("prompt = %s", got.Prompt)
	}
}
