package tui

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func diagState(t *testing.T) state {
	t.Helper()
	s := runState(t)
	s.view.Diagnosis = &model.Diagnosis{Failures: []model.Failure{
		{ID: "a", Kind: model.FailTest, Title: "TestBatch fails", File: "sched/batch_test.go", Line: 42, Hint: "pin the seed", Count: 3, JobIDs: []int64{1, 2, 3}},
		{ID: "b", Kind: model.FailLint, Title: "unused variable", File: "cmd/main.go", Line: 7, Hint: "remove it"},
	}}
	return s
}

func TestRenderRunDiagnosisPane(t *testing.T) {
	t.Parallel()
	s := diagState(t)
	s.pane = paneDiagnosis
	out := renderRun(s, 140, 80)
	checkBox(t, out, 140, 80)
	for _, want := range []string{"why it failed (2)", "test", "TestBatch fails", "sched/batch_test.go:42", "in 3 jobs", "hint: pin the seed"} {
		if !strings.Contains(out, want) {
			t.Errorf("diagnosis lacks %q", want)
		}
	}
	keys(&s, "j")
	if out := renderRun(s, 140, 80); !strings.Contains(out, "hint: remove it") {
		t.Errorf("selection did not move the hint")
	}
}

func TestRenderRunDiagnosisEmptyStates(t *testing.T) {
	t.Parallel()
	red := runState(t)
	green := runState(t)
	green.view.Jobs = green.view.Jobs[:3]
	for want, s := range map[string]state{"the log of the red job could not be read": red, "no job of this run failed": green} {
		for name, d := range map[string]*model.Diagnosis{"nil": nil, "empty": {}} {
			s.view.Diagnosis = d
			if out := renderRun(s, 100, 80); !strings.Contains(out, want) {
				t.Errorf("%s diagnosis does not say %q:\n%s", name, want, out)
			}
		}
	}
}

func TestRenderRunProfileTopProcesses(t *testing.T) {
	t.Parallel()
	s := runState(t)
	job := &s.view.Jobs[s.job]
	job.StepViews[0].Profile = &model.StepProfile{Procs: []model.ProcProfile{
		{Name: "go build", CmdShort: "compile", CPUSharePct: 61, RSSPeak: 512 << 20},
		{Name: "node workers", CmdShort: "node", CPUSharePct: 22, RSSPeak: 2 << 30},
	}}
	out := renderRun(s, 140, 80)
	for _, want := range []string{"profile · top processes", "go build 61% 512M", "node workers 22% 2G"} {
		if !strings.Contains(out, want) {
			t.Errorf("profile lacks %q:\n%s", want, out)
		}
	}
	checkBox(t, renderRun(s, 60, 24), 60, 24)
}

func TestFmtBytes(t *testing.T) {
	t.Parallel()
	for in, want := range map[uint64]string{0: "0B", 1023: "1023B", 2048: "2K", 3 << 20: "3M", 5 << 30: "5G"} {
		if got := fmtBytes(in); got != want {
			t.Errorf("fmtBytes(%d) = %q, want %q", in, got, want)
		}
	}
}
