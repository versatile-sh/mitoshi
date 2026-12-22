package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func delta(count int, ids ...string) *model.E2EDelta {
	d := &model.E2EDelta{Count: count}
	for _, id := range ids {
		d.Tests = append(d.Tests, model.E2EComparedTest{ID: id, Spec: injected, Project: injected, TitlePath: []string{injected, strings.Repeat(injected, 50)}, Outcome: model.E2EFailed, Error: injected})
	}
	return d
}

func comparedRun(id int64) model.E2EComparison {
	one := model.E2EToolComparison{
		Framework: "playwright", Base: &model.E2EBase{RunID: 90, Gaps: []string{}}, Gaps: []string{model.E2EGapRunning}, Totals: model.E2ETotals{Tests: 9, Failed: 3},
		Failed: model.E2EFailedDelta{New: delta(2, "n1", "n2"), Known: delta(1, "k1"), Unknown: delta(0), Fixed: delta(120, slices.Repeat([]string{"f"}, 100)...)},
		Flaky:  model.E2EFlakyDelta{New: delta(1, "y1")}, Added: delta(1, "a1"), Changed: delta(2, "n1", "c1"),
	}
	one.Failed.Fixed.Partial = true
	lost := model.E2EToolComparison{Framework: "cypress", Base: &model.E2EBase{RunID: 90}, Gaps: []string{model.E2EGapReport}}
	return model.E2EComparison{
		Repo: "o/r", RunID: id, Workflow: injected, BaseBranch: injected, Runs: []model.E2EToolComparison{one, lost}, Coverage: []model.CoverageNote{{Reason: "expired", Artifact: injected}},
	}
}

func (insightBackend) E2EComparison(_ context.Context, _ string, id int64, _ int) (model.E2EComparison, error) {
	return comparedRun(id), nil
}

func (insightBackend) E2EPull(_ context.Context, _ string, number int) (model.E2EPullReport, error) {
	return model.E2EPullReport{Repo: "o/r", Number: number, SHA: "abc", Runs: []model.E2EComparison{comparedRun(1), comparedRun(2)}, NotRead: 3}, nil
}

func TestE2EComparisonNamesTheTestsThatMatterFirst(t *testing.T) {
	t.Parallel()
	c := NewCore(insightBackend{newBackend()}, "test")
	type count struct {
		Count   int
		Partial bool
	}
	type tool struct {
		Totals  *model.E2ETotals
		Failed  map[string]*count
		Flaky   map[string]*count
		Added   *count
		Removed *count
		Changed *count
		Tests   []struct {
			List, ID string
		}
		Matched   int
		Truncated bool
	}
	ask := func(args string) (runs []struct{ Tools []tool }, text string) {
		res, _ := c.Call(context.Background(), "get_e2e_comparison", json.RawMessage(args))
		if res.IsError {
			t.Fatalf("%s: %+v", args, res)
		}
		var out struct{ Runs []struct{ Tools []tool } }
		if err := json.Unmarshal([]byte(res.Content[0].Text), &out); err != nil {
			t.Fatal(err)
		}
		return out.Runs, res.Content[0].Text
	}
	named := func(x tool) (out string) {
		for _, row := range x.Tests {
			out += row.List + " " + row.ID + ", "
		}
		return out
	}
	runs, text := ask(`{"repo":"o/r","run_id":5,"limit":5}`)
	one, lost := runs[0].Tools[0], runs[0].Tools[1]
	if got, want := named(one), "failed.new n1, failed.new n2, flaky.new y1, failed.known k1, failed.fixed f, "; got != want {
		t.Errorf("tests = %q, want %q", got, want)
	}
	if one.Matched != 125 || !one.Truncated || one.Failed["fixed"].Count != 120 || !one.Failed["fixed"].Partial || one.Failed["unknown"].Count != 0 || one.Changed.Count != 2 || one.Totals.Failed != 3 {
		t.Errorf("counts = %+v", one)
	}
	if one.Removed != nil || one.Flaky["known"] != nil || !strings.Contains(text, `"removed":null`) {
		t.Errorf("a list that nobody can know = %+v, %+v", one.Removed, one.Flaky["known"])
	}
	if lost.Totals != nil || lost.Failed["new"] != nil || len(lost.Tests) != 0 || lost.Truncated {
		t.Errorf("a tool without a report = %+v", lost)
	}
	if strings.Contains(text, `"error"`) || strings.Contains(text, "reading") {
		t.Errorf("a run shows %s", text)
	}
	if runs, _ = ask(`{"repo":"o/r","run_id":5,"list":"changed"}`); named(runs[0].Tools[0]) != "changed n1, changed c1, " || runs[0].Tools[0].Matched != 2 || runs[0].Tools[0].Truncated {
		t.Errorf("one list = %+v", runs[0].Tools[0])
	}
	if runs, text = ask(`{"repo":"o/r","number":7}`); len(runs) != 2 || !strings.Contains(text, `"not_read":3`) || !strings.Contains(text, `"reading":0`) || !strings.Contains(text, `"sha":"abc"`) {
		t.Errorf("a pull request = %s", text)
	}
	for _, args := range []string{
		`{"repo":"o/r"}`, `{"repo":"o/r","run_id":5,"number":7}`, `{"repo":"o/r","number":-7}`, `{"repo":"o/r","run_id":5,"run_attempt":-1}`,
		`{"repo":"nope","run_id":5}`, `{"repo":"o/r","run_id":5,"list":"failed"}`, `{"repo":"o/r","run_id":5,"limit":51}`,
	} {
		if res, _ := c.Call(context.Background(), "get_e2e_comparison", json.RawMessage(args)); !res.IsError {
			t.Errorf("%s accepted", args)
		}
	}
}
