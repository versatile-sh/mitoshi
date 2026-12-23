package detect_test

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const fixture = "../model/testdata/vtc-675-attempt1.run.json"

func loadRun(t *testing.T) model.Run {
	t.Helper()
	b, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var r model.Run
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func analyzeFixture(t *testing.T) model.Analysis {
	t.Helper()
	r := loadRun(t)
	return detect.Analyze(model.Input{Run: r, Now: r.ObservedAt}, detect.All())
}

func byDetector(a model.Analysis, id string) []model.Finding {
	var out []model.Finding
	for _, f := range a.Findings {
		if f.Detector == id {
			out = append(out, f)
		}
	}
	return out
}

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v +- %v", name, got, want, tol)
	}
}

func TestFixtureShardImbalance(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	got := map[string]model.Finding{}
	for _, f := range byDetector(a, "PAR001") {
		got[f.Untrusted["group"]] = f
	}
	if len(got) != 2 {
		t.Fatalf("PAR001 groups = %d, want 2", len(got))
	}
	win, ok := got["portability (windows-latest)"]
	if !ok {
		t.Fatal("windows group missing")
	}
	near(t, "windows ratio", win.Evidence["ratio"].V, 2.70, 0.01)
	near(t, "windows saved", *win.Savings.Seconds, 822-304.75, 0.01)
	mac, ok := got["portability (macos-15-intel)"]
	if !ok {
		t.Fatal("macos group missing")
	}
	near(t, "macos ratio", mac.Evidence["ratio"].V, 2.16, 0.01)
	for _, ctrl := range []string{"test-shard", "race"} {
		if _, ok := got[ctrl]; ok {
			t.Errorf("balanced group %s must not fire", ctrl)
		}
	}
	for _, f := range got {
		if f.Provisional || f.Severity != model.SeverityHigh || f.Vs == "" || f.Savings.Seconds == nil {
			t.Errorf("unexpected finding shape: %+v", f)
		}
	}
}

func TestFixtureTimeoutProximity(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	fs := byDetector(a, "REL003")
	if len(fs) != 1 {
		t.Fatalf("REL003 findings = %d, want 1", len(fs))
	}
	near(t, "duration", fs[0].Evidence["duration_s"].V, 1829, 0.5)
	near(t, "timeout", fs[0].Evidence["timeout_s"].V, 1800, 0.5)
	if fs[0].Vs != "a limit of 30 minutes" {
		t.Errorf("Vs = %q", fs[0].Vs)
	}
}

func TestFixtureCounts(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	want := map[string]int{"PAR001": 2, "PAR002": 1, "PAR004": 4, "PAR005": 1, "PAR006": 1, "SET001": 0, "CAC001": 1, "REL003": 1, "CST001": 1}
	for id, n := range want {
		if got := len(byDetector(a, id)); got != n {
			t.Errorf("%s findings = %d, want %d", id, got, n)
		}
	}
	q := byDetector(a, "PAR006")[0]
	near(t, "queue jobs", q.Evidence["jobs"].V, 10, 0)
	near(t, "queue total", q.Evidence["total_s"].V, 3307, 0.5)
	near(t, "queue worst", q.Evidence["worst_s"].V, 628, 0.5)
	jobs := map[string]float64{}
	for _, f := range byDetector(a, "PAR005") {
		jobs[f.Untrusted["step"]] = f.Evidence["jobs"].V
	}
	if len(jobs) != 1 || jobs["Build vtc from this commit"] != 10 {
		t.Errorf("duplicates = %v, want the build in 10 jobs and no step that only prepares its own machine", jobs)
	}
}

func TestFixtureTotalsAndCost(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	near(t, "wall", a.Totals.WallS, 1887, 0.5)
	if a.Totals.BilledMin["linux"] != 72 || a.Totals.BilledMin["windows"] != 23 || a.Totals.BilledMin["macos"] != 44 {
		t.Errorf("billed = %v", a.Totals.BilledMin)
	}
	if a.Totals.CostUSD == nil {
		t.Fatal("cost nil")
	}
	near(t, "cost", *a.Totals.CostUSD, 3.39, 0.005)
	if a.Totals.SavedS == nil || *a.Totals.SavedS <= 0 {
		t.Errorf("saved = %v", a.Totals.SavedS)
	}
	want := []int64{155229212236, 155229367383, 155249746937}
	if len(a.Totals.CriticalPath) != len(want) {
		t.Fatalf("critical path = %v", a.Totals.CriticalPath)
	}
	for i := range want {
		if a.Totals.CriticalPath[i] != want[i] {
			t.Errorf("critical path = %v, want %v", a.Totals.CriticalPath, want)
			break
		}
	}
	if a.Schema != model.SchemaVersion || a.Engine == "" {
		t.Errorf("schema/engine = %q/%q", a.Schema, a.Engine)
	}
}

func TestCoverageSkipsWithoutSamplesAndHistory(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	reasons := map[string]string{}
	for _, s := range a.Coverage.Skipped {
		reasons[s.ID] = s.Reason
	}
	for _, id := range []string{"RES001", "RES002", "RES003", "RES004"} {
		if reasons[id] != "nothing was measured on the machines" {
			t.Errorf("%s reason = %q", id, reasons[id])
		}
		if len(byDetector(a, id)) != 0 {
			t.Errorf("%s must not produce findings", id)
		}
	}
	if reasons["REG001"] != "there is no earlier run to compare with" {
		t.Errorf("REG001 reason = %q", reasons["REG001"])
	}
	if len(a.Coverage.Sources) != 1 || a.Coverage.Sources[0] != "jobs" {
		t.Errorf("sources = %v", a.Coverage.Sources)
	}
}

func TestAnalyzeDeterministic(t *testing.T) {
	t.Parallel()
	r := loadRun(t)
	in := model.Input{Run: r, Now: r.ObservedAt}
	a, err := json.Marshal(detect.Analyze(in, detect.All()))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(detect.Analyze(in, detect.All()))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Error("two analyses of the same input differ")
	}
}

func TestFindingIDStable(t *testing.T) {
	t.Parallel()
	a, b := analyzeFixture(t), analyzeFixture(t)
	seen := map[string]bool{}
	for _, f := range a.Findings {
		if seen[f.ID] {
			t.Errorf("duplicate finding id %s", f.ID)
		}
		seen[f.ID] = true
	}
	for i := range a.Findings {
		if a.Findings[i].ID != b.Findings[i].ID {
			t.Fatalf("ids differ at %d", i)
		}
	}
}

func TestResolveFillsZeroFields(t *testing.T) {
	t.Parallel()
	c := detect.Resolve(model.Config{ShardRatio: 2, PricePerMinute: map[string]float64{"linux": 0}})
	d := detect.DefaultConfig()
	if c.ShardRatio != 2 || c.ShardMinGapS != d.ShardMinGapS || c.HistoryRuns != 10 {
		t.Errorf("resolved = %+v", c)
	}
	if len(c.PricePerMinute) != 1 || c.PricePerMinute["linux"] != 0 {
		t.Errorf("prices = %v", c.PricePerMinute)
	}
}

func TestBudgetRaisesCostSeverity(t *testing.T) {
	t.Parallel()
	r := loadRun(t)
	a := detect.Analyze(model.Input{Run: r, Now: r.ObservedAt, Config: model.Config{BudgetUSD: 1}}, detect.All())
	f := byDetector(a, "CST001")
	if len(f) != 1 || f[0].Severity != model.SeverityMedium {
		t.Fatalf("CST001 = %+v", f)
	}
	b := detect.Analyze(model.Input{Run: r, Now: r.ObservedAt}, detect.All())
	if byDetector(b, "CST001")[0].Severity != model.SeverityInfo {
		t.Error("without budget CST001 must be info")
	}
}

func TestRunningRunIsProvisional(t *testing.T) {
	t.Parallel()
	r := loadRun(t)
	r.Status = model.StatusInProgress
	r.CompletedAt = nil
	now := r.CreatedAt.Add(10 * time.Minute)
	a := detect.Analyze(model.Input{Run: r, Now: now}, detect.All())
	if len(a.Findings) == 0 {
		t.Fatal("no findings")
	}
	for _, f := range a.Findings {
		if !f.Provisional {
			t.Fatalf("%s must be provisional", f.ID)
		}
		if f.Confidence == "high" {
			t.Fatalf("%s confidence must not be high while provisional", f.ID)
		}
	}
}

var t0 = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func at(sec int) *time.Time {
	v := t0.Add(time.Duration(sec) * time.Second)
	return &v
}

func syntheticRun() model.Run {
	step := func(n int, name string, from, to int) model.Step {
		return model.Step{Number: n, Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: at(from), CompletedAt: at(to)}
	}
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted,
		CreatedAt: t0, ObservedAt: *at(60), CompletedAt: at(60),
		Jobs: []model.Job{{
			ID: 10, Name: "build", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, OS: "linux",
			CreatedAt: t0, StartedAt: at(0), CompletedAt: at(60),
			Steps: []model.Step{step(1, "Burn", 0, 20), step(2, "Alloc", 20, 40), step(3, "Calm", 40, 60)},
		}},
	}
}

func syntheticSamples() []model.Sample {
	const total = 16 << 30
	var out []model.Sample
	for i := 0; i < 30; i++ {
		s := model.Sample{
			JobID: 10, Seq: int64(i), T: t0.Add(time.Duration(2*i+1) * time.Second), Cores: 4,
			CPUPct: 20, MemTotal: total, MemUsed: 3 << 30, MemAvailable: 13 << 30,
		}
		switch {
		case i < 10:
			s.CPUPct, s.PSICPU = 98, 30
		case i < 20:
			s.MemUsed, s.PSIMemory = 15<<30+total/32, 15
		}
		out = append(out, s)
	}
	return out
}

func TestResourceDetectorsMapSamplesToSteps(t *testing.T) {
	t.Parallel()
	run := syntheticRun()
	a := detect.Analyze(model.Input{Run: run, Now: run.ObservedAt, Samples: map[int64][]model.Sample{10: syntheticSamples()}}, detect.All())
	cpu, mem := byDetector(a, "RES002"), byDetector(a, "RES003")
	if len(cpu) != 1 || cpu[0].Step != 1 {
		t.Fatalf("RES002 = %+v", cpu)
	}
	if len(mem) != 1 || mem[0].Step != 2 {
		t.Fatalf("RES003 = %+v", mem)
	}
	near(t, "hot samples", cpu[0].Evidence["hot_samples"].V, 10, 0)
	if mem[0].Severity != model.SeverityMedium {
		t.Errorf("memory severity = %s", mem[0].Severity)
	}
	for _, id := range []string{"RES001", "RES004"} {
		if n := len(byDetector(a, id)); n != 0 {
			t.Errorf("%s findings = %d, want 0", id, n)
		}
	}
	for _, f := range a.Findings {
		if f.Detector[:3] == "RES" && f.Step == 3 {
			t.Errorf("calm step produced %s", f.ID)
		}
	}
	for _, s := range a.Coverage.Skipped {
		if s.ID[:3] == "RES" {
			t.Errorf("%s skipped with samples present", s.ID)
		}
	}
}

func TestOOMKillIsCriticalOnItsStep(t *testing.T) {
	t.Parallel()
	run := syntheticRun()
	samples := syntheticSamples()
	for i := 20; i < 30; i++ {
		samples[i].OOMKills = 1
	}
	for i := 10; i < 20; i++ {
		samples[i].MemUsed = 3 << 30
		samples[i].PSIMemory = 0
	}
	samples[25].OOMKills = 2
	a := detect.Analyze(model.Input{Run: run, Now: run.ObservedAt, Samples: map[int64][]model.Sample{10: samples}}, detect.All())
	mem := byDetector(a, "RES003")
	if len(mem) != 1 || mem[0].Step != 3 || mem[0].Severity != model.SeverityCritical {
		t.Fatalf("RES003 = %+v", mem)
	}
}

func TestIdleRunnerAndIOBound(t *testing.T) {
	t.Parallel()
	run := syntheticRun()
	run.Jobs[0].CompletedAt = at(300)
	run.Jobs[0].Steps[2].CompletedAt = at(300)
	run.CompletedAt = at(300)
	run.ObservedAt = *at(300)
	var samples []model.Sample
	for i := 0; i < 40; i++ {
		s := model.Sample{JobID: 10, Seq: int64(i), T: t0.Add(time.Duration(5*i+1) * time.Second), Cores: 8, CPUPct: 5, MemTotal: 16 << 30, MemUsed: 1 << 30}
		if i >= 4 && i < 8 {
			s.CPUIOWait, s.DiskReadBps = 40, 1e6
		}
		samples = append(samples, s)
	}
	a := detect.Analyze(model.Input{Run: run, Now: run.ObservedAt, Samples: map[int64][]model.Sample{10: samples}}, detect.All())
	if n := len(byDetector(a, "RES001")); n != 1 {
		t.Errorf("RES001 = %d, want 1", n)
	}
	io := byDetector(a, "RES004")
	if len(io) != 1 || io[0].Step != 2 {
		t.Errorf("RES004 = %+v", io)
	}
}

func histRun(i int, jobS float64) model.Run {
	start := t0.Add(-time.Duration(100-i) * time.Hour)
	end := start.Add(time.Duration(jobS * float64(time.Second)))
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: int64(1000 + i), Attempt: 1}, Workflow: "ci",
		Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: start, CompletedAt: &end,
		Jobs: []model.Job{{
			ID: int64(2000 + i), Name: "build", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: start, StartedAt: &start, CompletedAt: &end,
			Steps: []model.Step{{Number: 1, Name: "compile", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &start, CompletedAt: &end}},
		}},
	}
}

func regInput(cur float64, hist []float64) model.Input {
	run := model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, CreatedAt: t0,
		Jobs: []model.Job{{
			ID: 10, Name: "build", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: t0, StartedAt: at(0), CompletedAt: at(int(cur)),
			Steps: []model.Step{{Number: 1, Name: "compile", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: at(0), CompletedAt: at(int(cur))}},
		}},
		ObservedAt: *at(int(cur)), CompletedAt: at(int(cur)),
	}
	in := model.Input{Run: run, Now: run.ObservedAt}
	for i, h := range hist {
		in.History = append(in.History, histRun(i, h))
	}
	return in
}

func TestRegressionVerdicts(t *testing.T) {
	t.Parallel()
	steady := []float64{58, 60, 62, 59, 61, 60}
	tests := []struct {
		name string
		cur  float64
		hist []float64
		want int
	}{
		{"worse", 100, steady, 2},
		{"same", 62, steady, 0},
		{"better", 40, steady, 0},
		{"small relative gain", 70, steady, 0},
		{"too little history", 100, steady[:4], 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := detect.Analyze(regInput(tt.cur, tt.hist), detect.All())
			fs := byDetector(a, "REG001")
			if len(fs) != tt.want {
				t.Fatalf("REG001 = %d, want %d: %+v", len(fs), tt.want, fs)
			}
			for _, f := range fs {
				near(t, "median", f.Evidence["median_s"].V, 60, 0.01)
				if f.Confidence != "medium" || f.Baseline == nil || f.Baseline.N != 6 {
					t.Errorf("shape = %+v", f)
				}
			}
		})
	}
}

func TestASlowdownSaysBothTimesInPlainWords(t *testing.T) {
	t.Parallel()
	fs := byDetector(detect.Analyze(regInput(100, []float64{58, 60, 62, 59, 61, 60}), detect.All()), "REG001")
	if len(fs) == 0 {
		t.Fatal("no finding for a job that took 100 s and usually takes 60 s")
	}
	for _, f := range fs {
		if f.Title != "Took 1m 40s, usually 1m 00s" || f.Happened != "That is 40s more, 67% longer than usual. Usual is the middle one of 6 earlier runs (median)." || f.Vs != "usual: the middle one of 6 earlier runs" || f.Savings.Method != "back to the usual time" {
			t.Errorf("title %q, happened %q, against %q, saving %q", f.Title, f.Happened, f.Vs, f.Savings.Method)
		}
	}
}

func TestASlowdownNeedsSecondsAsWellAsAShare(t *testing.T) {
	t.Parallel()
	short := []float64{1, 1, 2, 1, 1, 1}
	if fs := byDetector(detect.Analyze(regInput(20, short), detect.All()), "REG001"); len(fs) != 0 {
		t.Errorf("a step that grew from 1 s to 20 s is reported: %+v", fs)
	}
	if fs := byDetector(detect.Analyze(regInput(47, short), detect.All()), "REG001"); len(fs) == 0 {
		t.Error("a step that grew from 1 s to 47 s is not reported")
	}
}

func TestTheTimeLostSaysHowSevereASlowdownIs(t *testing.T) {
	t.Parallel()
	own := map[string]map[string]float64{"REG001": {"high_s": 40, "medium_pct": 20}}
	tests := []struct {
		usual, now float64
		set        map[string]map[string]float64
		want       string
	}{
		{usual: 2, now: 47, want: model.SeverityMedium},
		{usual: 1500, now: 2100, want: model.SeverityHigh},
		{usual: 1500, now: 1799, want: model.SeverityMedium},
		{usual: 60, now: 120, want: model.SeverityHigh},
		{usual: 60, now: 119, want: model.SeverityMedium},
		{usual: 40, now: 60, want: model.SeverityMedium},
		{usual: 41, now: 61, want: model.SeverityLow},
		{usual: 700, now: 820, want: model.SeverityMedium},
		{usual: 700, now: 819, want: model.SeverityLow},
		{usual: 2, now: 47, set: own, want: model.SeverityHigh},
		{usual: 100, now: 125, set: own, want: model.SeverityMedium},
	}
	for _, tt := range tests {
		cfg, err := detect.ApplyThresholds(detect.DefaultConfig(), tt.set)
		if err != nil {
			t.Fatal(err)
		}
		in := regInput(tt.now, slices.Repeat([]float64{tt.usual}, 6))
		in.Config = cfg
		fs := byDetector(detect.Analyze(in, detect.All()), "REG001")
		if len(fs) == 0 {
			t.Errorf("%v s after %v s is not reported", tt.now, tt.usual)
		}
		for _, f := range fs {
			if f.Severity != tt.want {
				t.Errorf("%v s after %v s is %s with %v, want %s", tt.now, tt.usual, f.Severity, tt.set, tt.want)
			}
		}
	}
}

func TestRegressionPermutationTest(t *testing.T) {
	t.Parallel()
	rising := make([]float64, 15)
	for i := range rising {
		rising[i] = float64(56 + i)
	}
	fs := byDetector(detect.Analyze(regInput(100, rising), detect.All()), "REG001")
	if len(fs) != 2 {
		t.Fatalf("REG001 = %d, want 2", len(fs))
	}
	for _, f := range fs {
		near(t, "p", f.Evidence["p"].V, 1.0/3003, 1e-9)
		near(t, "p_holm", f.Evidence["p_holm"].V, 2.0/3003, 1e-9)
		if f.Confidence != "high" {
			t.Errorf("confidence = %s", f.Confidence)
		}
	}
	flat := make([]float64, 15)
	for i := range flat {
		flat[i] = 60
	}
	if n := len(byDetector(detect.Analyze(regInput(100, flat), detect.All()), "REG001")); n != 0 {
		t.Errorf("insignificant shift fired %d findings", n)
	}
}

func TestCriticalPathSkipsCycles(t *testing.T) {
	t.Parallel()
	same := t0
	run := model.Run{Jobs: []model.Job{
		{ID: 1, Name: "a", StartedAt: &same, CompletedAt: &same},
		{ID: 2, Name: "b", StartedAt: &same, CompletedAt: &same},
	}}
	if p := detect.CriticalPath(run); len(p) != 2 {
		t.Errorf("path = %v", p)
	}
	if p := detect.CriticalPath(model.Run{}); p != nil {
		t.Errorf("empty run path = %v", p)
	}
}

func TestDominantStepAggregatesPerRootCause(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	fs := byDetector(a, "PAR004")
	if len(fs) != 4 {
		t.Fatalf("PAR004 findings = %d, want 4", len(fs))
	}
	seen := map[string]bool{}
	for _, f := range fs {
		if seen[f.ID] {
			t.Errorf("duplicate finding id %s", f.ID)
		}
		seen[f.ID] = true
		if f.Evidence["step_s"].V < detect.DominantStepMinS {
			t.Errorf("step below the minimum: %+v", f.Evidence)
		}
	}
	for _, f := range fs {
		if strings.HasPrefix(f.Untrusted["step"], "Run race shard") {
			near(t, "race jobs", f.Evidence["jobs"].V, 6, 0)
			if !strings.Contains(f.Untrusted["jobs"], "race (5)") {
				t.Errorf("job list = %q", f.Untrusted["jobs"])
			}
		}
	}
}

func dominantRun(steps ...float64) model.Run {
	start := t0
	var jobs []model.Job
	for i, sd := range steps {
		end := start.Add(time.Duration(sd+10) * time.Second)
		sEnd := start.Add(time.Duration(sd) * time.Second)
		jobs = append(jobs, model.Job{
			ID: int64(i + 1), Name: "test (" + itoaT(i) + ")", Group: "test", Index: i,
			Status: model.StatusCompleted, StartedAt: &start, CompletedAt: &end,
			Steps: []model.Step{{Number: 1, Name: "Run shard " + itoaT(i), StartedAt: &start, CompletedAt: &sEnd}},
		})
	}
	return model.Run{Status: model.StatusCompleted, Jobs: jobs, ObservedAt: start.Add(time.Hour)}
}

func itoaT(i int) string { return string(rune('0' + i)) }

func TestDominantStepSkipsTrivialAndMerges(t *testing.T) {
	t.Parallel()
	run := dominantRun(100, 100, 100)
	if got := byDetector(detect.Analyze(model.Input{Run: run, Now: run.ObservedAt}, detect.All()), "PAR004"); len(got) != 0 {
		t.Errorf("steps under the minimum fired: %d findings", len(got))
	}
	run = dominantRun(200, 300, 400)
	got := byDetector(detect.Analyze(model.Input{Run: run, Now: run.ObservedAt}, detect.All()), "PAR004")
	if len(got) != 1 {
		t.Fatalf("findings = %d, want 1", len(got))
	}
	near(t, "jobs", got[0].Evidence["jobs"].V, 3, 0)
	near(t, "worst", got[0].Evidence["step_s"].V, 400, 0)
	near(t, "total", got[0].Evidence["total_step_s"].V, 900, 0)
}

func TestDominantStepOffTheLongestPathComesLastAndSavesMachineTimeOnly(t *testing.T) {
	t.Parallel()
	for _, longest := range []int{0, 1, 2} {
		seconds := []float64{200, 200, 200}
		seconds[longest] = 500
		run := dominantRun(seconds...)
		for i := range run.Jobs {
			run.Jobs[i].Name, run.Jobs[i].Group = []string{"unit", "api", "browser"}[i], ""
		}
		got := byDetector(detect.Analyze(model.Input{Run: run, Now: run.ObservedAt}, detect.All()), "PAR004")
		if len(got) != 3 {
			t.Fatalf("findings = %d, want 3", len(got))
		}
		if got[0].JobID != run.Jobs[longest].ID || got[0].Action.Kind != "split_step" || got[0].Evidence["path_jobs"].V != 1 {
			t.Errorf("first = job %d, %s, %v, want job %d", got[0].JobID, got[0].Action.Kind, got[0].Evidence["path_jobs"], run.Jobs[longest].ID)
		}
		for _, f := range got[1:] {
			if f.Action.Kind != "speed_up_step" || !strings.HasSuffix(f.Happened, "Even with a faster step the run would end at the same time, because this job is not among those that decide its end.") {
				t.Errorf("job %d: %s, %q", f.JobID, f.Action.Kind, f.Happened)
			}
		}
	}
}

func TestCacheCostAggregatesAndSkipsMisclassifiedBuild(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	fs := byDetector(a, "CAC001")
	if len(fs) != 1 {
		t.Fatalf("CAC001 findings = %d, want 1", len(fs))
	}
	near(t, "jobs", fs[0].Evidence["jobs"].V, 2, 0)
	near(t, "total", fs[0].Evidence["total_step_s"].V, 68, 0.5)
	if !strings.Contains(fs[0].Untrusted["jobs"], "deps (true)") || !strings.Contains(fs[0].Untrusted["jobs"], "deps (false)") {
		t.Errorf("jobs = %q", fs[0].Untrusted["jobs"])
	}
}

func TestTimeoutProximityWithoutReportedTimeout(t *testing.T) {
	t.Parallel()
	start := t0
	end := start.Add(1829 * time.Second)
	run := model.Run{Status: model.StatusCompleted, ObservedAt: end, Jobs: []model.Job{
		{ID: 1, Name: "portability (macos-15-intel, darwin, 3, 0)", Status: model.StatusCompleted, Conclusion: model.ConclusionTimedOut, StartedAt: &start, CompletedAt: &end},
		{ID: 2, Name: "fast", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &start, CompletedAt: &end},
	}}
	got := byDetector(detect.Analyze(model.Input{Run: run, Now: end}, detect.All()), "REL003")
	if len(got) != 1 || got[0].JobID != 1 || got[0].Severity != model.SeverityHigh {
		t.Fatalf("REL003 = %+v", got)
	}
	near(t, "ratio", got[0].Evidence["ratio"].V, 1, 0)
	run.Jobs[0].Conclusion = model.ConclusionSuccess
	if got := byDetector(detect.Analyze(model.Input{Run: run, Now: end}, detect.All()), "REL003"); len(got) != 0 {
		t.Errorf("a job well under the 360 min default fired: %d", len(got))
	}
}

func TestShardSetsAreJobsSplitIntoParts(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		names []string
		want  []string
	}{
		"number and total":              {[]string{"e2e (1, 3)", "e2e (2, 3)", "e2e (3, 3)"}, []string{"e2e"}},
		"total and number from 0":       {[]string{"port (mac, 2, 0)", "port (mac, 2, 1)"}, []string{"port (mac)"}},
		"number of total":               {[]string{"layout (1/2)", "layout (2/2)"}, []string{"layout"}},
		"one split for each browser":    {[]string{"e2e (firefox, 1)", "e2e (chromium, 1)", "e2e (firefox, 2)", "e2e (chromium, 2)"}, []string{"e2e (chromium)", "e2e (firefox)"}},
		"versions are no parts":         {[]string{"test (18)", "test (20)"}, nil},
		"versions in a row":             {[]string{"test (21)", "test (22)"}, nil},
		"the same number twice":         {[]string{"e2e (5)", "e2e (5)"}, nil},
		"names without a number":        {[]string{"build (linux)", "build (macos)"}, nil},
		"a job that is not one of many": {[]string{"e2e (1)"}, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			end := t0.Add(time.Minute)
			run := model.Run{Status: model.StatusCompleted, ObservedAt: end}
			for i, n := range tt.names {
				j := model.Job{ID: int64(i + 1), Name: n, Status: model.StatusCompleted, StartedAt: &t0, CompletedAt: &end}
				j.Group, j.Index = model.PartOf(n)
				run.Jobs = append(run.Jobs, j)
			}
			var got []string
			for _, s := range detect.ShardSets(run, end, detect.DefaultConfig()) {
				got = append(got, s.Group)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("split jobs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAPartThatDidNotStartLeavesItsJobSplit(t *testing.T) {
	t.Parallel()
	end := t0.Add(time.Minute)
	run := model.Run{Status: model.StatusInProgress, ObservedAt: end}
	for i := range 3 {
		j := model.Job{ID: int64(i + 1), Name: "e2e (" + itoaT(i+1) + ")", Group: "e2e", Index: i + 1, Status: model.StatusInProgress, StartedAt: &t0}
		if i == 1 {
			j.Status, j.StartedAt = model.StatusQueued, nil
		}
		run.Jobs = append(run.Jobs, j)
	}
	sets := detect.ShardSets(run, end, detect.DefaultConfig())
	if len(sets) != 1 || !slices.Equal(sets[0].JobIDs, []int64{1, 3}) {
		t.Fatalf("split jobs = %+v, want one with the jobs 1 and 3", sets)
	}
}

func TestShardSetsUseLatestAttemptOnly(t *testing.T) {
	t.Parallel()
	mk := func(id int64, idx int, s float64) model.Job {
		st := t0
		en := st.Add(time.Duration(s) * time.Second)
		return model.Job{ID: id, Name: "portability (macos, " + itoaT(idx) + ")", Group: "portability (macos)", Index: idx, Status: model.StatusCompleted, StartedAt: &st, CompletedAt: &en}
	}
	run := model.Run{RunRef: model.RunRef{Attempt: 2}, Status: model.StatusCompleted, ObservedAt: t0.Add(time.Hour), Jobs: []model.Job{
		mk(1, 0, 1829), mk(2, 1, 490), mk(3, 2, 217),
		mk(12, 2, 217), mk(11, 1, 490), mk(10, 0, 1456),
	}}
	sets := detect.ShardSets(run, run.ObservedAt, detect.DefaultConfig())
	if len(sets) != 1 || len(sets[0].JobIDs) != 3 {
		t.Fatalf("sets = %+v", sets)
	}
	near(t, "ratio", sets[0].Ratio, 1456/((1456.0+490+217)/3), 0.001)
	want := []int64{10, 11, 12}
	for i, id := range sets[0].JobIDs {
		if id != want[i] {
			t.Fatalf("job order = %v, want %v", sets[0].JobIDs, want)
		}
	}
}
