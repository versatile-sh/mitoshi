package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func injectedError() model.E2EErrorStat {
	return model.E2EErrorStat{
		Repo: "o/r", ID: "0123456789abcdef", Frameworks: []string{"playwright"}, Message: strings.Repeat(injected, 500), Count: 4, Tests: 2, Runs: 3,
		Last: model.E2EErrorRun{RunID: 9, RunAttempt: 1, Workflow: strings.Repeat(injected, 50), Branch: strings.Repeat(injected, 50), SHA: "abc"},
	}
}

func (insightBackend) E2EErrors(_ context.Context, f E2EErrorFilter) (model.E2EErrors, error) {
	rep := model.E2EErrors{Total: 90, Failures: 360, CanReadText: true}
	for range f.Limit {
		rep.Errors = append(rep.Errors, injectedError())
	}
	return rep, nil
}

func (insightBackend) E2EErrorTests(_ context.Context, f E2EErrorFilter) (model.E2EErrorTests, error) {
	rep := model.E2EErrorTests{Tests: []model.E2EErrorTest{}}
	if f.Error != injectedError().ID {
		return rep, nil
	}
	e := injectedError()
	test := model.E2EErrorTest{
		E2ETestName: model.E2ETestName{ID: "0123456789abcdef0123456789abcdef", Spec: injected, Project: injected, TitlePath: []string{injected, injected}},
		Framework:   "playwright", Runs: 3, Last: e.Last,
	}
	rep.Error, rep.Total, rep.Tests = &e, 40, slices.Repeat([]model.E2EErrorTest{test}, f.Limit)
	return rep, nil
}

func (insightBackend) E2EMachines(_ context.Context, _ string, id int64, _ int) ([]model.E2EMachines, error) {
	if id == 404 {
		return []model.E2EMachines{}, nil
	}
	f := model.E2EMachineForecast{Machines: 500, Workers: 4, DurationMS: 900, Best: 333, Limit: &model.E2EMachineLimit{Machines: 607, DurationMS: 800, Spec: injected, Title: injected, Tests: 2}}
	for n := range 1000 {
		f.Choices = append(f.Choices, model.E2EMachineChoice{Machines: n + 1, DurationMS: 800, MachineMS: 90_000})
	}
	return []model.E2EMachines{{Framework: "playwright", Forecast: &f}, {Framework: "cypress", Reason: model.E2EMachinesPartial}}, nil
}

func callE2E[T any](t *testing.T, name, args string) (out T, text string) {
	t.Helper()
	res, ok := NewCore(insightBackend{newBackend()}, "test").Call(context.Background(), name, json.RawMessage(args))
	if !ok || res.IsError {
		t.Fatalf("%s %s: %+v", name, args, res)
	}
	text = res.Content[0].Text
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	return out, text
}

type errorsAnswer struct {
	Errors []struct {
		ID        string            `json:"id"`
		Count     int               `json:"count"`
		Untrusted map[string]string `json:"untrusted"`
	} `json:"errors"`
	Total       int               `json:"total"`
	Truncated   bool              `json:"truncated"`
	Failures    int               `json:"failures"`
	CanReadText bool              `json:"can_read_text"`
	Tests       []json.RawMessage `json:"tests"`
	TestsTotal  int               `json:"tests_total"`
}

func TestE2EErrorsNameTheirTestsOnlyWhenOneIsAsked(t *testing.T) {
	t.Parallel()
	list, _ := callE2E[errorsAnswer](t, "list_e2e_errors", `{"limit":3}`)
	if len(list.Errors) != 3 || list.Total != 90 || !list.Truncated || list.Failures != 360 || !list.CanReadText || list.Tests != nil {
		t.Errorf("list = %+v", list)
	}
	if n := len(list.Errors[0].Untrusted["message"]); n > clipMessage+len("…") {
		t.Errorf("message of %d bytes", n)
	}
	one, text := callE2E[errorsAnswer](t, "list_e2e_errors", `{"repo":"o/r","error":"0123456789abcdef","limit":2}`)
	if len(one.Errors) != 1 || one.Failures != 4 || !one.CanReadText || len(one.Tests) != 2 || one.TestsTotal != 40 || !one.Truncated {
		t.Errorf("one error = %+v", one)
	}
	var doc any
	if json.Unmarshal([]byte(text), &doc) != nil || leaks(doc, false) {
		t.Errorf("CI text outside an untrusted key: %s", text)
	}
	none, _ := callE2E[errorsAnswer](t, "list_e2e_errors", `{"repo":"o/r","error":"ffffffffffffffff"}`)
	if len(none.Errors) != 0 || none.Tests == nil || none.TestsTotal != 0 || none.Truncated {
		t.Errorf("an error of no run = %+v", none)
	}
}

func TestE2EErrorsTakeOnlyTheIDOfAnError(t *testing.T) {
	t.Parallel()
	c := NewCore(insightBackend{newBackend()}, "test")
	for _, args := range []string{`{"repo":"o/r","error":"../x"}`, `{"repo":"o/r","error":"0123456789ABCDEF"}`, `{"limit":51}`, `{"repo":"nope"}`} {
		if res, _ := c.Call(context.Background(), "list_e2e_errors", json.RawMessage(args)); !res.IsError {
			t.Errorf("%s accepted", args)
		}
	}
}

func TestE2EMachinesKeepTheNumbersThatMatter(t *testing.T) {
	t.Parallel()
	out, _ := callE2E[struct {
		Tools []struct {
			Framework string `json:"framework"`
			Reason    string `json:"reason"`
			Forecast  *struct {
				Machines   int   `json:"machines"`
				DurationMS int64 `json:"duration_ms"`
				Limit      struct {
					Machines  int               `json:"machines"`
					Untrusted map[string]string `json:"untrusted"`
				} `json:"limit"`
				Choices []model.E2EMachineChoice `json:"choices"`
			} `json:"forecast"`
		} `json:"tools"`
	}](t, "get_e2e_machines", `{"repo":"o/r","run_id":1}`)
	if len(out.Tools) != 2 || out.Tools[1].Reason != model.E2EMachinesPartial || out.Tools[1].Forecast != nil {
		t.Fatalf("tools = %+v", out.Tools)
	}
	f := out.Tools[0].Forecast
	if f.Machines != 500 || f.DurationMS != 900 || f.Limit.Machines != 607 || f.Limit.Untrusted["spec"] != injected || f.Limit.Untrusted["job"] != "" {
		t.Errorf("forecast = %+v", f)
	}
	if len(f.Choices) > maxE2EChoices+4 {
		t.Errorf("%d choices", len(f.Choices))
	}
	for _, n := range []int{1, 333, 500, 607, 1000} {
		if !slices.ContainsFunc(f.Choices, func(c model.E2EMachineChoice) bool { return c.Machines == n }) {
			t.Errorf("no choice of %d machines", n)
		}
	}
	res, _ := NewCore(insightBackend{newBackend()}, "test").Call(context.Background(), "get_e2e_machines", json.RawMessage(`{"repo":"o/r","run_id":404}`))
	if !res.IsError || !strings.Contains(res.Content[0].Text, "the run is not over") {
		t.Errorf("a run without a forecast = %+v", res)
	}
}
