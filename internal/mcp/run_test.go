package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const bigRun = "https://github.com/o/r/actions/runs/77"

func step(number int, name string, seconds float64, end model.Conclusion) model.StepView {
	return model.StepView{
		Step:      model.Step{Number: number, Name: name, Status: model.StatusCompleted, Conclusion: end},
		DurationS: seconds, Trend: &model.Trend{N: 10, P50S: seconds, P90S: seconds, Verdict: model.TrendSame},
	}
}

func job(id int64, name string, end model.Conclusion, steps ...model.StepView) model.JobView {
	j := model.JobView{Job: model.Job{ID: id, Name: name, Status: model.StatusCompleted, Conclusion: end, URL: fmt.Sprintf("%s/job/%d", bigRun, id)}, StepViews: steps}
	for _, s := range steps {
		j.DurationS += s.DurationS
		j.Steps = append(j.Steps, s.Step)
	}
	return j
}

func serveRun(t *testing.T, v model.RunView) *client {
	t.Helper()
	for _, j := range v.Jobs {
		v.Run.Jobs = append(v.Run.Jobs, j.Job)
	}
	b := newBackend()
	b.views[bigRun] = v
	return start(t, b)
}

func names(rows any, field string) []string {
	var out []string
	for _, raw := range rows.([]any) {
		row, _ := raw.(map[string]any)
		name, _ := row[field].(string)
		out = append(out, name)
	}
	return out
}

func threeJobs() model.RunView {
	return model.RunView{Jobs: []model.JobView{
		job(1, "build", model.ConclusionSuccess, step(1, "Set up job", 1.04, model.ConclusionSuccess), step(2, "Compile", 61.26, model.ConclusionSuccess), step(3, "Post", 0, model.ConclusionSuccess)),
		job(2, "unit", model.ConclusionFailure, step(1, "Set up job", 1, model.ConclusionSuccess), step(2, "Test", 0.4, model.ConclusionFailure), step(3, "Report", 0, model.ConclusionSkipped)),
		job(3, "deploy", model.ConclusionSkipped),
	}, Analysis: model.Analysis{Findings: []model.Finding{
		{ID: "a", Detector: "REG001", Severity: model.SeverityHigh, Title: "Slower", JobID: 1, Rule: "a long rule", Evidence: map[string]model.Metric{"x": {}}},
		{ID: "b", Detector: "SET001", Severity: model.SeverityLow, Title: "Setup", JobID: 2},
	}}}
}

func TestGetRunShowsTheStepsThatTakeTimeOrFailed(t *testing.T) {
	t.Parallel()
	c := serveRun(t, threeJobs())
	out, isErr := c.call(1, "get_run", `{"url":"`+bigRun+`"}`)
	if isErr {
		t.Fatalf("answer = %v", out)
	}
	view := out["run_view"].(map[string]any)
	if _, twice := view["run"].(map[string]any)["jobs"]; twice {
		t.Error("the jobs stand in the answer twice")
	}
	jobs := view["jobs"].([]any)
	if got := names(jobs, "name"); fmt.Sprint(got) != "[build unit deploy]" {
		t.Fatalf("jobs = %v", got)
	}
	build, unit := jobs[0].(map[string]any), jobs[1].(map[string]any)
	if got := names(build["step_views"], "name"); fmt.Sprint(got) != "[Compile]" || build["steps_left_out"] != float64(2) {
		t.Errorf("build shows %v and leaves out %v", got, build["steps_left_out"])
	}
	compile := build["step_views"].([]any)[0].(map[string]any)
	if compile["duration_s"] != 61.3 || compile["conclusion"] != nil || compile["trend"] != nil {
		t.Errorf("a step that passed as usual says more than its time: %v", compile)
	}
	if got := unit["step_views"].([]any)[0].(map[string]any); got["name"] != "Test" || got["conclusion"] != "failure" {
		t.Errorf("the step that failed is missing: %v", unit)
	}
	finding := view["analysis"].(map[string]any)["findings"].([]any)[0].(map[string]any)
	if finding["title"] != "Slower" || finding["job_id"] != float64(1) || finding["rule"] != nil || finding["evidence"] != nil {
		t.Errorf("finding = %v", finding)
	}
}

func TestGetRunShowsEveryStepOfTheJobThatIsNamed(t *testing.T) {
	t.Parallel()
	c := serveRun(t, threeJobs())
	for _, word := range []string{"build", "1"} {
		out, isErr := c.call(1, "get_run", `{"url":"`+bigRun+`","job":"`+word+`"}`)
		if isErr {
			t.Fatalf("%s: %v", word, out)
		}
		view := out["run_view"].(map[string]any)
		jobs := view["jobs"].([]any)
		if got := names(jobs, "name"); fmt.Sprint(got) != "[build]" {
			t.Fatalf("%s: jobs = %v", word, got)
		}
		if got := names(jobs[0].(map[string]any)["step_views"], "name"); fmt.Sprint(got) != "[Set up job Compile Post]" {
			t.Errorf("%s: steps = %v", word, got)
		}
		if got := names(view["analysis"].(map[string]any)["findings"], "id"); fmt.Sprint(got) != "[a]" {
			t.Errorf("%s: findings = %v", word, got)
		}
	}
	out, isErr := c.call(2, "get_run", `{"url":"`+bigRun+`","job":"lint"}`)
	if !isErr || !strings.Contains(fmt.Sprint(out["error"]), `no job "lint"`) || fmt.Sprint(out["untrusted"]) != "map[names:[build unit deploy]]" || out["notice"] != UntrustedNotice {
		t.Errorf("a job that does not exist: %v", out)
	}
}

func TestGetRunOfAVeryLargeRunFitsAnAgent(t *testing.T) {
	t.Parallel()
	const jobs, steps = 300, 30
	var v model.RunView
	for i := range jobs {
		row := make([]model.StepView, steps)
		for k := range row {
			row[k] = step(k+1, fmt.Sprintf("Step with a name of usual length %d", k), 20, model.ConclusionSuccess)
		}
		v.Jobs = append(v.Jobs, job(int64(158382458000+i), fmt.Sprintf("test (ubuntu-latest, %d)", i), model.ConclusionSuccess, row...))
	}
	last := &v.Jobs[jobs-1]
	last.Conclusion, last.StepViews[4].Conclusion = model.ConclusionFailure, model.ConclusionFailure
	for i := range 200 {
		v.Analysis.Findings = append(v.Analysis.Findings, model.Finding{ID: fmt.Sprint(i), Detector: "REG001", Title: strings.Repeat("long title ", 8)})
	}
	out, isErr := serveRun(t, v).call(1, "get_run", `{"url":"`+bigRun+`"}`)
	raw, _ := json.Marshal(out)
	if isErr || len(raw) > 96<<10 {
		t.Fatalf("the answer has %d bytes, error %v", len(raw), isErr)
	}
	view := out["run_view"].(map[string]any)
	rows := view["jobs"].([]any)
	end := rows[len(rows)-1].(map[string]any)
	if end["name"] != last.Name || end["conclusion"] != "failure" || len(end["step_views"].([]any)) != steps {
		t.Errorf("the job that failed is not in the answer: %v", end)
	}
	if left := view["jobs_left_out"].(float64); int(left)+len(rows) != jobs {
		t.Errorf("%d jobs are shown and %v are said to be left out, of %d", len(rows), left, jobs)
	}
	if a := view["analysis"].(map[string]any); len(a["findings"].([]any))+int(a["findings_left_out"].(float64)) != 200 {
		t.Errorf("findings are missing without a word: %v", a["findings_left_out"])
	}
}

func TestListRunsSaysNothingOfRunsItDidNotRead(t *testing.T) {
	t.Parallel()
	b := newBackend()
	b.runs = []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 1}, Status: model.StatusCompleted, DurationS: 12.3456},
		{RunRef: model.RunRef{Repo: "o/r", ID: 2}, Status: model.StatusCompleted, JobsTotal: 3, JobsDone: 3},
	}
	out, isErr := start(t, b).call(1, "list_runs", `{"repo":"o/r","status":"failure"}`)
	if isErr || b.gotOpt.Status != "failure" {
		t.Fatalf("status %q was asked for: %v", b.gotOpt.Status, out)
	}
	unread, read := out["runs"].([]any)[0].(map[string]any), out["runs"].([]any)[1].(map[string]any)
	for _, field := range []string{"jobs_done", "jobs_total", "findings"} {
		if v, said := unread[field]; said {
			t.Errorf("%s = %v of a run whose jobs were not read", field, v)
		}
	}
	if read["findings"] != float64(0) || read["jobs_total"] != float64(3) || unread["duration_s"] != 12.3 {
		t.Errorf("rows = %v, %v", unread, read)
	}
}

func TestListRunsNamesTheStatesItTakes(t *testing.T) {
	t.Parallel()
	out, isErr := start(t, newBackend()).call(1, "list_runs", `{"repo":"o/r","status":"failed"}`)
	if said := fmt.Sprint(out["error"]); !isErr || !strings.Contains(said, "failure, success, cancelled") {
		t.Errorf("a wrong state answers %q", said)
	}
}

func TestStdioTakesDependabotForAWorkflow(t *testing.T) {
	const update = "npm_and_yarn in /web for vite - Update #1810799602"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/actions/workflows":
			_, _ = w.Write([]byte(`{"workflows":[{"id":8,"name":"ci","path":".github/workflows/ci.yml","state":"active"},{"id":9,"name":"Dependabot Updates","path":"dynamic/dependabot/dependabot-updates","state":"active"}]}`))
		case "/repos/o/r/actions/workflows/9/runs":
			_, _ = w.Write([]byte(`{"workflow_runs":[{"id":4,"name":"` + update + `","display_title":"` + update + `","status":"completed","conclusion":"success"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()
	t.Setenv("MITOSHI_TOKEN", "test-token")
	c := start(t, &githubBackend{apiURL: api.URL, dir: t.TempDir()})
	for _, name := range []string{"Dependabot", "dependabot", "Dependabot Updates", update} {
		out, isErr := c.call(1, "list_runs", fmt.Sprintf(`{"repo":"o/r","workflow":%q}`, name))
		if raw, _ := json.Marshal(out); isErr || !strings.Contains(string(raw), `"title":"npm in /web for vite","workflow":"Dependabot"`) {
			t.Errorf("%s: %s", name, raw)
		}
	}
	out, isErr := c.call(1, "list_runs", `{"repo":"o/r","workflow":"deploy"}`)
	if raw, _ := json.Marshal(out); !isErr || !strings.Contains(string(raw), `"names":["ci","Dependabot"]`) {
		t.Errorf("a workflow that is not there: %s", raw)
	}
}
