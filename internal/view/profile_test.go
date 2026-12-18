package view_test

import (
	"testing"

	"github.com/versatile-sh/versatile-actions/internal/model"
	"github.com/versatile-sh/versatile-actions/internal/view"
)

func TestGroupProc(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"compile": "go build: compile", "link": "go build: link", "asm": "go build: asm", "vet": "go build: vet",
		"pkg.test": "go test binary", "node": "node", "jest-worker": "node: test workers", "vitest": "node: test workers",
		"buildkitd": "docker buildkit", "dockerd": "docker", "python3.12": "python", "pytest": "python", "rustc": "rustc", "": "unknown",
	} {
		if got := view.GroupProc(in); got != want {
			t.Errorf("GroupProc(%q) = %q, want %q", in, got, want)
		}
	}
}

func profileSamples() []model.Sample {
	mk := func(sec int, procs []model.Proc, tasks []model.Task) model.Sample {
		s := model.Sample{JobID: 10, Seq: int64(sec), T: *at(sec), Cores: 4, CPUPct: 50, MemTotal: 8 << 30, MemUsed: 2 << 30, Top: procs}
		if tasks != nil {
			s.Progress = &model.TestProgress{Runner: "go test", Tasks: tasks}
		}
		return s
	}
	return []model.Sample{
		mk(0, nil, nil),
		mk(2, []model.Proc{{Name: "compile", CPUPct: 200, RSS: 100}, {Name: "link", CPUPct: 100, RSS: 50, IOReadBps: 10, IOWriteBps: 20}}, nil),
		mk(4, []model.Proc{{Name: "compile", CPUPct: 100, RSS: 300}}, []model.Task{{Name: "m/a", Kind: model.TaskPackage, DurationS: 1.5, Status: "pass"}, {Name: "m/a TestX", Kind: model.TaskTest, DurationS: 3, Status: "fail"}}),
	}
}

func completedInput() model.Input {
	run := model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted,
		Conclusion: model.ConclusionFailure, CreatedAt: t0, CompletedAt: at(6),
		Jobs: []model.Job{{
			ID: 10, Name: "build", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CreatedAt: t0, StartedAt: at(0), CompletedAt: at(6),
			Steps: []model.Step{
				{Number: 1, Name: "go build", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: at(1), CompletedAt: at(5)},
				{Number: 2, Name: "go test", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, StartedAt: at(5), CompletedAt: at(6)},
			},
		}},
	}
	return model.Input{Run: run, Samples: map[int64][]model.Sample{10: profileSamples()}, Now: *at(6)}
}

func TestStepProfileAggregatesProcessGroupsAndTasks(t *testing.T) {
	t.Parallel()
	v := view.Build(completedInput(), nil)
	sv := v.Jobs[0].StepViews[0]
	if sv.Profile == nil || len(sv.Profile.Procs) == 0 {
		t.Fatalf("no profile: %+v", sv)
	}
	compile := sv.Profile.Procs[0]
	if compile.Name != "go build: compile" || compile.CmdShort != "compile" {
		t.Fatalf("top group = %+v", compile)
	}
	near(t, "compile cpu_s", compile.CPUS, 2*2+1*2, 1e-9)
	if compile.RSSPeak != 300 {
		t.Errorf("rss_peak = %d", compile.RSSPeak)
	}
	near(t, "cpu_share_pct", compile.CPUSharePct, 6/(4*0.5*4)*100, 1e-6)
	var link *model.ProcProfile
	for i := range sv.Profile.Procs {
		if sv.Profile.Procs[i].Name == "go build: link" {
			link = &sv.Profile.Procs[i]
		}
	}
	if link == nil || link.IORead != 20 || link.IOWrite != 40 {
		t.Fatalf("link = %+v", link)
	}
	if len(sv.Profile.Tasks) != 2 {
		t.Errorf("tasks = %+v", sv.Profile.Tasks)
	}
	if sv.CPUAvg != 50 || sv.MemPeak != 2<<30 || sv.MemAvgPct != 25 {
		t.Errorf("stats: cpu %v mem %v avg %v", sv.CPUAvg, sv.MemPeak, sv.MemAvgPct)
	}
}

func TestStepProfileTasksSortedSlowestFirst(t *testing.T) {
	t.Parallel()
	in := completedInput()
	in.Run.Jobs[0].Steps[0].CompletedAt = at(5)
	in.Run.Jobs[0].Steps[1].StartedAt = at(3)
	v := view.Build(in, nil)
	tasks := v.Jobs[0].StepViews[1].Profile.Tasks
	if len(tasks) != 2 || tasks[0].Name != "m/a TestX" || tasks[0].Status != "fail" || tasks[1].Kind != model.TaskPackage {
		t.Fatalf("tasks = %+v", tasks)
	}
}

func TestStepProfileOtherAndTopEight(t *testing.T) {
	t.Parallel()
	in := completedInput()
	var procs []model.Proc
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		procs = append(procs, model.Proc{Name: n, CPUPct: 10})
	}
	in.Samples[10] = []model.Sample{
		{JobID: 10, T: *at(0), Cores: 4, CPUPct: 80, MemTotal: 1},
		{JobID: 10, Seq: 1, T: *at(2), Cores: 4, CPUPct: 80, MemTotal: 1, Top: procs},
	}
	in.Run.Jobs[0].Steps[0].StartedAt = at(1)
	in.Run.Jobs[0].Steps[0].CompletedAt = at(3)
	rows := view.Build(in, nil).Jobs[0].StepViews[0].Profile.Procs
	if len(rows) != 9 || rows[8].Name != "other" || rows[8].CPUS <= 0 {
		t.Fatalf("rows = %+v", rows)
	}
	var share float64
	for _, r := range rows {
		share += r.CPUSharePct
	}
	near(t, "shares sum", share, 100, 1e-6)
}

func TestStepWithoutSamplesHasNoProfile(t *testing.T) {
	t.Parallel()
	in := completedInput()
	in.Samples = nil
	sv := view.Build(in, nil).Jobs[0].StepViews[0]
	if sv.Profile != nil || sv.Footprint != nil {
		t.Fatalf("got %+v", sv)
	}
	if sv.Findings == nil {
		t.Fatal("findings must be an empty list, not null")
	}
}

func TestStepFindingsMapByJobAndStep(t *testing.T) {
	t.Parallel()
	fs := []model.Finding{
		{ID: "dominant-step:build/2", JobID: 10, Step: 2},
		{ID: "job-level", JobID: 10},
		{ID: "other-job", JobID: 11, Step: 2},
	}
	v := view.Build(completedInput(), fs)
	steps := v.Jobs[0].StepViews
	if len(steps[0].Findings) != 0 || len(steps[1].Findings) != 1 || steps[1].Findings[0] != "dominant-step:build/2" {
		t.Fatalf("findings: %+v %+v", steps[0].Findings, steps[1].Findings)
	}
}
