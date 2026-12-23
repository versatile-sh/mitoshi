package diag

import (
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func step(n int, name string, c model.Conclusion) model.Step {
	s := model.Step{Number: n, Name: name, Status: model.StatusCompleted, Conclusion: c}
	if c != model.ConclusionSkipped {
		at := t0
		s.StartedAt = &at
	}
	return s
}

func testJob() model.Job {
	return model.Job{
		ID: 10, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure,
		Steps: []model.Step{
			step(1, "Set up job", model.ConclusionSuccess),
			step(2, "Run actions/checkout@v4", model.ConclusionSuccess),
			step(3, "Set up Go", model.ConclusionSuccess),
			step(4, "Run tests", model.ConclusionFailure),
			step(5, "Upload coverage", model.ConclusionSkipped),
			step(6, "Post Run actions/checkout@v4", model.ConclusionSuccess),
			step(7, "Complete job", model.ConclusionSuccess),
		},
	}
}

func TestSplitAssignsStepNumbers(t *testing.T) {
	t.Parallel()
	segs := Split(read(t, "job.log"), 0, testJob().Steps)
	var got []int
	for _, s := range segs {
		got = append(got, s.Step)
	}
	want := []int{1, 2, 3, 4, 6, 7}
	if len(got) != len(want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("steps = %v, want %v", got, want)
		}
	}
	tests := segs[3]
	if !tests.Failed || tests.Name != "Run tests" || tests.First != 13 {
		t.Errorf("tests segment = failed %v name %q first %d", tests.Failed, tests.Name, tests.First)
	}
	if !strings.HasPrefix(tests.Lines[0], "##[group]Run go test") || !strings.Contains(tests.Raw[0], "T10:00:09") {
		t.Errorf("first lines: %q / %q", tests.Lines[0], tests.Raw[0])
	}
	if segs[0].Failed || segs[2].Failed {
		t.Errorf("passing steps marked failed")
	}
	if strings.Contains(segs[2].Lines[2], "\x1b") || !strings.Contains(segs[2].Lines[2], "Setup go version") {
		t.Errorf("ansi not stripped: %q", segs[2].Lines[2])
	}
}

func TestSplitOffsetsLineNumbersAfterTruncation(t *testing.T) {
	t.Parallel()
	segs := Split(read(t, "job.log"), 1000, testJob().Steps)
	if segs[3].First != 1013 {
		t.Errorf("first = %d, want 1013", segs[3].First)
	}
}

func TestSplitWithoutStepsIsOneSegment(t *testing.T) {
	t.Parallel()
	segs := Split("a\nb\n##[group]Run x\nc\n", 0, nil)
	if len(segs) != 1 || len(segs[0].Lines) != 4 || segs[0].Step != 0 {
		t.Fatalf("segments = %+v", segs)
	}
}

func TestSplitIgnoresRunGroupsInsideGroups(t *testing.T) {
	t.Parallel()
	log := "Current runner\n##[group]Run make\nmake\n##[group]Run nested\nz\n##[endgroup]\nok\n##[group]Run other\nq\n"
	steps := []model.Step{step(1, "Set up job", model.ConclusionSuccess), step(2, "Run make", model.ConclusionFailure), step(3, "Run other", model.ConclusionSuccess)}
	segs := Split(log, 0, steps)
	if len(segs) != 3 || len(segs[1].Lines) != 6 || segs[1].Step != 2 {
		t.Fatalf("segments = %+v", segs)
	}
}

func TestStripANSI(t *testing.T) {
	t.Parallel()
	in := "\x1b[31;1merror\x1b[0m \x1b]0;title\x07ok"
	if got := StripANSI(in); got != "error ok" {
		t.Errorf("StripANSI = %q", got)
	}
}

func TestDiagnoseFullJobLog(t *testing.T) {
	t.Parallel()
	got := Diagnose(Input{Job: testJob(), Log: model.JobLog{Text: read(t, "job.log")}})
	if len(got) != 1 {
		t.Fatalf("failures = %+v", got)
	}
	f := got[0]
	if f.JobID != 10 || f.StepNumber != 4 || f.Kind != model.FailTest || f.Test != "TestRetry" || f.LogLine != 17 {
		t.Errorf("failure = %+v", f)
	}
	if f.File != "retry_test.go" || f.Line != 42 || !strings.Contains(f.Title, "github.com/acme/svc/internal/retry") {
		t.Errorf("location/title = %q %d %q", f.File, f.Line, f.Title)
	}
	if !strings.HasPrefix(f.ID, "f:") || f.Hint == "" || len(f.Excerpt) == 0 {
		t.Errorf("id/hint/excerpt = %q %q %v", f.ID, f.Hint, f.Excerpt)
	}
	again := Diagnose(Input{Job: testJob(), Log: model.JobLog{Text: read(t, "job.log")}})
	if again[0].ID != f.ID {
		t.Errorf("id not stable: %q vs %q", again[0].ID, f.ID)
	}
}

func TestDiagnoseLogLineHonoursSkippedHead(t *testing.T) {
	t.Parallel()
	got := Diagnose(Input{Job: testJob(), Log: model.JobLog{Text: read(t, "job.log"), SkippedLines: 500}})
	if got[0].LogLine != 517 {
		t.Errorf("log line = %d, want 517", got[0].LogLine)
	}
}

func TestDiagnoseIgnoresPassingStepsOutput(t *testing.T) {
	t.Parallel()
	job := testJob()
	for i := range job.Steps {
		job.Steps[i].Conclusion = model.ConclusionSuccess
	}
	job.Conclusion = model.ConclusionSuccess
	if got := Diagnose(Input{Job: job, Log: model.JobLog{Text: read(t, "job.log")}}); len(got) != 0 {
		t.Fatalf("passing job produced %+v", got)
	}
}

func TestDiagnoseFallsBackToTheErrorLine(t *testing.T) {
	t.Parallel()
	log := "##[group]Run ./deploy.sh\n./deploy.sh\n##[endgroup]\nuploading...\n##[error]Process completed with exit code 3.\n"
	job := model.Job{ID: 5, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, Steps: []model.Step{
		step(1, "Set up job", model.ConclusionSuccess), step(2, "Run ./deploy.sh", model.ConclusionFailure),
	}}
	got := Diagnose(Input{Job: job, Log: model.JobLog{Text: "Current runner version\n" + log}})
	if len(got) != 1 || got[0].Kind != model.FailUnknown || !strings.Contains(got[0].Title, "exit code 3") || got[0].StepNumber != 2 {
		t.Fatalf("failures = %+v", got)
	}
}

func TestDiagnoseDropsWeakNPMWhenSomethingBetterExists(t *testing.T) {
	t.Parallel()
	log := "##[group]Run npm test\n##[endgroup]\nFAIL src/a.test.ts\n  ● A › b\n\n    expect(received).toBe(expected)\n\nnpm ERR! code ELIFECYCLE\nnpm ERR! errno 1\n"
	job := model.Job{ID: 5, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, Steps: []model.Step{step(1, "Run npm test", model.ConclusionFailure)}}
	got := Diagnose(Input{Job: job, Log: model.JobLog{Text: log}})
	if len(got) != 1 || got[0].Tool != "jest" {
		t.Fatalf("failures = %+v", got)
	}
}

func TestDiagnoseTimedOutJob(t *testing.T) {
	t.Parallel()
	job := model.Job{ID: 6, Status: model.StatusCompleted, Conclusion: model.ConclusionTimedOut, TimeoutMinutes: 30}
	got := Diagnose(Input{Job: job})
	if len(got) != 1 || got[0].Kind != model.FailTimeout || !strings.Contains(got[0].Message, "30 minutes") {
		t.Fatalf("failures = %+v", got)
	}
}

func TestDiagnoseCancelledJobWithoutCause(t *testing.T) {
	t.Parallel()
	job := model.Job{ID: 7, Status: model.StatusCompleted, Conclusion: model.ConclusionCancelled}
	got := Diagnose(Input{Job: job})
	if len(got) != 1 || got[0].Kind != model.FailCancelled {
		t.Fatalf("failures = %+v", got)
	}
}

func TestDiagnoseCancelledStepIsNotAGenericFailure(t *testing.T) {
	t.Parallel()
	log := "##[group]Run sleep 999\n##[endgroup]\n##[error]The operation was canceled.\n"
	job := model.Job{ID: 8, Status: model.StatusCompleted, Conclusion: model.ConclusionCancelled, Steps: []model.Step{step(1, "Run sleep 999", model.ConclusionCancelled)}}
	got := Diagnose(Input{Job: job, Log: model.JobLog{Text: log}})
	if len(got) != 1 || got[0].Kind != model.FailCancelled {
		t.Fatalf("failures = %+v", got)
	}
}

func TestAnnotationsExplainJobsWithoutLogs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		msg  string
		kind string
	}{
		{"lost communication", "The hosted runner: GitHub Actions 12 lost communication with the server. Anything in your workflow that terminates the runner process, starves it for CPU/Memory, or blocks its network access can cause this error.", model.FailInfra},
		{"timeout", "The job running on runner GitHub Actions 3 has exceeded the maximum execution time of 360 minutes.", model.FailTimeout},
		{"shutdown", "The runner has received a shutdown signal.", model.FailInfra},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			job := model.Job{ID: 9, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}
			got := Diagnose(Input{Job: job, Annotations: []model.Annotation{{JobID: 9, Level: "failure", Message: tc.msg}}})
			if len(got) != 1 || got[0].Kind != tc.kind || got[0].Hint == "" {
				t.Fatalf("failures = %+v", got)
			}
		})
	}
}

func TestJobCutAtItsTimeLimitIsATimeoutAtTheStepThatRan(t *testing.T) {
	t.Parallel()
	started := t0
	cut, late := step(2, "Run test shard 1", model.ConclusionCancelled), step(3, "Upload", model.ConclusionCancelled)
	cut.StartedAt = &started
	job := model.Job{ID: 10, Status: model.StatusCompleted, Conclusion: model.ConclusionCancelled, Steps: []model.Step{step(1, "Set up job", model.ConclusionSuccess), cut, late}}
	got := Diagnose(Input{Job: job, Annotations: []model.Annotation{
		{JobID: 10, Level: "failure", Message: "The job has exceeded the maximum execution time of 20m0s"},
		{JobID: 10, Level: "failure", Message: "The operation was canceled."},
	}})
	if len(got) != 1 || got[0].Kind != model.FailTimeout || got[0].StepNumber != 2 || got[0].Title != "Job exceeded its time limit" {
		t.Fatalf("failures = %+v", got)
	}
}

func TestAnnotationDoesNotDuplicateLogFinding(t *testing.T) {
	t.Parallel()
	job := model.Job{ID: 5, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, Steps: []model.Step{step(1, "Run build", model.ConclusionFailure)}}
	log := "##[group]Run build\n##[endgroup]\nKilled\n##[error]Process completed with exit code 137.\n"
	got := Diagnose(Input{Job: job, Log: model.JobLog{Text: log}, Annotations: []model.Annotation{{Level: "failure", Message: "Process completed with exit code 137."}}})
	if len(got) != 1 || got[0].Kind != model.FailInfra {
		t.Fatalf("failures = %+v", got)
	}
}

func TestJobWithoutAnyEvidence(t *testing.T) {
	t.Parallel()
	job := model.Job{ID: 11, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}
	got := Diagnose(Input{Job: job})
	if len(got) != 1 || got[0].Kind != model.FailUnknown || got[0].Hint == "" {
		t.Fatalf("failures = %+v", got)
	}
}

func TestAStepWithoutALineInTheLogIsNamedAndNoOtherStepIsBlamed(t *testing.T) {
	t.Parallel()
	job := model.Job{ID: 11, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, Steps: []model.Step{
		step(1, "Set up job", model.ConclusionSuccess), step(2, "Lint", model.ConclusionSuccess), step(3, "Deploy", model.ConclusionFailure),
	}}
	for name, log := range map[string]string{"no log": "", "a log of the other steps": "Current runner version\n##[group]Run make lint\n##[endgroup]\nclean\n"} {
		got := Diagnose(Input{Job: job, Log: model.JobLog{Text: log}})
		if len(got) != 1 || got[0].Title != `Step "Deploy" failed` || got[0].StepNumber != 3 || got[0].LogLine != 0 {
			t.Errorf("%s: failures = %+v", name, got)
		}
	}
}

func TestJUnitFeedsDiagnosis(t *testing.T) {
	t.Parallel()
	job := model.Job{ID: 12, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}
	got := Diagnose(Input{Job: job, JUnit: [][]byte{[]byte(read(t, "junit.xml"))}})
	if len(got) != 2 || got[0].Tool != "junit" || got[0].JobID != 12 {
		t.Fatalf("failures = %+v", got)
	}
}

func TestUntrustedTextIsBounded(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 5000)
	log := "##[group]Run " + long + "\n##[endgroup]\n##[error]" + long + "\x00\x07\n"
	job := model.Job{ID: 5, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, Steps: []model.Step{step(1, long, model.ConclusionFailure)}}
	got := Diagnose(Input{Job: job, Log: model.JobLog{Text: log}})
	if len(got) != 1 {
		t.Fatalf("failures = %d", len(got))
	}
	f := got[0]
	if len(f.Title) > maxTitle+3 || len(f.Message) > 603 || strings.ContainsAny(f.Message, "\x00\x07") {
		t.Errorf("unbounded: title %d message %d", len(f.Title), len(f.Message))
	}
	for _, l := range f.Excerpt {
		if len(l) > maxLineBytes+3 {
			t.Errorf("excerpt line of %d bytes", len(l))
		}
	}
}

func flakyRun(attempt int, conclusion model.Conclusion, sha string) model.Run {
	return model.Run{
		RunRef: model.RunRef{Repo: "o/r", ID: 100, Attempt: attempt}, Workflow: "ci", SHA: sha,
		Jobs: []model.Job{{ID: int64(10 * attempt), Name: "test", Conclusion: conclusion, Status: model.StatusCompleted}},
	}
}

func failureOn(job int64, test string) model.Failure {
	return model.Failure{ID: "f:1", JobID: job, Kind: model.FailTest, Tool: "go test", Test: test, Title: test + " failed", Hint: "h"}
}

func TestMarkFlaky(t *testing.T) {
	t.Parallel()
	cur := flakyRun(1, model.ConclusionFailure, "abc")
	fs := []model.Failure{failureOn(10, "TestA")}
	laterOK := flakyRun(2, model.ConclusionSuccess, "abc")
	laterBad := flakyRun(2, model.ConclusionFailure, "abc")
	laterBad.Jobs[0].ID = 20
	otherRun := flakyRun(1, model.ConclusionSuccess, "abc")
	otherRun.ID = 99
	otherSHA := flakyRun(1, model.ConclusionSuccess, "zzz")
	otherSHA.ID = 98
	tests := []struct {
		name string
		in   FlakyInput
		want bool
	}{
		{"passed in a later attempt", FlakyInput{Run: cur, Failures: fs, Attempts: []model.Run{laterOK}}, true},
		{"later attempt failed with no diagnosis", FlakyInput{Run: cur, Failures: fs, Attempts: []model.Run{laterBad}}, false},
		{"later attempt failed on another test", FlakyInput{Run: cur, Failures: fs, Attempts: []model.Run{laterBad}, AttemptFailures: map[int][]model.Failure{2: {failureOn(20, "TestB")}}}, true},
		{"later attempt failed on the same test", FlakyInput{Run: cur, Failures: fs, Attempts: []model.Run{laterBad}, AttemptFailures: map[int][]model.Failure{2: {failureOn(20, "TestA")}}}, false},
		{"passed on the same sha in history", FlakyInput{Run: cur, Failures: fs, History: []model.Run{otherRun}}, true},
		{"passed on another sha", FlakyInput{Run: cur, Failures: fs, History: []model.Run{otherSHA}}, false},
		{"earlier attempt does not count as later", FlakyInput{Run: flakyRun(2, model.ConclusionFailure, "abc"), Failures: []model.Failure{failureOn(20, "TestA")}, Attempts: []model.Run{flakyRun(1, model.ConclusionSuccess, "abc")}}, false},
		{"nothing to compare", FlakyInput{Run: cur, Failures: fs}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := MarkFlaky(tc.in)
			if got[0].Flaky != tc.want {
				t.Fatalf("flaky = %v, want %v", got[0].Flaky, tc.want)
			}
			if tc.want && !strings.Contains(got[0].Hint, "flaky") {
				t.Errorf("hint = %q", got[0].Hint)
			}
		})
	}
}

func TestMarkFlakyDoesNotMutateInputAndSetsFirstSeen(t *testing.T) {
	t.Parallel()
	cur := flakyRun(1, model.ConclusionFailure, "abc")
	fs := []model.Failure{failureOn(10, "TestA")}
	got := MarkFlaky(FlakyInput{Run: cur, Failures: fs, Attempts: []model.Run{flakyRun(2, model.ConclusionSuccess, "abc")},
		KnownRuns: map[int64][]model.Failure{90: {failureOn(1, "TestA")}, 95: {failureOn(1, "TestA")}, 97: {failureOn(1, "TestZ")}}})
	if fs[0].Flaky || fs[0].FirstSeenRun != 0 {
		t.Errorf("input mutated: %+v", fs[0])
	}
	if got[0].FirstSeenRun != 90 || !got[0].Flaky {
		t.Errorf("got = %+v", got[0])
	}
}

func TestMarkFlakyLeavesCancelledAlone(t *testing.T) {
	t.Parallel()
	cur := flakyRun(1, model.ConclusionCancelled, "abc")
	f := model.Failure{JobID: 10, Kind: model.FailCancelled, Title: "c"}
	got := MarkFlaky(FlakyInput{Run: cur, Failures: []model.Failure{f}, Attempts: []model.Run{flakyRun(2, model.ConclusionSuccess, "abc")}})
	if got[0].Flaky {
		t.Fatal("cancelled job marked flaky")
	}
}

func TestInferred(t *testing.T) {
	t.Parallel()
	now := t0.Add(30 * time.Minute)
	run := model.Run{
		RunRef: model.RunRef{ID: 1}, Status: model.StatusQueued, CreatedAt: t0,
		Jobs: []model.Job{
			{ID: 1, Name: "a", Status: model.StatusQueued, CreatedAt: t0, Labels: []string{"ubuntu-latest"}},
			{ID: 2, Name: "b", Status: model.StatusQueued, CreatedAt: t0, Labels: []string{"self-hosted", "gpu"}},
			{ID: 3, Name: "c", Status: model.StatusQueued, CreatedAt: now.Add(-time.Minute)},
			{ID: 4, Name: "d", Status: model.StatusInProgress, CreatedAt: t0},
		},
	}
	suites := []model.CheckSuite{
		{ID: 7, App: "github-actions", Status: "queued", RunCount: 0, CreatedAt: t0},
		{ID: 8, App: "github-actions", Status: "queued", RunCount: 2, CreatedAt: t0},
		{ID: 9, App: "other-app", Status: "queued", RunCount: 0, CreatedAt: t0},
		{ID: 10, App: "github-actions", Status: "queued", RunCount: 0, CreatedAt: now.Add(-time.Minute)},
	}
	got := Inferred(run, suites, now, true)
	kinds := map[string]int{}
	for _, i := range got {
		kinds[i.Kind]++
		if !i.Inferred || i.Detail == "" || i.At.IsZero() {
			t.Errorf("bad issue %+v", i)
		}
	}
	want := map[string]int{model.DeliveryRateLimited: 1, model.DeliveryQueuedTooLong: 1, model.DeliveryRunnerOffline: 1, model.DeliveryWebhookMissing: 1}
	for k, n := range want {
		if kinds[k] != n {
			t.Errorf("%s = %d, want %d (all: %v)", k, kinds[k], n, kinds)
		}
	}
	if len(got) != 4 {
		t.Errorf("issues = %d: %+v", len(got), got)
	}
}

func TestInferredQuietForHealthyRun(t *testing.T) {
	t.Parallel()
	run := model.Run{Status: model.StatusCompleted, CreatedAt: t0, Jobs: []model.Job{{ID: 1, Status: model.StatusCompleted, CreatedAt: t0}}}
	if got := Inferred(run, nil, t0.Add(time.Hour), false); len(got) != 0 {
		t.Fatalf("issues = %+v", got)
	}
}
