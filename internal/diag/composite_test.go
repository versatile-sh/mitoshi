package diag

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func lhciJob() model.Job {
	return model.Job{
		ID: 20, Name: "lighthouse-portal", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure,
		Steps: []model.Step{
			step(1, "Set up job", model.ConclusionSuccess),
			step(7, "Run actions/setup-node@v4", model.ConclusionSuccess),
			step(8, "Run ./.github/actions/lhci", model.ConclusionFailure),
			step(9, "Run ./.github/actions/lhci", model.ConclusionSuccess),
			step(23, "Complete job", model.ConclusionSuccess),
		},
	}
}

func TestSplitKeepsCompositeActionInOneSegment(t *testing.T) {
	t.Parallel()
	segs := Split(read(t, "composite-lhci.log"), 0, lhciJob().Steps)
	var failed *Segment
	for i := range segs {
		if segs[i].Failed {
			failed = &segs[i]
		}
	}
	if failed == nil || failed.Step != 8 {
		t.Fatalf("segments = %+v", segs)
	}
	last := failed.Lines[len(failed.Lines)-2]
	if !strings.HasPrefix(last, "##[error]Process completed") {
		t.Errorf("failed segment ends with %q", last)
	}
}

func TestDiagnoseCompositeStepQuotesTheCause(t *testing.T) {
	t.Parallel()
	got := Diagnose(Input{Job: lhciJob(), Log: model.JobLog{Text: read(t, "composite-lhci.log")}})
	if len(got) != 1 {
		t.Fatalf("failures = %+v", got)
	}
	f := got[0]
	if f.StepNumber != 8 || !strings.Contains(f.Message, "categories.performance failure for minScore assertion") {
		t.Errorf("step %d message %q", f.StepNumber, f.Message)
	}
	joined := strings.Join(f.Excerpt, "\n")
	for _, want := range []string{"✘", "Assertion failed", "##[error]Process completed with exit code 1"} {
		if !strings.Contains(joined, want) {
			t.Errorf("excerpt lacks %q:\n%s", want, joined)
		}
	}
	for _, l := range f.Excerpt {
		if strings.HasPrefix(l, "##[group]") || strings.Contains(l, "\x1b") {
			t.Errorf("excerpt line %q", l)
		}
	}
	if !strings.Contains(f.Title, "exit code 1") {
		t.Errorf("title %q", f.Title)
	}
}

func TestGenericFailureSignals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		lines   []string
		message string
	}{
		{"cross mark", []string{"a", "  ✘  rule failed", "##[error]Process completed with exit code 1."}, "✘  rule failed"},
		{"heavy cross", []string{"✖ 3 problems", "##[error]Process completed with exit code 2."}, "✖ 3 problems"},
		{"assertion failed", []string{"Assertion failed. Exiting", "##[error]Process completed with exit code 1."}, "Assertion failed. Exiting"},
		{"assertion error", []string{"AssertionError: x != y", "##[error]Process completed with exit code 1."}, "AssertionError: x != y"},
		{"fail line", []string{"FAIL src/a.test.ts", "##[error]Process completed with exit code 1."}, "FAIL src/a.test.ts"},
		{"error colon", []string{"Error: boom", "##[error]Process completed with exit code 1."}, "Error: boom"},
		{"earlier error annotation", []string{"##[error]a job finished as failure", "##[error]Process completed with exit code 1."}, "a job finished as failure"},
		{"passing output", []string{"all good", "ok  pkg 0.1s", "##[error]Process completed with exit code 1."}, "Process completed with exit code 1."},
		{"inline word", []string{"no FAILures here, Terror: none", "##[error]Process completed with exit code 1."}, "Process completed with exit code 1."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			seg := Segment{Step: 2, Name: "Run x", First: 1, Lines: append([]string{"##[group]Run x", "##[endgroup]"}, c.lines...)}
			f := genericFailure(seg)
			if f.Message != c.message {
				t.Errorf("message = %q, want %q", f.Message, c.message)
			}
			if !strings.Contains(f.Title, "exit code") {
				t.Errorf("title = %q", f.Title)
			}
		})
	}
}

func TestGenericFailureWithoutErrorLineUsesTheLastSignal(t *testing.T) {
	t.Parallel()
	seg := Segment{Step: 2, Name: "Run x", First: 1, Lines: []string{"##[group]Run x", "##[endgroup]", "work", "✘ rule failed", "tail"}}
	f := genericFailure(seg)
	if f.Message != "✘ rule failed" || f.LogLine != 4 {
		t.Errorf("message %q line %d", f.Message, f.LogLine)
	}
}

func TestCompositeGateSortsAfterTheRootCause(t *testing.T) {
	t.Parallel()
	lh := lhciJob()
	gate := model.Job{
		ID: 21, Name: "ci-ok", Needs: []string{"lighthouse-portal"}, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure,
		Steps: []model.Step{
			step(1, "Set up job", model.ConclusionSuccess),
			step(2, "every job succeeded", model.ConclusionFailure),
			step(3, "Complete job", model.ConclusionSuccess),
		},
	}
	run := model.Run{Jobs: []model.Job{gate, lh}}
	var fs []model.Failure
	fs = append(fs, Diagnose(Input{Job: gate, Log: model.JobLog{Text: read(t, "composite-gate.log")}})...)
	fs = append(fs, Diagnose(Input{Job: lh, Log: model.JobLog{Text: read(t, "composite-lhci.log")}})...)
	got := Refine(RefineInput{Run: run, Failures: fs})
	if len(got) != 2 || got[0].JobID != 20 || got[1].Kind != model.FailGate || got[1].JobID != 21 {
		t.Fatalf("refined = %+v", got)
	}
	if len(got[1].Upstream) != 1 || got[1].Upstream[0] != got[0].ID {
		t.Errorf("upstream = %v", got[1].Upstream)
	}
}
