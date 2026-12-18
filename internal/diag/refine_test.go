package diag

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

func mergeJob(id int64, name string) model.Job {
	return model.Job{
		ID: id, Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure,
		Steps: []model.Step{
			step(1, "Set up job", model.ConclusionSuccess),
			step(2, "Run actions/checkout@v4", model.ConclusionSuccess),
			step(3, "Run actions/download-artifact@v4", model.ConclusionSuccess),
			step(4, "Merge the timings for the next plan", model.ConclusionFailure),
			step(5, "Post Run actions/checkout@v4", model.ConclusionSuccess),
			step(6, "Complete job", model.ConclusionSuccess),
		},
	}
}

func gateJob(id int64, name string, needs ...string) model.Job {
	return model.Job{
		ID: id, Name: name, Needs: needs, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure,
		Steps: []model.Step{
			step(1, "Set up job", model.ConclusionSuccess),
			step(2, "The changes and the portability shards succeeded", model.ConclusionFailure),
			step(3, "Complete job", model.ConclusionSuccess),
		},
	}
}

func diagnoseFixture(t *testing.T, job model.Job, fixture string) []model.Failure {
	t.Helper()
	return Diagnose(Input{Job: job, Log: model.JobLog{Text: read(t, fixture)}})
}

func TestExit127ReportsTheMissingCommand(t *testing.T) {
	t.Parallel()
	got := diagnoseFixture(t, mergeJob(1, "plan"), "exit127.log")
	if len(got) != 1 {
		t.Fatalf("got %d failures: %+v", len(got), got)
	}
	f := got[0]
	if f.Kind != model.FailDependency || f.Tool != "shell" || f.Title != "Command not found: vtc" || f.StepNumber != 4 {
		t.Errorf("kind/tool/title/step = %s/%s/%q/%d", f.Kind, f.Tool, f.Title, f.StepNumber)
	}
	if !strings.Contains(f.Message, "vtc: command not found") || !strings.Contains(f.Hint, "GITHUB_PATH") {
		t.Errorf("message %q hint %q", f.Message, f.Hint)
	}
	if len(f.Excerpt) == 0 || f.LogLine == 0 {
		t.Errorf("excerpt %v log line %d", f.Excerpt, f.LogLine)
	}
}

func TestExitCodeClasses(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		lines string
		kind  string
		title string
	}{
		{"sh not found", "sh: 1: jq: not found\n##[error]Process completed with exit code 127.", model.FailDependency, "Command not found: jq"},
		{"go exec", "exec: \"golangci-lint\": executable file not found in $PATH\n##[error]Process completed with exit code 127.", model.FailDependency, "Command not found: golangci-lint"},
		{"no command in log", "##[error]Process completed with exit code 127.", model.FailDependency, "Command not found"},
		{"permission", "bash: line 1: ./scripts/run.sh: Permission denied\n##[error]Process completed with exit code 126.", model.FailPermission, "Command not executable: ./scripts/run.sh"},
		{"sigterm", "##[error]Process completed with exit code 143.", model.FailCancelled, "Process terminated (SIGTERM)"},
		{"timeout", "##[error]Process completed with exit code 124.", model.FailTimeout, "Command timed out"},
		{"plain exit 1 stays generic", "##[error]Process completed with exit code 1.", model.FailUnknown, "Step \"step\" failed with exit code 1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lines := strings.Split(c.lines, "\n")
			got := genericFailure(Segment{Step: 1, Name: "step", First: 1, Lines: lines, Raw: lines, Failed: true, Conclusion: model.ConclusionFailure})
			if got.Kind != c.kind || got.Title != c.title {
				t.Errorf("kind %s title %q, want %s %q", got.Kind, got.Title, c.kind, c.title)
			}
		})
	}
}

func TestCommandNameIsBounded(t *testing.T) {
	t.Parallel()
	lines := []string{"line 1: " + strings.Repeat("a", 500) + ": command not found", "##[error]Process completed with exit code 127."}
	got := genericFailure(Segment{Step: 1, Name: "s", First: 1, Lines: lines, Failed: true})
	if len(got.Title) > maxCommand+len("Command not found: ")+3 {
		t.Errorf("title is %d bytes", len(got.Title))
	}
}

func vtcRun() model.Run {
	plan1, plan2 := mergeJob(101, "plan (a)"), mergeJob(102, "plan (b)")
	gate1, gate2 := gateJob(201, "ci-ok"), gateJob(202, "ci-ok-2")
	cancelled := model.Job{ID: 301, Name: "portability (macos-15-intel)", Group: "portability (macos-15-intel)", Status: model.StatusCompleted, Conclusion: model.ConclusionCancelled}
	return model.Run{RunRef: model.RunRef{ID: 5, Attempt: 1}, Workflow: "ci", Branch: "main", Jobs: []model.Job{plan1, plan2, gate1, gate2, cancelled}}
}

func vtcFailures(t *testing.T, run model.Run) []model.Failure {
	t.Helper()
	var all []model.Failure
	for _, j := range run.Jobs {
		switch {
		case strings.HasPrefix(j.Name, "plan"):
			all = append(all, diagnoseFixture(t, j, "exit127.log")...)
		case strings.HasPrefix(j.Name, "ci-ok"):
			all = append(all, diagnoseFixture(t, j, "gate.log")...)
		default:
			all = append(all, Diagnose(Input{Job: j})...)
		}
	}
	return all
}

func TestRefineCollapsesTurnsGatesAndRanksThem(t *testing.T) {
	t.Parallel()
	run := vtcRun()
	raw := vtcFailures(t, run)
	if len(raw) != 5 {
		t.Fatalf("raw failures = %d, want the 5 of the real run: %+v", len(raw), raw)
	}
	got := Refine(RefineInput{Run: run, Failures: raw})
	if len(got) != 3 {
		t.Fatalf("refined = %d, want 3: %+v", len(got), got)
	}
	cmd, cancelled, gate := got[0], got[1], got[2]
	if cmd.Title != "Command not found: vtc" || cmd.Count != 2 || len(cmd.JobIDs) != 2 || cmd.JobID != 101 || cmd.JobIDs[1] != 102 {
		t.Errorf("command failure = %q count %d jobs %v", cmd.Title, cmd.Count, cmd.JobIDs)
	}
	if cancelled.Kind != model.FailCancelled {
		t.Errorf("second = %s", cancelled.Kind)
	}
	if gate.Kind != model.FailGate || gate.Count != 2 {
		t.Fatalf("gate = %s count %d", gate.Kind, gate.Count)
	}
	for _, name := range []string{"plan (a)", "plan (b)", "portability (macos-15-intel)"} {
		if !strings.Contains(gate.Title, name) {
			t.Errorf("gate title %q lacks %q", gate.Title, name)
		}
	}
	if !strings.HasPrefix(gate.Title, "Gate failed because ") || !strings.HasSuffix(gate.Title, " failed") {
		t.Errorf("gate title %q", gate.Title)
	}
	if len(gate.Upstream) != 2 || gate.Upstream[0] != cmd.ID || gate.Upstream[1] != cancelled.ID {
		t.Errorf("upstream %v, want [%s %s]", gate.Upstream, cmd.ID, cancelled.ID)
	}
}

func TestRefineKeepsGateWithoutUpstreamGeneric(t *testing.T) {
	t.Parallel()
	g := gateJob(1, "ci-ok")
	run := model.Run{Jobs: []model.Job{g}}
	got := Refine(RefineInput{Run: run, Failures: diagnoseFixture(t, g, "gate.log")})
	if len(got) != 1 || got[0].Kind == model.FailGate {
		t.Fatalf("got %+v", got)
	}
}

func TestRefineGateHonoursNeeds(t *testing.T) {
	t.Parallel()
	a, b := mergeJob(1, "build"), mergeJob(2, "docs")
	g := gateJob(3, "ci-ok", "build")
	run := model.Run{Jobs: []model.Job{a, b, g}}
	var raw []model.Failure
	raw = append(raw, diagnoseFixture(t, a, "exit127.log")...)
	raw = append(raw, diagnoseFixture(t, b, "exit127.log")...)
	raw = append(raw, diagnoseFixture(t, g, "gate.log")...)
	got := Refine(RefineInput{Run: run, Failures: raw})
	gate := got[len(got)-1]
	if gate.Kind != model.FailGate || strings.Contains(gate.Title, "docs") || !strings.Contains(gate.Title, "build") {
		t.Errorf("gate title %q", gate.Title)
	}
}

func TestRefineDoesNotCollapseDifferentFailures(t *testing.T) {
	t.Parallel()
	a := model.Failure{ID: "a", JobID: 1, StepNumber: 2, Kind: model.FailTest, Tool: "go", Title: "TestA"}
	b := model.Failure{ID: "b", JobID: 2, StepNumber: 2, Kind: model.FailTest, Tool: "go", Title: "TestB"}
	if got := Refine(RefineInput{Failures: []model.Failure{a, b}}); len(got) != 2 || got[0].Count != 0 || got[0].JobIDs != nil {
		t.Fatalf("got %+v", got)
	}
}

func cancelledFixture(done time.Time, group string) (model.Run, model.Failure) {
	j := model.Job{ID: 7, Name: "race (3)", Group: group, Status: model.StatusCompleted, Conclusion: model.ConclusionCancelled, CompletedAt: &done}
	run := model.Run{RunRef: model.RunRef{ID: 100, Attempt: 1}, Workflow: "ci", Branch: "main", Jobs: []model.Job{j}}
	return run, Diagnose(Input{Job: j})[0]
}

func TestCancelledByNewerRun(t *testing.T) {
	t.Parallel()
	done := t0.Add(time.Minute)
	run, f := cancelledFixture(done, "")
	history := []model.Run{
		{RunRef: model.RunRef{ID: 90}, Workflow: "ci", Branch: "main", CreatedAt: done.Add(-time.Second)},
		{RunRef: model.RunRef{ID: 101}, Workflow: "other", Branch: "main", CreatedAt: done},
		{RunRef: model.RunRef{ID: 102}, Workflow: "ci", Branch: "dev", CreatedAt: done},
		{RunRef: model.RunRef{ID: 103}, Workflow: "ci", Branch: "main", CreatedAt: done.Add(2 * time.Second)},
	}
	got := Refine(RefineInput{Run: run, History: history, Failures: []model.Failure{f}})[0]
	if !strings.Contains(got.Message, "run 103") || !strings.Contains(got.Message, "cancel-in-progress") || got.Kind != model.FailCancelled {
		t.Errorf("message %q", got.Message)
	}
}

func TestCancelledByFailFastSibling(t *testing.T) {
	t.Parallel()
	done := t0.Add(time.Minute)
	run, f := cancelledFixture(done, "race")
	sib := done.Add(-20 * time.Second)
	run.Jobs = append(run.Jobs, model.Job{ID: 8, Name: "race (1)", Group: "race", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CompletedAt: &sib})
	got := Refine(RefineInput{Run: run, Failures: []model.Failure{f}})[0]
	if !strings.Contains(got.Message, "race (1)") || !strings.Contains(got.Message, "fail-fast") {
		t.Errorf("message %q", got.Message)
	}
}

func TestCancelledWithoutKnownCauseKeepsGenericText(t *testing.T) {
	t.Parallel()
	run, f := cancelledFixture(t0, "")
	got := Refine(RefineInput{Run: run, Failures: []model.Failure{f}})[0]
	if got.Message != f.Message || got.Hint != f.Hint {
		t.Errorf("changed without evidence: %q", got.Message)
	}
}

func TestRefineMarksGateWhenFailureHasNoStepNumber(t *testing.T) {
	t.Parallel()
	shard := model.Job{ID: 10, Name: "portability (macos-15-intel, darwin, 3, 0)", Group: "portability (macos-15-intel)", Status: model.StatusCompleted, Conclusion: model.ConclusionCancelled}
	gates := []model.Job{gateJob(20, "portability-check (darwin)"), gateJob(21, "portability-check (windows)")}
	run := model.Run{RunRef: model.RunRef{ID: 50322554217, Attempt: 1}, Jobs: append([]model.Job{shard}, gates...)}
	generic := func(id int64) model.Failure {
		return model.Failure{
			ID: "g" + strconv.FormatInt(id, 10), JobID: id, Kind: model.FailUnknown,
			Title:   `Step "The changes and the portability shards succeeded" failed with exit code 1`,
			Message: "Process completed with exit code 1.",
		}
	}
	fs := []model.Failure{
		{ID: "c10", JobID: 10, Kind: model.FailCancelled, Title: "Job was cancelled"},
		generic(20),
		generic(21),
	}
	got := Refine(RefineInput{Run: run, Failures: fs})
	var gate *model.Failure
	for i := range got {
		if got[i].Kind == model.FailGate {
			gate = &got[i]
		}
	}
	if gate == nil {
		t.Fatalf("no gate failure in %+v", got)
	}
	if gate.Count != 2 || len(gate.Upstream) != 1 || gate.Upstream[0] != "c10" {
		t.Errorf("gate count %d upstream %v", gate.Count, gate.Upstream)
	}
}
