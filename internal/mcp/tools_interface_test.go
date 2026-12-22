package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func aControl(state string, tests int) model.UIControlRow {
	return model.UIControlRow{
		ID: "0123456789abcdef", View: "/" + injected, Role: "button", Name: strings.Repeat(injected, 40), To: injected, TestID: injected, Selector: injected, In: injected, Count: 1, Tests: tests, State: state,
	}
}

func manyViews() []model.UIViewRow {
	views := []model.UIViewRow{{View: "/most", UICount: model.UICount{Controls: 90, Used: 1}}}
	for range 300 {
		views = append(views, model.UIViewRow{View: "/" + injected, UICount: model.UICount{Controls: 9, Used: 8}})
	}
	return views
}

func (insightBackend) InterfaceRun(_ context.Context, repo string, id int64, _ int) (model.UIRunCoverage, error) {
	if id == 404 {
		return model.UIRunCoverage{Repo: repo, RunID: id}, nil
	}
	return model.UIRunCoverage{
		Repo: repo, RunID: id, RunAttempt: 1, Tests: 3, Total: &model.UICount{Controls: 400, Used: 100}, Change: &model.UIChange{New: 2, Untested: 1}, Views: manyViews(), Gaps: []string{model.UIGapFailed},
		Controls: slices.Concat([]model.UIControlRow{aControl(model.UINew, 0)}, slices.Repeat([]model.UIControlRow{aControl(model.UIKnown, 0)}, 200), []model.UIControlRow{aControl(model.UINew, 2)}),
		Unopened: slices.Repeat([]model.UIUnopened{{View: "/" + injected, From: slices.Repeat([]string{injected}, 20)}}, 80),
		Notes:    []model.CoverageNote{{Reason: model.SkipExpired, Artifact: injected}},
	}, nil
}

func (insightBackend) InterfaceView(_ context.Context, _ string, _ int64, _ int, view string) (model.UIViewMap, error) {
	tests := slices.Repeat([]model.UITest{{ID: "0123456789abcdef0123456789abcdef", Spec: injected, TitlePath: []string{injected, injected}}}, 9)
	return model.UIViewMap{
		View: view, Row: model.UIViewRow{View: view, UICount: model.UICount{Controls: 2, Used: 1}}, Tests: tests, Opened: []int{0, 1},
		Controls: []model.UIMapControl{{UIControlRow: aControl(model.UIKnown, 9), UsedBy: []int{0, 1, 2, 3, 4, 5, 6, 7, 8}}, {UIControlRow: aControl(model.UINew, 0)}},
	}, nil
}

func (insightBackend) InterfacePull(_ context.Context, repo string, number int) (model.UIPull, error) {
	return model.UIPull{Repo: repo, Number: number, SHA: "abc", Runs: []model.UIPullRun{{RunID: 5, RunAttempt: 1, Workflow: injected, Change: &model.UIChange{New: 3, Untested: 2}, Access: &model.A11yChange{New: 1}}}}, nil
}

func aProblem(state string, review bool) model.A11yProblemRow {
	return model.A11yProblemRow{
		Rule: injected, Tool: "axe", Severity: model.A11ySerious, Role: "button", Name: injected, Selector: injected, Message: strings.Repeat(injected, 40), Count: 1, Review: review, State: state,
		Places: slices.Repeat([]model.A11yPlace{{View: "/" + injected}}, 40),
	}
}

func (insightBackend) InterfaceAccess(_ context.Context, repo string, id int64, _ int) (model.A11yRun, error) {
	rule := model.A11yRuleCount{ID: injected, Tool: "axe", Title: injected, Severity: model.A11ySerious, WCAG: []model.WCAGCriterion{{Number: "4.1.2", Name: "Name, Role, Value", Level: "A"}}, HelpURL: "https://dequeuniversity.com/rules/axe/4.14/button-name"}
	return model.A11yRun{
		Repo: repo, RunID: id, RunAttempt: 1, Total: map[string]int{model.A11ySerious: 61}, Review: 1, Rules: []model.A11yRuleCount{rule}, Change: &model.A11yChange{New: 1, Known: 60, Fixed: 1},
		Problems: slices.Concat([]model.A11yProblemRow{aProblem(model.UINew, false)}, slices.Repeat([]model.A11yProblemRow{aProblem(model.UIKnown, false)}, 60), []model.A11yProblemRow{aProblem(model.UIKnown, true)}),
		Fixed:    []model.A11yProblemRow{aProblem("", false)}, CanReadDetail: true,
	}, nil
}

func (insightBackend) InterfaceFleet(_ context.Context, f InterfaceFilter) (model.UIFleet, error) {
	latest := model.UIRunSummary{RunID: 9, RunAttempt: 1, Branch: injected, Total: &model.UICount{Controls: 9, Used: 3}, Problems: map[string]int{model.A11ySerious: 2}}
	return model.UIFleet{
		Repos: slices.Repeat([]model.UIFleetRepo{{Repo: "o/r", Workflow: injected, Runs: 3, Latest: &latest}}, 80),
		Views: slices.Repeat([]model.UIViewStat{{Repo: "o/r", Workflow: injected, UIViewCount: model.UIViewCount{View: injected, UICount: model.UICount{Controls: 9}}}}, 80),
		Rules: slices.Repeat([]model.A11yRuleStat{{Repo: "o/r", Workflow: injected, Runs: 2, Checked: 3, A11yRuleCount: model.A11yRuleCount{ID: injected, Title: injected}}}, 80),
	}, nil
}

type interfaceAnswer struct {
	Share    *float64 `json:"share"`
	Views    []viewRow
	Controls []controlRow
	Problems []accessRow
	Runs     []interfaceChange
	Repos    []interfaceRepoRow
	Rules    []interfaceStatRow `json:"returning_rules"`
	Matched  int
	Total    any `json:"total"`

	Truncated     bool
	ViewsTotal    int `json:"views_total"`
	UnopenedTotal int `json:"unopened_total"`
}

func TestInterfaceCoverageListsWhatNoTestUsed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		args          string
		rows, matched int
		truncated     bool
	}{
		{`{"repo":"o/r","run_id":1,"limit":5}`, 5, 201, true},
		{`{"repo":"o/r","run_id":1,"show":"new"}`, 2, 2, false},
		{`{"repo":"o/r","run_id":1,"show":"used"}`, 1, 1, false},
		{`{"repo":"o/r","run_id":1,"show":"lost"}`, 0, 0, false},
		{`{"repo":"o/r","run_id":1,"show":"all","limit":50}`, 50, 202, true},
		{`{"repo":"o/r","run_id":1,"view":"/a"}`, 2, 2, false},
		{`{"repo":"o/r","run_id":1,"view":"/a","show":"untested"}`, 1, 1, false},
	} {
		got, text := callE2E[interfaceAnswer](t, "get_interface_coverage", c.args)
		if len(got.Controls) != c.rows || got.Matched != c.matched || got.Truncated != c.truncated {
			t.Errorf("%s: %d rows of %d, truncated %v", c.args, len(got.Controls), got.Matched, got.Truncated)
		}
		var doc any
		if json.Unmarshal([]byte(text), &doc) != nil || leaks(doc, false) {
			t.Errorf("%s: CI text outside an untrusted key", c.args)
		}
	}
	run, _ := callE2E[interfaceAnswer](t, "get_interface_coverage", `{"repo":"o/r","run_id":1,"limit":2}`)
	if run.Share == nil || *run.Share != 0.25 || len(run.Views) != 2 || run.Views[0].Untrusted["view"] != "/most" || run.ViewsTotal != 301 || run.UnopenedTotal != 80 {
		t.Errorf("run = %+v", run)
	}
}

func TestInterfaceCoverageNamesTheTestsOfAControl(t *testing.T) {
	t.Parallel()
	got, _ := callE2E[interfaceAnswer](t, "get_interface_coverage", `{"repo":"o/r","run_id":1,"view":"/a"}`)
	if first := got.Controls[0]; len(first.UsedBy) != maxInterfaceTests || first.Tests != 9 || !first.Used || first.Untrusted["used_by"] == "" {
		t.Errorf("control = %+v", first)
	}
	pull, _ := callE2E[interfaceAnswer](t, "get_interface_coverage", `{"repo":"o/r","number":7}`)
	if len(pull.Runs) != 1 || pull.Runs[0].Change.Untested != 2 || pull.Runs[0].Access.New != 1 || pull.Runs[0].Untrusted["workflow"] == "" {
		t.Errorf("pull request = %+v", pull.Runs)
	}
}

func TestInterfaceToolsSayWhenThereIsNothing(t *testing.T) {
	t.Parallel()
	c := NewCore(insightBackend{newBackend()}, "test")
	for _, args := range []string{`{"repo":"o/r","run_id":404}`, `{"repo":"o/r"}`, `{"repo":"o/r","run_id":1,"show":"nope"}`, `{"run_id":1}`} {
		if res, _ := c.Call(context.Background(), "get_interface_coverage", json.RawMessage(args)); !res.IsError {
			t.Errorf("%s accepted", args)
		}
	}
}

func TestAccessibilityProblemsLeaveOutThoseToReview(t *testing.T) {
	t.Parallel()
	for args, matched := range map[string]int{
		`{"repo":"o/r","run_id":1}`:                       61,
		`{"repo":"o/r","run_id":1,"show":"new"}`:          1,
		`{"repo":"o/r","run_id":1,"show":"known"}`:        60,
		`{"repo":"o/r","run_id":1,"show":"fixed"}`:        1,
		`{"repo":"o/r","run_id":1,"show":"review"}`:       1,
		`{"repo":"o/r","run_id":1,"rule":"button-name"}`:  0,
		`{"repo":"o/r","run_id":1,"view":"/not/checked"}`: 0,
	} {
		got, _ := callE2E[interfaceAnswer](t, "get_accessibility_problems", args)
		if got.Matched != matched {
			t.Errorf("%s: %d problems, want %d", args, got.Matched, matched)
		}
	}
	got, _ := callE2E[interfaceAnswer](t, "get_accessibility_problems", `{"repo":"o/r","run_id":1,"show":"new"}`)
	if p := got.Problems[0]; p.Views != 40 || p.Severity != model.A11ySerious || !slices.Equal(p.WCAG, []string{"4.1.2 Name, Role, Value (A)"}) || p.Untrusted["help_url"] == "" {
		t.Errorf("problem = %+v", p)
	}
}

func TestInterfaceOverTimeIsCapped(t *testing.T) {
	t.Parallel()
	got, _ := callE2E[interfaceAnswer](t, "list_interface_coverage", `{"limit":3}`)
	if len(got.Repos) != 3 || len(got.Rules) != 3 || got.Rules[0].Checked != 3 || got.Repos[0].Problems[model.A11ySerious] != 2 {
		t.Errorf("fleet = %+v", got)
	}
}
