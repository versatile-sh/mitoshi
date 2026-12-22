package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type liveBackend struct {
	insightBackend
	rep  model.E2ERunReport
	jobs []model.JobTests
}

func (b liveBackend) E2ERun(context.Context, string, int64, int) (model.E2ERunReport, error) {
	return b.rep, nil
}

func (b liveBackend) E2ELive(_ context.Context, ref model.RunRef) []model.JobTests {
	if ref != (model.RunRef{Repo: "o/r", ID: 1, Attempt: 2}) {
		return nil
	}
	return b.jobs
}

type liveAnswer struct {
	InProgress bool `json:"in_progress"`
	Live       *struct {
		Suites []struct {
			JobID     int64             `json:"job_id"`
			Runner    string            `json:"runner"`
			State     string            `json:"state"`
			Specs     map[string]*int   `json:"specs"`
			Untrusted map[string]string `json:"untrusted"`
		} `json:"suites"`
		SuitesMore int `json:"suites_more"`
		Tests      []struct {
			WholeSpec bool              `json:"whole_spec"`
			Untrusted map[string]string `json:"untrusted"`
		} `json:"tests"`
		Truncated bool `json:"truncated"`
	} `json:"live"`
}

func (a liveAnswer) states() string {
	var out []string
	for _, s := range a.Live.Suites {
		out = append(out, fmt.Sprintf("%d %s", s.JobID, s.State))
	}
	return strings.Join(out, ", ")
}

func (a liveAnswer) tests() string {
	var out []string
	for _, t := range a.Live.Tests {
		out = append(out, strings.TrimSpace(t.Untrusted["spec"]+" "+t.Untrusted["project"]+" "+t.Untrusted["title"]))
	}
	return strings.Join(out, ", ")
}

func askLive(t *testing.T, b liveBackend, args string) (liveAnswer, string) {
	t.Helper()
	res, ok := NewCore(b, "test").Call(t.Context(), "get_e2e_run", json.RawMessage(`{"repo":"o/r","run_id":1`+args+`}`))
	if !ok || res.IsError {
		t.Fatalf("%+v", res)
	}
	var out liveAnswer
	if err := json.Unmarshal([]byte(res.Content[0].Text), &out); err != nil {
		t.Fatal(err)
	}
	return out, res.Content[0].Text
}

func goingRun() liveBackend {
	at := func(s int) time.Time { return time.Unix(1700000000+int64(s), 0) }
	failed := func(spec, project string, s int, title ...string) model.SuiteTest {
		return model.SuiteTest{Spec: spec, Project: project, Title: title, Outcome: model.E2EFailed, At: at(s)}
	}
	flaky := failed("c.spec.ts", "chromium", 10, "scrolls")
	flaky.Outcome = model.E2EFlaky
	told := func(id, spec string, title ...string) model.E2ETest {
		return model.E2ETest{ID: id, Spec: spec, Project: "chromium", TitlePath: title, Outcome: model.E2EFailed}
	}
	machine := func(job int64, specs, tests int, id string) model.E2EMachine {
		return model.E2EMachine{Jobs: []model.E2EMachineJob{{JobID: job, Specs: specs, Totals: model.E2ETotals{Tests: tests}}}, Trouble: []model.E2EMoment{{Test: id}}}
	}
	return liveBackend{
		insightBackend: insightBackend{newBackend()},
		rep: model.E2ERunReport{
			Repo: "o/r", RunID: 1, RunAttempt: 2, Machines: []model.E2EMachine{machine(1, 2, 3, "r1"), machine(2, 1, 1, "r2"), machine(7, 1, 1, "")},
			Runs: []model.E2ERun{{Framework: "playwright", Tests: []model.E2ETest{told("r1", "e2e/a.spec.ts", "Cart", "pays"), told("r2", "e2e/b.spec.ts", "opens")}}},
		},
		jobs: []model.JobTests{
			{JobID: 1, Runner: "playwright", Done: 2, Total: 2, Suite: &model.SuiteState{Ended: true, Specs: 2, Tests: model.E2ETotals{Tests: 3}, Trouble: []model.SuiteTest{failed("a.spec.ts", "chromium", 1, "Cart", "pays")}}},
			{JobID: 2, Runner: "playwright", Done: 3, Total: 5, Running: []model.LiveTest{{Name: "d.spec.ts"}, {Name: "e.spec.ts"}}, Suite: &model.SuiteState{Specs: 3, Tests: model.E2ETotals{Tests: 9}, Trouble: []model.SuiteTest{
				failed("b.spec.ts", "", 2, "opens"), failed("b.spec.ts", "firefox", 3, "opens"), failed("c.spec.ts", "", 9), flaky,
			}}},
			{JobID: 3, Runner: "cypress", Suite: &model.SuiteState{Together: true, Shard: 3, Shards: 3}},
			{JobID: 4, Runner: "gojson", Done: 4},
			{JobID: 5, Runner: "cypress", SilentS: 300, Running: []model.LiveTest{{Name: "x.cy.ts"}}, Suite: &model.SuiteState{}},
			{JobID: 6, Runner: "cypress", Done: 1, Total: 2, Suite: &model.SuiteState{Specs: 1}},
			{JobID: 7, Runner: "cypress", Done: 1, Total: 2, Running: []model.LiveTest{{Name: "y.cy.ts"}}, Suite: &model.SuiteState{Specs: 1}},
		},
	}
}

func TestE2ERunThatStillGoesAddsWhatNoReportHas(t *testing.T) {
	t.Parallel()
	got, _ := askLive(t, goingRun(), "")
	if !got.InProgress || got.states() != "1 reported, 2 running, 3 no_result_yet, 5 silent, 6 between_specs, 7 running" {
		t.Errorf("in progress %v: %s", got.InProgress, got.states())
	}
	if want := "c.spec.ts chromium scrolls, c.spec.ts, b.spec.ts firefox opens"; got.tests() != want || !got.Live.Tests[1].WholeSpec || got.Live.Truncated {
		t.Errorf("got %s, want %s", got.tests(), want)
	}
	if two, three := got.Live.Suites[1], got.Live.Suites[2]; *two.Specs["done"] != 3 || *two.Specs["total"] != 5 || two.Untrusted["running"] != "d.spec.ts, e.spec.ts" || three.Specs["total"] != nil {
		t.Errorf("%+v, %+v", two, three)
	}
}

func TestE2ERunThatStillGoesTakesWhatAJobNeverSentFromItsReport(t *testing.T) {
	t.Parallel()
	b, none := goingRun(), 0
	b.jobs[1].SilentS = 500
	b.jobs[1].Suite.Tests.Flaky = &none
	late := &model.E2EUnsent{Specs: 3, Totals: model.E2ETotals{Tests: 4, Passed: 3, Failed: 1, Flaky: &none}, List: []model.E2EUnsentSpec{
		{Spec: "tests/d.spec.ts", Outcome: model.E2EFailed}, {Spec: "e.spec.ts", Outcome: model.E2EPassed}, {Spec: "f.spec.ts", Outcome: model.E2ENotRun},
	}}
	b.rep.Machines[1].Jobs[0].Specs, b.rep.Machines[1].Unsent = 3, late
	got, text := askLive(t, b, "")
	two := got.Live.Suites[1]
	if two.State != "reported" || *two.Specs["done"] != 6 || *two.Specs["total"] != 6 || *two.Specs["failed"] != 1 || *two.Specs["not_run"] != 1 || *two.Specs["running"] != 0 || two.Untrusted["running"] != "" {
		t.Errorf("%s: %s", two.State, text)
	}
	if !strings.Contains(text, `"tests":{"tests":13,"passed":3,"failed":1,"flaky":0`) || none != 0 || len(b.jobs[1].Running) != 2 {
		t.Errorf("the live state changed, or the totals are wrong: %s", text)
	}
	b.rep.Machines[1].Unsent.List = b.rep.Machines[1].Unsent.List[1:]
	b.jobs[1].SilentS = 0
	if got, _ := askLive(t, b, ""); got.Live.Suites[1].State != "running" || got.Live.Suites[1].Untrusted["running"] != "d.spec.ts" {
		t.Errorf("a spec that no report has still runs: %+v", got.Live.Suites[1])
	}
	b.rep.Machines[1].Jobs = append(b.rep.Machines[1].Jobs, model.E2EMachineJob{JobID: 6})
	if got, _ := askLive(t, b, ""); *got.Live.Suites[1].Specs["done"] != 3 {
		t.Errorf("nobody can tell which of two jobs missed the rest: %+v", got.Live.Suites[1])
	}
}

func TestE2ERunThatStillGoesObeysItsFilters(t *testing.T) {
	t.Parallel()
	for args, want := range map[string]string{
		`,"outcome":"flaky"`:            "c.spec.ts chromium scrolls",
		`,"outcome":"failed"`:           "c.spec.ts, b.spec.ts firefox opens",
		`,"outcome":"failed","limit":1`: "c.spec.ts",
	} {
		if got, _ := askLive(t, goingRun(), args); got.tests() != want || got.Live.Truncated != strings.Contains(args, "limit") {
			t.Errorf("%s: %s, truncated %v", args, got.tests(), got.Live.Truncated)
		}
	}
	b := goingRun()
	b.jobs[1].Suite.TroubleMore = 3
	if got, _ := askLive(t, b, ""); !got.Live.Truncated {
		t.Error("the sampler left tests out and the answer does not say so")
	}
	if got, text := askLive(t, goingRun(), `,"outcome":"passed"`); got.Live.Tests != nil || !strings.Contains(text, `"tests":null`) {
		t.Errorf("no list of passed tests is not an empty one: %s", text)
	}
}

func TestE2ERunThatEndedHasItsLiveResultsOnlyWithoutAReport(t *testing.T) {
	t.Parallel()
	b := goingRun()
	b.rep.Machines = nil
	if got, _ := askLive(t, b, ""); got.InProgress || got.Live != nil {
		t.Errorf("%+v", got)
	}
	b.rep.Runs = nil
	if got, _ := askLive(t, b, ""); got.InProgress || got.Live == nil || len(got.Live.Suites) != 6 {
		t.Errorf("%+v", got)
	}
	b.jobs = nil
	if got, _ := askLive(t, b, ""); got.Live != nil {
		t.Errorf("%+v", got)
	}
}

func TestE2ERunThatStillGoesKeepsHostileTextApartAndIsBounded(t *testing.T) {
	t.Parallel()
	long := strings.Repeat(injected, 40)
	b := liveBackend{insightBackend: insightBackend{newBackend()}, rep: model.E2ERunReport{Repo: "o/r", RunID: 1, RunAttempt: 2, Machines: []model.E2EMachine{}}}
	for i := range 60 {
		j := model.JobTests{JobID: int64(i + 1), Runner: injected, Suite: &model.SuiteState{}}
		for range 100 {
			j.Running = append(j.Running, model.LiveTest{Name: long})
			j.Suite.Trouble = append(j.Suite.Trouble, model.SuiteTest{Spec: long, Project: long, Title: []string{long}, Outcome: model.E2EFailed})
		}
		b.jobs = append(b.jobs, j)
	}
	got, text := askLive(t, b, "")
	if len(got.Live.Suites) != 50 || got.Live.SuitesMore != 10 || len(got.Live.Tests) != 20 || !got.Live.Truncated || got.Live.Suites[0].Runner != "spec" {
		t.Errorf("%d suites, %d more, %d tests, %+v", len(got.Live.Suites), got.Live.SuitesMore, len(got.Live.Tests), got.Live.Suites[0])
	}
	if n := strings.Count(text, `"untrusted":{"running"`); n != 20 {
		t.Errorf("%d machines name what they run", n)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(text), &doc); err != nil || leaks(doc, false) || len(text) > 64<<10 {
		t.Errorf("%v, %d bytes, leaks %v", err, len(text), leaks(doc, false))
	}
}
