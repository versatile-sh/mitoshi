package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func injectedTest(o model.E2EOutcome) model.E2ETest {
	return model.E2ETest{ID: "a", Spec: injected, Project: injected, TitlePath: []string{injected, strings.Repeat(injected, 50)}, Outcome: o}
}

func (insightBackend) E2ERuns(context.Context, string, string, string, string, int) (model.E2EFleet, error) {
	return model.E2EFleet{RunCount: 1, Runs: []model.E2ERunSummary{{Repo: "o/r", RunID: 1, Workflow: injected, Branch: injected, Projects: []string{injected}, Version: injected}}}, nil
}

func (insightBackend) E2ERun(context.Context, string, int64, int) (model.E2ERunReport, error) {
	run := model.E2ERun{Framework: "playwright", Version: injected, FailureGroups: []model.E2EFailureGroup{{ID: "g", Message: injected}}, Tests: []model.E2ETest{injectedTest(model.E2EPassed)}}
	for range 60 {
		run.Tests = append(run.Tests, injectedTest(model.E2EFailed))
	}
	return model.E2ERunReport{Repo: "o/r", RunID: 1, Runs: []model.E2ERun{run}, Coverage: []model.CoverageNote{{Reason: "expired", Artifact: injected}}}, nil
}

func (insightBackend) E2ETest(context.Context, string, int64, int, string) (model.E2ETestDetail, error) {
	at := model.E2EAttempt{Status: "failed", Errors: []model.E2EError{{Message: strings.Repeat(injected, 500), Stack: strings.Repeat(injected, 500), File: injected}}, Media: []model.E2EMedia{{Kind: "image", Name: injected}}}
	for i := range 200 {
		at.Steps = append(at.Steps, model.E2EStep{Title: strings.Repeat(injected, 9), Failed: i == 150, Error: injected})
	}
	d := model.E2ETestDetail{Framework: "playwright", Test: injectedTest(model.E2EFailed)}
	for range 20 {
		d.Attempts = append(d.Attempts, at)
	}
	return d, nil
}

func (insightBackend) E2EHistory(context.Context, string, string) (model.E2EHistory, error) {
	stat := model.E2ETestStat{ID: "a", Spec: injected, Project: injected, TitlePath: []string{injected}, Runs: 3}
	res := model.E2EResult{RunID: 1, Workflow: injected, Branch: injected, Outcome: model.E2EFailed}
	return model.E2EHistory{Repo: "o/r", Test: stat, Projects: []model.E2ETestStat{stat}, Results: []model.E2EResult{res}, FirstFailing: &res}, nil
}

func TestE2ERunListsWhatNeedsAttention(t *testing.T) {
	t.Parallel()
	c := NewCore(insightBackend{newBackend()}, "test")
	res, _ := c.Call(context.Background(), "get_e2e_run", json.RawMessage(`{"repo":"o/r","run_id":1,"limit":5}`))
	var out struct {
		Runs []struct {
			Tests     []json.RawMessage `json:"tests"`
			Matched   int               `json:"matched"`
			Truncated bool              `json:"truncated"`
			Totals    map[string]any    `json:"totals"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), &out); err != nil {
		t.Fatal(err)
	}
	r := out.Runs[0]
	if len(r.Tests) != 5 || r.Matched != 60 || !r.Truncated {
		t.Errorf("run = %d of %d, %v", len(r.Tests), r.Matched, r.Truncated)
	}
	if v, ok := r.Totals["flaky"]; !ok || v != nil {
		t.Errorf("an unknown flaky count must stay null: %v", r.Totals)
	}
}

func TestE2ERunsSayHowManyTestsAnAttemptKept(t *testing.T) {
	t.Parallel()
	rows := e2eRunRows([]model.E2ERunSummary{{RunAttempt: 2, Totals: model.E2ETotals{Tests: 2}, Carried: 3}, {RunAttempt: 1}})
	raw, err := json.Marshal(rows)
	if err != nil || rows[0].Carried != 3 || rows[0].Totals.Tests != 2 || strings.Count(string(raw), `"carried"`) != 1 {
		t.Errorf("rows = %s, %v", raw, err)
	}
}

func TestE2ERunNamesTheSpecsThatNeverStarted(t *testing.T) {
	t.Parallel()
	specs := []model.E2ESpec{{Path: "ran.cy.js"}}
	for range 4 {
		specs = append(specs, model.E2ESpec{Path: "never.cy.js", Project: "electron", Shards: []int{2}, NotRunReason: "stopped after 2 failed specs, as max-failures says"})
	}
	rows, total := neverStarted(specs, 3)
	if total != 4 || len(rows) != 3 || rows[0].Shards[0] != 2 || rows[0].Untrusted["spec"] != "never.cy.js" || !strings.HasPrefix(rows[0].Untrusted["reason"], "stopped after") {
		t.Errorf("rows = %+v of %d", rows, total)
	}
}

type rerunBackend struct{ insightBackend }

func (rerunBackend) E2ERun(context.Context, string, int64, int) (model.E2ERunReport, error) {
	kept, both := injectedTest(model.E2EFailed), injectedTest(model.E2EFailed)
	kept.FromAttempt, both.Ran = 1, &model.E2ERan{Outcome: model.E2EPassed}
	rerun := model.E2ERun{
		Framework: "cypress", Totals: model.E2ETotals{Tests: 3}, Ran: &model.E2ETotals{Tests: 2}, Tests: []model.E2ETest{kept, both},
		Carried: []model.E2ECarried{{FromAttempt: 1, Shards: []int{1}, Specs: 1, Tests: 1}},
		Specs:   []model.E2ESpec{{Path: "never.cy.js", FromAttempt: 1, NotRunReason: "stopped"}},
	}
	return model.E2ERunReport{RunAttempt: 2, Runs: []model.E2ERun{rerun, {Framework: "playwright", Tests: []model.E2ETest{injectedTest(model.E2EFailed)}}}}, nil
}

func (rerunBackend) E2ETest(context.Context, string, int64, int, string) (model.E2ETestDetail, error) {
	return model.E2ETestDetail{Test: injectedTest(model.E2EFailed), Attempts: []model.E2EAttempt{{FromAttempt: 1}, {}}}, nil
}

func TestE2EToolsTellWhatIsFromAnEarlierAttempt(t *testing.T) {
	t.Parallel()
	type row struct {
		FromAttempt int           `json:"from_attempt"`
		Ran         *model.E2ERan `json:"ran"`
	}
	var run struct {
		Runs []struct {
			Carried []model.E2ECarried `json:"carried"`
			Ran     *model.E2ETotals   `json:"ran"`
			Tests   []row              `json:"tests"`
			Never   []row              `json:"never_started"`
		} `json:"runs"`
	}
	var one struct {
		Attempts []row `json:"attempts"`
	}
	c := NewCore(rerunBackend{insightBackend{newBackend()}}, "test")
	for args, out := range map[[2]string]any{
		{"get_e2e_run", `{"repo":"o/r","run_id":1}`}:                                            &run,
		{"get_e2e_test", `{"repo":"o/r","run_id":1,"test":"0123456789abcdef0123456789abcdef"}`}: &one,
	} {
		res, _ := c.Call(context.Background(), args[0], json.RawMessage(args[1]))
		if err := json.Unmarshal([]byte(res.Content[0].Text), out); err != nil {
			t.Fatal(args[0], err)
		}
	}
	rerun, first := run.Runs[0], run.Runs[1]
	if len(rerun.Carried) != 1 || rerun.Carried[0].Tests != 1 || rerun.Ran == nil || rerun.Ran.Tests != 2 {
		t.Errorf("carried = %+v, ran = %+v", rerun.Carried, rerun.Ran)
	}
	if kept, both := rerun.Tests[0], rerun.Tests[1]; kept.FromAttempt != 1 || both.FromAttempt != 0 || both.Ran == nil || both.Ran.Outcome != model.E2EPassed {
		t.Errorf("tests = %+v", rerun.Tests)
	}
	if len(rerun.Never) != 1 || rerun.Never[0].FromAttempt != 1 {
		t.Errorf("never started = %+v", rerun.Never)
	}
	if first.Carried != nil || first.Ran != nil || first.Tests[0] != (row{}) {
		t.Errorf("a run without a rerun = %+v", first)
	}
	if len(one.Attempts) != 2 || one.Attempts[0].FromAttempt != 1 || one.Attempts[1].FromAttempt != 0 {
		t.Errorf("attempts = %+v", one.Attempts)
	}
}

func TestE2ETestShowsTheStepsUpToTheFailure(t *testing.T) {
	t.Parallel()
	at := model.E2EAttempt{}
	for i := range 100 {
		at.Steps = append(at.Steps, model.E2EStep{Title: "step", Failed: i == 90})
	}
	steps := e2eAttemptRowOf(at).Untrusted["steps"]
	if strings.Count(steps, "\n") != maxE2ESteps || !strings.HasSuffix(steps, "FAILED step\n") {
		t.Errorf("steps = %q", steps)
	}
}
