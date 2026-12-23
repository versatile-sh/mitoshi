package report

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func analyzeFailed(t *testing.T, args ...string) (code int, out, errs string) {
	t.Helper()
	t.Setenv("MITOSHI_TOKEN", "test-token")
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	code = Main(context.Background(), append([]string{githubtest.RunURL, "--api-url", githubtest.Serve(t).URL}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestAnalyzeSaysWhyTheRunFailedInEveryFormat(t *testing.T) {
	for _, format := range []string{"text", "md", "prompt", "json", ""} {
		t.Run(format, func(t *testing.T) {
			code, out, errs := analyzeFailed(t, "--format", cliDefault(format))
			if code != 0 || errs != "" {
				t.Fatalf("exit %d, stderr %q", code, errs)
			}
			for _, want := range []string{githubtest.JobName, githubtest.StepName, githubtest.FailedFor, githubtest.FailedAt, githubtest.LogLine} {
				if !strings.Contains(out, want) {
					t.Errorf("the answer does not say %q:\n%s", want, out)
				}
			}
		})
	}
}

func cliDefault(format string) string {
	if format == "" {
		return formatFor(cli.Screen{})
	}
	return format
}

func TestAnalyzeJSONBeginsWithTheAnswer(t *testing.T) {
	_, out, _ := analyzeFailed(t)
	var doc struct {
		Conclusion string
		Failures   []struct {
			Job     string
			Step    string
			JobURL  string `json:"job_url"`
			Kind    string
			Title   string
			File    string
			Line    int
			Excerpt []string
		}
		Findings []model.Finding
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Conclusion != "failure" || len(doc.Failures) != 1 {
		t.Fatalf("conclusion %q, %d failures", doc.Conclusion, len(doc.Failures))
	}
	f := doc.Failures[0]
	if f.Job != githubtest.JobName || f.Step != githubtest.StepName || f.Kind != model.FailTest || f.File != githubtest.FailedAt || f.Line != 12 || !strings.HasSuffix(f.JobURL, "/job/710") {
		t.Errorf("failure = %+v", f)
	}
	if strings.Index(out, `"failures"`) > strings.Index(out, `"totals"`) || strings.Count(out, `"schema"`) != 1 || strings.Count(out, `"status"`) != 1 {
		t.Errorf("the failures must come before the figures, and no key twice:\n%s", out[:600])
	}
}

func TestDocumentHoldsEveryFieldOfTheAnalysis(t *testing.T) {
	t.Parallel()
	keys := func(v any) []string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		return out
	}
	v := syntheticView()
	v.Analysis.URL, v.Analysis.Config = "https://github.com/o/r/actions/runs/1", "abc"
	doc := keys(documentOf(v, nil))
	for _, k := range keys(v.Analysis) {
		if !slices.Contains(doc, k) {
			t.Errorf("the document lost %q", k)
		}
	}
	if raw, _ := json.Marshal(documentOf(model.RunView{}, nil)); !strings.Contains(string(raw), `"failures":[]`) {
		t.Errorf("no failure must be an empty list: %s", raw)
	}
}

func failedView() model.RunView {
	return model.RunView{
		Run: model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9}, Workflow: "CI", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure},
		Jobs: []model.JobView{
			{Job: model.Job{ID: 1, Name: "unit", Conclusion: model.ConclusionFailure, URL: "https://github.com/o/r/actions/runs/9/job/1"}, StepViews: []model.StepView{
				{Step: model.Step{Number: 1, Name: "Check out", Conclusion: model.ConclusionSuccess}},
				{Step: model.Step{Number: 2, Name: "Test", Conclusion: model.ConclusionFailure}},
			}},
			{Job: model.Job{ID: 2, Name: "slow", Conclusion: model.ConclusionTimedOut}},
		},
	}
}

func TestAFailedJobWhoseLogWasNotReadIsStillNamed(t *testing.T) {
	t.Parallel()
	for name, out := range map[string]string{
		"text": text(failedView(), nil, cli.Screen{Width: 80}), "md": Markdown(failedView()), "prompt": Prompt(PromptInput{View: failedView()}),
	} {
		for _, want := range []string{"unit", "Test", "The job failed", "slow", "The job ran into its time limit", "Its log was not read here"} {
			if !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
				t.Errorf("%s does not say %q:\n%s", name, want, out)
			}
		}
	}
}

func TestTheCauseIsRedactedAndCannotBreakOut(t *testing.T) {
	t.Parallel()
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	v := failedView()
	v.Diagnosis = &model.Diagnosis{Failures: []model.Failure{{
		JobID: 1, StepNumber: 2, Kind: model.FailTest, Title: "bad\x1b[2J " + token, Message: "x " + token,
		Excerpt: []string{"```", "\x1b]0;evil\x07" + token, "| @everyone"},
	}}}
	raw, _ := json.Marshal(documentOf(v, nil))
	for name, out := range map[string]string{"text": text(v, nil, cli.Screen{Width: 80}), "md": Markdown(v), "json": string(raw)} {
		if strings.Contains(out, token) || strings.ContainsAny(out, "\x1b\x07") {
			t.Errorf("%s lets a secret or a control character through: %q", name, out)
		}
	}
	if md := Markdown(v); strings.Count(md, "```") != 2 {
		t.Errorf("the log broke out of its block:\n%s", md)
	}
}

func TestTheReportDoesNotTellAFailedTestTwice(t *testing.T) {
	t.Parallel()
	v := failedView()
	v.Diagnosis = &model.Diagnosis{Failures: []model.Failure{
		{JobID: 1, Kind: model.FailTest, Title: "tasks.spec.ts:12:3 › Tasks › adds a task"},
		{JobID: 2, Kind: model.FailTimeout, Title: "Job timed out"},
	}}
	tests := &testResults{E2EComparison: model.E2EComparison{Runs: []model.E2EToolComparison{{
		Failed: model.E2EFailedDelta{New: &model.E2EDelta{Count: 1, Tests: []model.E2EComparedTest{{Spec: "tasks.spec.ts", TitlePath: []string{"Tasks", "adds a task"}}}}},
	}}}}
	md := markdown(v, tests)
	if strings.Contains(md, "adds a task") || !strings.Contains(md, "Job timed out") {
		t.Errorf("the section of the tests names the failed test already:\n%s", md)
	}
	if md := markdown(v, nil); !strings.Contains(md, "adds a task") {
		t.Errorf("without a test report the test must be named:\n%s", md)
	}
	if out := text(v, tests, cli.Screen{Width: 80}); strings.Count(out, "adds a task") != 1 || !strings.Contains(out, "Tests: 1 new failure") {
		t.Errorf("a person reads the test once, with its cause:\n%s", out)
	}
	if out := text(model.RunView{Run: v.Run}, tests, cli.Screen{Width: 80}); strings.Count(out, "adds a task") != 1 {
		t.Errorf("a test the logs do not name is named by the report:\n%s", out)
	}
}

func TestTextIsForAPerson(t *testing.T) {
	t.Parallel()
	v := syntheticView()
	v.Run.URL = "https://github.com/o/r/actions/runs/1"
	v.Analysis.Findings[0].Title, v.Analysis.Findings[0].Action.Text = "One of 2 jobs runs longer than the other", "Split the work by how long it takes."
	v.Analysis.Findings = append(v.Analysis.Findings, model.Finding{Title: "This run cost about $1.20", Severity: model.SeverityInfo})
	out := text(v, nil, cli.Screen{Width: 72})
	order := []string{"o/r, CI failed after 12m 03s", "What to change", "One of 2 jobs runs longer than the other (up to 2m 00s)", "Split the work", "PAR001, high", "Good to know", "This run cost about $1.20", "Where the time goes", "3m 20s", "build › Run tests", "Machine time of all jobs: 41m 00s, about $1.20", "Not checked: " + detect.DescribeOne("RES001").Name + " (no samples)"}
	pos := 0
	for _, want := range order {
		i := strings.Index(out[pos:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order:\n%s", want, out)
		}
		pos += i
	}
	for _, l := range strings.Split(out, "\n") {
		if len([]rune(l)) > 72 {
			t.Errorf("line of %d columns: %q", len([]rune(l)), l)
		}
	}
	if strings.Contains(out, "\x1b") || strings.Contains(out, "--format prompt") {
		t.Errorf("a file gets no color and no hint:\n%s", out)
	}
	seen := text(v, nil, cli.Screen{Width: 72, Terminal: true, Color: true})
	if !strings.Contains(seen, "\x1b[31mfailed after") || !strings.Contains(seen, "--format prompt") {
		t.Errorf("a terminal gets color and the hint:\n%s", seen)
	}
}

func TestTextSaysAFailureOnce(t *testing.T) {
	t.Parallel()
	v := failedView()
	v.Diagnosis = &model.Diagnosis{Failures: []model.Failure{{JobID: 1, Kind: model.FailTest, Title: "TestAdd failed"}}}
	v.Analysis.Findings = []model.Finding{{Detector: "FAIL001", JobID: 1, Title: "TestAdd failed", Severity: model.SeverityHigh}}
	if out := text(v, nil, cli.Screen{Width: 80}); strings.Count(out, "TestAdd failed") != 1 || strings.Contains(out, "What to change") {
		t.Errorf("the finding repeats the cause:\n%s", out)
	}
}

func TestTextKeepsACommandAndAMessageInOnePiece(t *testing.T) {
	t.Parallel()
	const command = "go test -run '^TestAddsManyNumbersInOneGo$' -count=1 -race example.com/calc/internal/sum"
	v := failedView()
	v.Diagnosis = &model.Diagnosis{Failures: []model.Failure{{
		JobID: 1, Kind: model.FailTest, Title: "TestAdd failed", Excerpt: []string{"sum_test.go:12: the sum of the numbers of the first file should be 4 and it is 3 after the second pass"},
		Hint: "Run the test alone with `" + command + "`; if it passes alone, suspect shared state.",
	}, {JobID: 2, Kind: model.FailTimeout, Title: "Job timed out", Hint: "Run `go build` first."}}}
	out := text(v, nil, cli.Screen{Width: 60})
	for _, want := range []string{
		"\n  Run the test alone with:\n    " + command + "\n  If it passes alone, suspect shared state.\n",
		"\n    sum_test.go:12: the sum of the numbers of the first file\n    should be 4 and it is 3 after the second pass\n",
		"\n  Run `go build` first.\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing:\n%s", want, out)
		}
	}
}

func TestTextSaysHowLongAnUnfinishedRunTakes(t *testing.T) {
	t.Parallel()
	for status, want := range map[model.Status]string{model.StatusInProgress: "CI has been running for 2m 05s", model.StatusQueued: "CI has been waiting for 2m 05s"} {
		v := model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9}, Workflow: "CI", Status: status}}
		v.Analysis.Totals.WallS = 125
		if out := text(v, nil, cli.Screen{Width: 80}); !strings.Contains(out, want) {
			t.Errorf("%s: %q is missing: %s", status, want, out)
		}
	}
}

func TestAWrongValueNamesTheRightOnes(t *testing.T) {
	t.Parallel()
	for value, wants := range map[string][]string{
		"--format=texte": {"text, json, md or prompt", "did you mean text?"},
		"--fail-on=High": {"critical, high, medium, low or info", "did you mean high?"},
	} {
		var out, errs bytes.Buffer
		if code := Main(context.Background(), []string{githubtest.RunURL, value}, &out, &errs); code != 2 {
			t.Errorf("%s: exit %d", value, code)
		}
		for _, want := range wants {
			if !strings.Contains(errs.String(), want) {
				t.Errorf("%s does not say %q: %s", value, want, errs.String())
			}
		}
	}
}

func TestExecuteKeepsTheExitCodeOfTheThreshold(t *testing.T) {
	t.Parallel()
	for _, format := range formats {
		err := execute(context.Background(), options{format: format, failOn: "high"}, "o/r", 1, 1, fakeViewer{view: syntheticView()}, nil, "", &bytes.Buffer{})
		if !errors.Is(err, errThreshold) {
			t.Errorf("%s: err = %v", format, err)
		}
	}
}

func TestAnUpdateOfDependabotReadsAsOne(t *testing.T) {
	t.Parallel()
	v := syntheticView()
	v.Run.Workflow = "npm_and_yarn in /web for vite - Update #12"
	v.Run.Title = v.Run.Workflow
	for name, out := range map[string]string{"text": text(v, nil, cli.Screen{Width: 80}), "markdown": markdown(v, nil), "prompt": Prompt(PromptInput{View: v})} {
		if strings.Count(out, "npm in /web for vite") != 1 || !strings.Contains(out, "Dependabot: npm in /web for vite") || strings.Contains(out, "npm_and_yarn") {
			t.Errorf("%s:\n%s", name, out[:min(len(out), 500)])
		}
	}
}
