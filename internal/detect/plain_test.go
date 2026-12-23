package detect_test

import (
	"cmp"
	"regexp"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const longestTitle = 70

var (
	notPlain   = regexp.MustCompile(`(?i)\b(?:imbalance|unbalanced|shards?|matrix|mean|median|p95|percentile|saturated|pressure|samples?|consecutive|siblings?|labels?|runner time|wall time|regression)\b|\d(?:\.\d+)?x\b`)
	inBrackets = regexp.MustCompile(`\([^()]*\)`)
	rawSeconds = regexp.MustCompile(`\b\d{3,}(?:\.\d+)? ?s\b`)
)

func readsPlainly(t *testing.T, where, said string) {
	t.Helper()
	if word := notPlain.FindString(inBrackets.ReplaceAllString(said, "")); word != "" {
		t.Errorf("%s says %q outside brackets: %q", where, word, said)
	}
	if raw := rawSeconds.FindString(said); raw != "" {
		t.Errorf("%s says %s, not minutes: %q", where, raw, said)
	}
}

func readsWhole(t *testing.T, where string, f model.Finding) {
	t.Helper()
	if n := utf8.RuneCountInString(f.Title); n == 0 || n > longestTitle || f.Happened == "" || f.Action.Text == "" {
		t.Errorf("%s: %s has a title of %d characters, or says nothing of what happened or what to do: %+v", where, f.Detector, n, f)
	}
	for part, said := range map[string]string{"title": f.Title, "happened": f.Happened, "advice": f.Action.Text, "against": f.Vs, "saving": f.Savings.Method, "rule": f.Rule} {
		readsPlainly(t, where+", "+f.Detector+", "+part, said)
	}
}

func partOf(id int64, name string, created, from, to int, steps ...model.Step) model.Job {
	group, index := model.PartOf(name)
	return model.Job{
		ID: id, Name: name, Group: group, Index: index, OS: "linux", Labels: []string{"ubuntu-latest"}, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
		CreatedAt: *at(created), StartedAt: at(from), CompletedAt: at(to), Steps: steps,
	}
}

func inputOf(end int, jobs ...model.Job) model.Input {
	return model.Input{Now: *at(end), Run: model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
		CreatedAt: t0, ObservedAt: *at(end), CompletedAt: at(end), Jobs: jobs,
	}}
}

func goesOn(in model.Input) model.Input {
	in.Run.Status, in.Run.Conclusion, in.Run.CompletedAt = model.StatusInProgress, "", nil
	for i := range in.Run.Jobs {
		j := &in.Run.Jobs[i]
		j.Status, j.Conclusion, j.CompletedAt = model.StatusInProgress, "", nil
		if len(j.Steps) > 0 {
			s := &j.Steps[len(j.Steps)-1]
			s.Status, s.Conclusion, s.CompletedAt = model.StatusInProgress, "", nil
		}
	}
	return in
}

func waitsOf(seconds ...int) model.Input {
	var jobs []model.Job
	for i, s := range seconds {
		jobs = append(jobs, partOf(int64(i+1), "job "+itoaT(i), 0, s, s+30))
	}
	return inputOf(900, jobs...)
}

func measured(jobs int, set func(*model.Sample)) model.Input {
	in := inputOf(400)
	in.Samples = map[int64][]model.Sample{}
	for id := int64(1); id <= int64(jobs); id++ {
		in.Run.Jobs = append(in.Run.Jobs, partOf(id, "part "+itoaT(int(id)), 0, 0, 400, mkStep(1, "Work", 0, 400, model.ConclusionSuccess)))
		for i := range 20 {
			s := model.Sample{JobID: id, Seq: int64(i), T: t0.Add(time.Duration(20*i+1) * time.Second), Cores: 8, CPUPct: 40, MemTotal: 16 << 30, MemUsed: 1 << 30}
			if i >= 5 && i < 15 {
				set(&s)
			}
			in.Samples[id] = append(in.Samples[id], s)
		}
	}
	return in
}

func everyKindOfRun(t *testing.T) map[string]model.Input {
	t.Helper()
	fixture := loadRun(t)
	split := func() model.Input {
		return inputOf(700, partOf(1, "unit (1)", 0, 5, 205, mkStep(1, "Test", 5, 200, model.ConclusionSuccess)), partOf(2, "unit (2)", 0, 5, 700, mkStep(1, "Test", 5, 690, model.ConclusionSuccess)))
	}
	limited := func(limit, took int, c model.Conclusion) model.Input {
		j := partOf(1, "slow", 0, 0, took)
		j.TimeoutMinutes, j.Conclusion = limit, c
		return inputOf(took, j)
	}
	out := map[string]model.Input{
		"a run of many jobs":          {Run: fixture, Now: fixture.ObservedAt},
		"the same run on its way":     goesOn(model.Input{Run: loadRun(t), Now: fixture.CreatedAt.Add(20 * time.Minute)}),
		"two parts":                   split(),
		"two parts on their way":      goesOn(split()),
		"parts that decide nothing":   inputOf(2000, append(split().Run.Jobs, partOf(3, "slow", 0, 0, 2000, mkStep(1, "Test", 0, 1000, model.ConclusionSuccess)))...),
		"one job that waited":         waitsOf(200),
		"jobs that all waited long":   waitsOf(400, 400, 400),
		"jobs of which some waited":   waitsOf(5, 10, 400),
		"tools before the work":       inputOf(300, partOf(1, "build", 0, 0, 300, mkStep(1, "Setup Go", 0, 120, model.ConclusionSuccess))),
		"a cache in two jobs":         inputOf(300, partOf(1, "a", 0, 0, 100, mkStep(1, "Restore cache", 0, 40, model.ConclusionSuccess)), partOf(2, "a (2)", 0, 0, 100, mkStep(1, "Restore cache", 0, 60, model.ConclusionSuccess))),
		"a job near its limit":        limited(10, 580, model.ConclusionSuccess),
		"a job over its limit":        limited(10, 600, model.ConclusionTimedOut),
		"a job near an unnamed limit": limited(0, 21000, model.ConclusionSuccess),
		"a job over an unnamed limit": limited(0, 21600, model.ConclusionTimedOut),
		"a job that got slower":       regInput(451, []float64{290, 293, 295, 291, 296, 294}),
		"a job that got much slower":  regInput(451, []float64{29, 29.3, 29.5, 29.1, 29.6, 29.4, 29.2, 29.7, 29.8, 29.9}),
		"a job that is slower so far": goesOn(regInput(451, []float64{29, 29.3, 29.5, 29.1, 29.6, 29.4})),
		"an idle machine":             measured(1, func(s *model.Sample) { s.CPUPct = 1 }),
		"a full processor":            measured(1, func(s *model.Sample) { s.CPUPct = 99 }),
		"full processors":             measured(3, func(s *model.Sample) { s.CPUPct = 99 }),
		"a full memory":               measured(2, func(s *model.Sample) { s.MemUsed = 15<<30 + 1<<29 }),
		"work that waits for memory":  measured(1, func(s *model.Sample) { s.PSIMemory = 40 }),
		"a stopped process":           measured(1, func(s *model.Sample) { s.OOMKills = 1 }),
		"stopped processes":           measured(1, func(s *model.Sample) { s.OOMKills = 3 }),
		"a busy disk":                 measured(1, func(s *model.Sample) { s.PSIIO = 45 }),
		"a processor behind a disk":   measured(2, func(s *model.Sample) { s.CPUIOWait = 45 }),
	}
	budget := model.Input{Run: loadRun(t), Now: fixture.ObservedAt, Config: model.Config{BudgetUSD: 0.5}}
	out["a run over its budget"] = budget
	idle := out["an idle machine"]
	for id := range idle.Samples {
		for i := range idle.Samples[id] {
			idle.Samples[id][i].CPUPct = 4
		}
	}
	var hints []model.VTCHint
	for _, kind := range []string{"slow-tests", "slow-package", "dominant-test", "setup-heavy", "serial-package", "wait-bound", "shard-imbalance", "of tomorrow"} {
		hints = append(hints, model.VTCHint{Kind: kind, Subject: "ex/a", ImpactMS: 341000}, model.VTCHint{Kind: kind, Subject: "ex/b"})
	}
	out["hints of vtc"] = model.Input{Run: inputOf(10).Run, Now: *at(10), VTC: []model.VTCRun{{WallMS: 500000, Hints: hints[:8]}}}
	out["more hints of vtc"] = model.Input{Run: inputOf(10).Run, Now: *at(10), VTC: []model.VTCRun{{WallMS: 500000, Hints: hints[8:]}}}
	d := &model.Diagnosis{}
	for i, kind := range []string{model.FailTest, model.FailLint, model.FailBuild, model.FailInfra, model.FailDependency, model.FailPermission, model.FailTest} {
		d.Failures = append(d.Failures, fail("f:"+itoaT(i), kind, i == 6))
	}
	since := diagInput(nil).Now.Add(-25 * time.Minute)
	for _, kind := range []string{model.DeliveryWebhookFailed, model.DeliveryWebhookMissing, model.DeliveryQueuedTooLong, model.DeliveryRunnerOffline} {
		d.Delivery = append(d.Delivery, model.DeliveryIssue{Kind: kind, Detail: "ubuntu-latest", At: since})
	}
	out["failures and deliveries"] = diagInput(d)
	twice := &model.Diagnosis{Delivery: append(d.Delivery, d.Delivery...)}
	out["deliveries that failed twice"] = diagInput(twice)
	none := diagInput(twice)
	none.Run.Jobs = nil
	out["a run without jobs"] = none
	return out
}

func TestEveryFindingIsSaidInPlainWords(t *testing.T) {
	t.Parallel()
	seen := map[string]int{}
	for where, in := range everyKindOfRun(t) {
		for _, f := range detect.Analyze(in, detect.All()).Findings {
			seen[f.Detector]++
			readsWhole(t, where, f)
		}
	}
	for _, d := range detect.Describe() {
		if seen[d.ID] == 0 {
			t.Errorf("no run of this test makes %s say something", d.ID)
		}
		readsPlainly(t, d.ID, d.Name)
		readsPlainly(t, d.ID, d.Summary)
		readsPlainly(t, d.ID, d.Fixed)
		for _, n := range d.Thresholds {
			readsPlainly(t, d.ID+"."+n.Key, n.Label)
			readsPlainly(t, d.ID+"."+n.Key, n.Help)
		}
	}
	r := ruleRun()
	for _, spec := range []detect.RuleSpec{{StepName: "Docker", Numeric: map[string]string{"duration_s": ">120"}}, {JobName: "build", Conclusion: []string{"failure"}}} {
		for _, f := range compile(t, spec).Detect(model.Input{Run: r, Now: r.ObservedAt}) {
			readsWhole(t, "a rule of the team", f)
		}
	}
	for _, f := range externalDetector(t, "garbage", 5*time.Second).Detect(model.Input{Run: r, Now: r.ObservedAt}) {
		readsWhole(t, "a program without an answer", f)
	}
}

func TestOneFindingNamesEveryJobWithABusyMachineTheWorstFirst(t *testing.T) {
	t.Parallel()
	for detector, set := range map[string]struct{ hot, worst func(*model.Sample) }{
		"RES002": {func(s *model.Sample) { s.CPUPct = 99 }, func(s *model.Sample) { s.CPUPct = 99 }},
		"RES003": {func(s *model.Sample) { s.MemUsed = 15 << 30 }, func(s *model.Sample) { s.MemUsed = 15<<30 + 1<<29 }},
		"RES004": {func(s *model.Sample) { s.PSIIO = 45 }, func(s *model.Sample) { s.PSIIO = 70 }},
	} {
		in := measured(3, set.hot)
		for i := range in.Samples[3][5:16] {
			set.worst(&in.Samples[3][5+i])
		}
		fs := byDetector(detect.Analyze(in, detect.All()), detector)
		if len(fs) != 1 {
			t.Fatalf("%s says it %d times: %+v", detector, len(fs), fs)
		}
		f := fs[0]
		if f.Target != "run" || f.Evidence["jobs"].V != 3 || f.Untrusted["jobs"] != "part 3, part 1, part 2" || f.JobID != 3 || f.Step != 1 || f.Evidence["hot_s"].V != 220 {
			t.Errorf("%s = %+v", detector, f)
		}
	}
}

func TestAFindingSaysWhereItIs(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		f    model.Finding
		want string
	}{
		"a job and its step":   {model.Finding{Target: "build/2", Untrusted: map[string]string{"job": "build", "step": "Compile"}}, "build › Compile"},
		"several jobs":         {model.Finding{Target: "run", Untrusted: map[string]string{"job": "a", "jobs": "a, b", "step": "Compile"}}, "a, b › Compile"},
		"the slowest of a set": {model.Finding{Target: "unit", Untrusted: map[string]string{"group": "unit", "slowest_job": "unit (2)"}}, "unit (2)"},
		"a chain":              {model.Finding{Target: "run", Untrusted: map[string]string{"path": "Install > Build > Browser tests"}}, "Install, then Build, then Browser tests"},
		"a file":               {model.Finding{Target: "unit/f:1", Untrusted: map[string]string{"job": "unit", "file": "a_test.go"}}, "unit › a_test.go"},
		"the whole run":        {model.Finding{Target: "run"}, ""},
		"a delivery":           {model.Finding{Target: "webhook_failed", Untrusted: map[string]string{"detail": "push answered with HTTP 502"}}, ""},
		"only a target":        {model.Finding{Target: "build"}, "build"},
	} {
		if got := detect.Place(c.f); got != cmp.Or(c.want, "") {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
