package view_test

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/view"
)

var t0 = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func at(sec int) *time.Time {
	v := t0.Add(time.Duration(sec) * time.Second)
	return &v
}

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v +- %v", name, got, want, tol)
	}
}

func loadFixture(t *testing.T) model.Run {
	t.Helper()
	b, err := os.ReadFile("../model/testdata/vtc-675-attempt1.run.json")
	if err != nil {
		t.Fatal(err)
	}
	var r model.Run
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func histRun(i int, jobS, stepS float64) model.Run {
	start := t0.Add(-time.Duration(100-i) * time.Hour)
	jobEnd := start.Add(time.Duration(jobS * float64(time.Second)))
	stepEnd := start.Add(time.Duration(stepS * float64(time.Second)))
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: int64(1000 + i), Attempt: 1}, Workflow: "ci",
		Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: start, CompletedAt: &jobEnd,
		Jobs: []model.Job{{
			ID: int64(2000 + i), Name: "build", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: start, StartedAt: &start, CompletedAt: &jobEnd,
			Steps: []model.Step{{Number: 1, Name: "compile", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &start, CompletedAt: &stepEnd}},
		}},
	}
}

func runningInput(elapsed int, hist []model.Run, samples []model.Sample) model.Input {
	run := model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusInProgress, CreatedAt: t0,
		Jobs: []model.Job{{
			ID: 10, Name: "build", Status: model.StatusInProgress, CreatedAt: t0, StartedAt: at(0),
			Steps: []model.Step{{Number: 1, Name: "compile", Status: model.StatusInProgress, StartedAt: at(0)}},
		}},
	}
	in := model.Input{Run: run, History: hist, Now: *at(elapsed)}
	if samples != nil {
		in.Samples = map[int64][]model.Sample{10: samples}
	}
	return in
}

func specs(done, total, carried int) []model.Sample {
	return []model.Sample{{JobID: 10, T: *at(40), Progress: &model.TestProgress{Runner: model.E2ECypress, Done: done, Total: total, Carried: carried}}}
}

func TestProgressLevels(t *testing.T) {
	t.Parallel()
	hist := []model.Run{histRun(0, 120, 100), histRun(1, 120, 100), histRun(2, 120, 100)}
	measured := []model.Sample{{JobID: 10, T: *at(49), Progress: &model.TestProgress{Runner: "go", Done: 20, Total: 100}}, {JobID: 10, T: *at(50), Progress: &model.TestProgress{Runner: "go", Done: 25, Total: 100}}}
	tests := []struct {
		name    string
		in      model.Input
		level   string
		pct     float64
		eta     float64
		jobETAS float64
	}{
		{"measured wins over history", runningInput(50, hist, measured), model.ProgressMeasured, 25, 150, 70},
		{"estimated from history", runningInput(40, hist, nil), model.ProgressEstimated, 40, 60, 80},
		{"indeterminate without either", runningInput(40, nil, nil), model.ProgressIndeterminate, 0, 0, 0},
		{"estimate is capped below 100", runningInput(500, hist, nil), model.ProgressEstimated, 99, 0, 0},
		{"specs of a browser suite", runningInput(50, hist, specs(4, 12, 0)), model.ProgressMeasured, 33.33, 100, 70},
		{"specs of an earlier attempt took no time now", runningInput(50, hist, specs(11, 14, 10)), model.ProgressMeasured, 25, 150, 70},
		{"only specs of an earlier attempt yet", runningInput(40, hist, specs(10, 14, 10)), model.ProgressEstimated, 40, 60, 80},
		{"every spec came from an earlier attempt", runningInput(40, hist, specs(14, 14, 14)), model.ProgressEstimated, 40, 60, 80},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			v := view.Build(tt.in, nil)
			p := v.Jobs[0].StepViews[0].Progress
			if p == nil || p.Level != tt.level {
				t.Fatalf("progress = %+v, want level %s", p, tt.level)
			}
			near(t, "pct", p.Pct, tt.pct, 0.01)
			near(t, "eta", p.ETAS, tt.eta, 0.01)
			if p.Basis == "" {
				t.Error("basis is empty")
			}
			near(t, "run eta", v.ETAS, tt.jobETAS, 0.01)
		})
	}
}

func TestCompletedStepsAreDone(t *testing.T) {
	t.Parallel()
	in := runningInput(60, nil, nil)
	in.Run.Jobs[0].Steps[0].Status = model.StatusCompleted
	in.Run.Jobs[0].Steps[0].CompletedAt = at(30)
	v := view.Build(in, nil)
	sv := v.Jobs[0].StepViews[0]
	if sv.Progress.Level != model.ProgressDone || sv.Progress.Pct != 100 {
		t.Errorf("progress = %+v", sv.Progress)
	}
	near(t, "pct of job", sv.PctOfJob, 50, 0.01)
	if sv.Kind != "build" {
		t.Errorf("kind = %s", sv.Kind)
	}
}

func TestTrendVerdicts(t *testing.T) {
	t.Parallel()
	steady := []model.Run{histRun(0, 100, 50), histRun(1, 100, 50), histRun(2, 100, 50)}
	tests := []struct {
		name string
		cur  int
		hist []model.Run
		want string
	}{
		{"worse", 130, steady, model.TrendWorse},
		{"better", 70, steady, model.TrendBetter},
		{"same within band", 105, steady, model.TrendSame},
		{"big percent but under ten seconds", 29, []model.Run{histRun(0, 20, 5), histRun(1, 20, 5), histRun(2, 20, 5)}, model.TrendSame},
		{"unknown under three points", 130, steady[:2], model.TrendUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := runningInput(tt.cur, tt.hist, nil)
			in.Run.Jobs[0].Status = model.StatusCompleted
			in.Run.Jobs[0].Conclusion = model.ConclusionSuccess
			in.Run.Jobs[0].CompletedAt = at(tt.cur)
			v := view.Build(in, nil)
			tr := v.Jobs[0].Trend
			if tr == nil || tr.Verdict != tt.want {
				t.Fatalf("trend = %+v, want %s", tr, tt.want)
			}
			if tt.want == model.TrendWorse {
				near(t, "p50", tr.P50S, 100, 0.01)
				near(t, "delta", tr.DeltaS, 30, 0.01)
				near(t, "delta pct", tr.DeltaPct, 30, 0.01)
			}
		})
	}
}

func TestAnAttemptThatRanOnlySomeJobsIsNotComparedWithWholeRuns(t *testing.T) {
	t.Parallel()
	job := func(id int64, name string, started, ended int) model.Job {
		return model.Job{ID: id, Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, RunnerName: "r", CreatedAt: *at(1001), StartedAt: at(started), CompletedAt: at(ended)}
	}
	for name, c := range map[string]struct {
		build model.Job
		told  bool
	}{
		"only the tests ran again": {job(10, "build", 0, 100), false},
		"every job ran again":      {job(10, "build", 1002, 1100), true},
	} {
		run := model.Run{
			RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 2}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
			CreatedAt: t0, StartedAt: at(1000), CompletedAt: at(1130), Jobs: []model.Job{c.build, job(11, "test", 1002, 1130)},
		}
		run.MarkJobs()
		v := view.Build(model.Input{Run: run, Now: *at(1200), History: []model.Run{histRun(0, 100, 50), histRun(1, 100, 50), histRun(2, 100, 50)}}, nil)
		if (v.Trend != nil) != c.told {
			t.Errorf("%s: trend of the run = %+v", name, v.Trend)
		}
	}
}

func TestFootprintAndSaturationPerStep(t *testing.T) {
	t.Parallel()
	in := runningInput(60, nil, nil)
	j := &in.Run.Jobs[0]
	j.Status, j.Conclusion, j.CompletedAt = model.StatusCompleted, model.ConclusionSuccess, at(60)
	j.Steps = []model.Step{
		{Number: 1, Name: "Burn", Status: model.StatusCompleted, StartedAt: at(0), CompletedAt: at(30)},
		{Number: 2, Name: "Calm", Status: model.StatusCompleted, StartedAt: at(30), CompletedAt: at(60)},
	}
	var samples []model.Sample
	for i := 0; i < 30; i++ {
		s := model.Sample{JobID: 10, Seq: int64(i), T: *at(2*i + 1), Cores: 4, CPUPct: 10, MemTotal: 8 << 30, MemUsed: 1 << 30}
		if i < 15 {
			s.CPUPct = 99
		}
		samples = append(samples, s)
	}
	in.Samples = map[int64][]model.Sample{10: samples}
	v := view.Build(in, nil)
	if !v.HasSample || v.Jobs[0].Footprint == nil {
		t.Fatal("footprint missing")
	}
	burn, calm := v.Jobs[0].StepViews[0].Footprint, v.Jobs[0].StepViews[1].Footprint
	if burn.Saturation != "cpu" || calm.Saturation != "" {
		t.Errorf("saturation = %q / %q", burn.Saturation, calm.Saturation)
	}
	near(t, "burn cpu avg", burn.CPUAvg, 99, 0.01)
	near(t, "calm cpu avg", calm.CPUAvg, 10, 0.01)
	if burn.Samples != 15 || calm.Samples != 15 {
		t.Errorf("samples = %d / %d", burn.Samples, calm.Samples)
	}
}

func TestFixtureView(t *testing.T) {
	t.Parallel()
	r := loadFixture(t)
	v := view.Build(model.Input{Run: r, Now: r.ObservedAt}, nil)
	if len(v.Jobs) != 28 {
		t.Fatalf("jobs = %d", len(v.Jobs))
	}
	near(t, "elapsed", v.ElapsedS, 1887, 0.5)
	if v.HasSample || v.ETAS != 0 || !v.At.Equal(r.ObservedAt) {
		t.Errorf("run fields = %v %v %v", v.HasSample, v.ETAS, v.At)
	}
	if v.Trend == nil || v.Trend.Verdict != model.TrendUnknown {
		t.Errorf("run trend = %+v", v.Trend)
	}
	critical := 0
	for _, jv := range v.Jobs {
		if jv.Critical {
			critical++
		}
		if jv.Progress == nil || jv.Progress.Level != model.ProgressDone {
			t.Errorf("job %s progress = %+v", jv.Name, jv.Progress)
		}
	}
	if critical != 3 {
		t.Errorf("critical jobs = %d, want 3", critical)
	}
	byGroup := map[string]model.ShardSet{}
	for _, s := range v.Shards {
		byGroup[s.Group] = s
	}
	if len(byGroup) != 4 {
		t.Fatalf("shard sets = %d, want 4", len(byGroup))
	}
	near(t, "windows ratio", byGroup["portability (windows-latest)"].Ratio, 2.70, 0.01)
	near(t, "macos ratio", byGroup["portability (macos-15-intel)"].Ratio, 2.16, 0.01)
	if byGroup["portability (windows-latest)"].Balanced || byGroup["portability (macos-15-intel)"].Balanced {
		t.Error("imbalanced groups reported balanced")
	}
	if !byGroup["test-shard"].Balanced || !byGroup["race"].Balanced {
		t.Error("control groups reported imbalanced")
	}
	near(t, "windows ideal", byGroup["portability (windows-latest)"].IdealS, 304.75, 0.01)
	if byGroup["race"].CV <= 0 {
		t.Error("cv must be positive")
	}
	total := 0
	for _, jv := range v.Jobs {
		total += jv.BilledMin
	}
	if total != 139 {
		t.Errorf("billed minutes = %d, want 139", total)
	}
}

func TestBuildDeterministic(t *testing.T) {
	t.Parallel()
	r := loadFixture(t)
	in := model.Input{Run: r, Now: r.ObservedAt}
	a, err := json.Marshal(view.Build(in, nil))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(view.Build(in, nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Error("two builds of the same input differ")
	}
}

func TestMarkedSamplesAttributeToTheirStepAcrossABoundary(t *testing.T) {
	t.Parallel()
	in := runningInput(60, nil, nil)
	j := &in.Run.Jobs[0]
	j.Status, j.Conclusion, j.CompletedAt = model.StatusCompleted, model.ConclusionSuccess, at(60)
	j.Steps = []model.Step{
		{Number: 1, Name: "Burn", Status: model.StatusCompleted, StartedAt: at(0), CompletedAt: at(30)},
		{Number: 2, Name: "Calm", Status: model.StatusCompleted, StartedAt: at(30), CompletedAt: at(60)},
	}
	var samples []model.Sample
	for i := 0; i < 30; i++ {
		s := model.Sample{JobID: 10, Seq: int64(i), T: *at(2*i + 1), Cores: 4, CPUPct: 10, MemTotal: 8 << 30, MemUsed: 1 << 30, Step: "Calm"}
		if i < 20 {
			s.CPUPct, s.Step = 99, "Burn"
		}
		samples = append(samples, s)
	}
	in.Samples = map[int64][]model.Sample{10: samples}
	v := view.Build(in, nil)
	burn, calm := v.Jobs[0].StepViews[0].Footprint, v.Jobs[0].StepViews[1].Footprint
	if burn.Samples != 20 || calm.Samples != 10 {
		t.Fatalf("samples = %d / %d, want 20 / 10", burn.Samples, calm.Samples)
	}
	near(t, "burn cpu avg", burn.CPUAvg, 99, 0.01)
	near(t, "calm cpu avg", calm.CPUAvg, 10, 0.01)
}

func TestSamplesWithoutAMarkKeepTimestampAttribution(t *testing.T) {
	t.Parallel()
	in := runningInput(60, nil, nil)
	j := &in.Run.Jobs[0]
	j.Steps = []model.Step{
		{Number: 1, Name: "same", Status: model.StatusCompleted, StartedAt: at(0), CompletedAt: at(30)},
		{Number: 2, Name: "same", Status: model.StatusCompleted, StartedAt: at(30), CompletedAt: at(60)},
	}
	var samples []model.Sample
	for i := 0; i < 30; i++ {
		samples = append(samples, model.Sample{JobID: 10, Seq: int64(i), T: *at(2*i + 1), CPUPct: 10, MemTotal: 8 << 30, MemUsed: 1 << 30, Step: "same"})
	}
	in.Samples = map[int64][]model.Sample{10: samples}
	v := view.Build(in, nil)
	if a, b := v.Jobs[0].StepViews[0].Footprint, v.Jobs[0].StepViews[1].Footprint; a.Samples != 15 || b.Samples != 15 {
		t.Fatalf("duplicate names must fall back to timestamps: %d / %d", a.Samples, b.Samples)
	}
}
