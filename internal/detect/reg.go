package detect

import (
	"math"
	"math/bits"
	"sort"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// RegressionID is the id of the detector of what ran slower than usual.
const RegressionID = "REG001"

const (
	regMinHistory  = 5
	regTestHistory = 15
	regTestRecent  = 5
	regAlpha       = 0.05
)

type histPoint struct {
	t time.Time
	v float64
}

type regTarget struct {
	job      model.Job
	step     *model.Step
	cur      float64
	hist     []histPoint
	med      float64
	p        float64
	padj     float64
	tested   bool
	gatePass bool
}

type regression struct{}

func (regression) ID() string { return RegressionID }

func (regression) Needs() []string { return []string{"jobs", "history"} }

func comparableRuns(in model.Input) []model.Run {
	var out []model.Run
	for _, hr := range in.History {
		if hr.Status != model.StatusCompleted || hr.RunRef == in.Run.RunRef {
			continue
		}
		if in.Run.Workflow != "" && hr.Workflow != "" && hr.Workflow != in.Run.Workflow {
			continue
		}
		out = append(out, hr)
	}
	return out
}

func historyIndex(in model.Input) (jobs, steps map[string][]histPoint) {
	jobs, steps = map[string][]histPoint{}, map[string][]histPoint{}
	for _, hr := range comparableRuns(in) {
		seenJob := map[string]bool{}
		for _, j := range hr.Jobs {
			if j.Status != model.StatusCompleted || j.Conclusion != model.ConclusionSuccess || seenJob[j.Name] {
				continue
			}
			seenJob[j.Name] = true
			if d := span(j.StartedAt, j.CompletedAt, time.Time{}); d > 0 {
				jobs[j.Name] = append(jobs[j.Name], histPoint{hr.CreatedAt, d})
			}
			seenStep := map[string]bool{}
			for _, s := range j.Steps {
				if s.Status != model.StatusCompleted || s.Conclusion != model.ConclusionSuccess || seenStep[s.Name] {
					continue
				}
				seenStep[s.Name] = true
				if d := StepDurationS(s, time.Time{}); d > 0 {
					k := j.Name + "\x00" + s.Name
					steps[k] = append(steps[k], histPoint{hr.CreatedAt, d})
				}
			}
		}
	}
	for _, m := range []map[string][]histPoint{jobs, steps} {
		for k := range m {
			v := m[k]
			sort.SliceStable(v, func(a, b int) bool { return v[a].t.Before(v[b].t) })
		}
	}
	return jobs, steps
}

var recentPicks = sync.OnceValue(func() []uint16 {
	var picks []uint16
	for mask := range 1 << regTestHistory {
		if bits.OnesCount(uint(mask)) == regTestRecent {
			picks = append(picks, uint16(mask))
		}
	}
	return picks
})

func subsetSums(sums, series []float64) {
	for mask := 1; mask < len(sums); mask++ {
		sums[mask] = sums[mask&(mask-1)] + series[bits.TrailingZeros(uint(mask))]
	}
}

func permutationP(series []float64) float64 {
	const split = 8
	var low [1 << split]float64
	var high [1 << (regTestHistory - split)]float64
	subsetSums(low[:], series[:split])
	subsetSums(high[:], series[split:])
	all := low[len(low)-1] + high[len(high)-1]
	obs := mean(series[regTestHistory-regTestRecent:]) - mean(series[:regTestHistory-regTestRecent])
	picks, hits := recentPicks(), 0
	for _, pick := range picks {
		recent := low[pick&(1<<split-1)] + high[pick>>split]
		if recent/regTestRecent-(all-recent)/(regTestHistory-regTestRecent) >= obs-1e-9 {
			hits++
		}
	}
	return float64(hits) / float64(len(picks))
}

func holm(ts []*regTarget) {
	var tested []*regTarget
	for _, t := range ts {
		if t.tested {
			tested = append(tested, t)
		}
	}
	sort.SliceStable(tested, func(a, b int) bool { return tested[a].p < tested[b].p })
	running := 0.0
	for i, t := range tested {
		running = math.Max(running, float64(len(tested)-i)*t.p)
		t.padj = math.Min(1, running)
	}
}

func (regression) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	jobHist, stepHist := historyIndex(in)
	var targets []*regTarget
	consider := func(j model.Job, s *model.Step, cur float64, hist []histPoint) {
		if len(hist) < regMinHistory || cur <= 0 {
			return
		}
		vals := make([]float64, len(hist))
		for i, h := range hist {
			vals[i] = h.v
		}
		t := &regTarget{job: j, step: s, cur: cur, hist: hist, med: Median(vals)}
		delta := cur - t.med
		t.gatePass = t.med > 0 && delta >= cfg.RegressionMinS && delta/t.med*100 >= cfg.RegressionPct
		if len(hist) >= regTestHistory {
			series := append(append([]float64(nil), vals...), cur)
			t.p = permutationP(series[len(series)-regTestHistory:])
			t.tested = true
		}
		targets = append(targets, t)
	}
	for _, j := range in.Run.Ran() {
		if j.StartedAt == nil || skippedJob(j) || j.Conclusion == model.ConclusionCancelled {
			continue
		}
		consider(j, nil, JobDurationS(j, now), jobHist[j.Name])
		for i := range j.Steps {
			s := j.Steps[i]
			if s.StartedAt == nil || s.Conclusion == model.ConclusionSkipped || s.Conclusion == model.ConclusionCancelled {
				continue
			}
			consider(j, &s, StepDurationS(s, now), stepHist[j.Name+"\x00"+s.Name])
		}
	}
	holm(targets)
	var out []model.Finding
	for _, t := range targets {
		if !t.gatePass || (t.tested && t.padj >= regAlpha) {
			continue
		}
		out = append(out, regFinding(in, t))
	}
	return out
}

type regLimit struct {
	severity           string
	lost, pct, atLeast float64
}

func regLimits(cfg model.Config) []regLimit {
	out := make([]regLimit, 0, 2)
	for _, sev := range []string{model.SeverityHigh, model.SeverityMedium} {
		set := func(key string) float64 {
			return Param(cfg, RegressionID, sev+key, extraDefaults[RegressionID+"."+sev+key])
		}
		out = append(out, regLimit{severity: sev, lost: set("_s"), pct: set("_pct"), atLeast: set("_pct_s")})
	}
	return out
}

func regSeverity(cfg model.Config, lost, pct float64) string {
	for _, l := range regLimits(cfg) {
		if lost >= l.lost || (pct >= l.pct && lost >= l.atLeast) {
			return l.severity
		}
	}
	return model.SeverityLow
}

func regFinding(in model.Input, t *regTarget) model.Finding {
	delta := t.cur - t.med
	pct := delta / t.med * 100
	conf, kind, target := "medium", "job", jobTarget(t.job)
	if t.tested {
		conf = "high"
	}
	if t.step != nil {
		kind, target = "step", stepTarget(t.job, *t.step)
	}
	title := "Took " + dur(t.cur)
	if t.step == nil && !finished(t.job) || t.step != nil && t.step.Status != model.StatusCompleted {
		title = "Takes " + dur(t.cur) + " so far"
	}
	usual := "the middle one of " + itoa(len(t.hist)) + " earlier runs"
	f := newFinding(in, RegressionID, target, title+", usually "+dur(t.med), regSeverity(in.Config, delta, pct), conf)
	f.JobID = t.job.ID
	f.Happened = "That is " + dur(delta) + " more, " + longerThan(t.cur/t.med, "usual") + ". Usual is " + usual + " (median)."
	f.Vs = "usual: " + usual
	f.Evidence["current_s"] = metric(t.cur, "s")
	f.Evidence["median_s"] = metric(t.med, "s")
	f.Evidence["delta_s"] = metric(delta, "s")
	f.Evidence["delta_pct"] = metric(pct, "pct")
	f.Evidence["history_runs"] = metric(float64(len(t.hist)), "count")
	if t.tested {
		f.Evidence["p"] = model.Metric{V: t.p, U: "ratio"}
		f.Evidence["p_holm"] = model.Metric{V: t.padj, U: "ratio"}
	}
	f.Baseline = &model.Baseline{Metric: kind + "_duration", Statistic: "median", Value: round2(t.med), Unit: "s", N: len(t.hist), Cohort: "same " + kind + " name in earlier successful runs"}
	f.Savings = model.Savings{Seconds: ptr(round2(delta)), Method: "back to the usual time"}
	f.Action = model.Action{Kind: "investigate_regression", Text: "Look at what changed since the last run of usual length."}
	f.Untrusted = map[string]string{"job": t.job.Name}
	if t.step != nil {
		f.Step = t.step.Number
		f.Untrusted["step"] = t.step.Name
	}
	return f
}

// History holds the durations in seconds of earlier comparable runs, oldest first: whole runs, jobs by name and steps by StepKey.
type History struct {
	Runs  []float64
	Jobs  map[string][]float64
	Steps map[string][]float64
}

// StepKey is the key of History.Steps for a step of a named job.
func StepKey(job, step string) string { return job + "\x00" + step }

// HistoryDurations extracts from in.History the durations of earlier completed runs of the same workflow; jobs and steps count only when they succeeded.
// A run whose last attempt did not run every job says nothing about the duration of a whole run.
func HistoryDurations(in model.Input) History {
	h := History{Jobs: map[string][]float64{}, Steps: map[string][]float64{}}
	runs := comparableRuns(in)
	sort.SliceStable(runs, func(a, b int) bool { return runs[a].CreatedAt.Before(runs[b].CreatedAt) })
	for _, r := range runs {
		if w := RunEnd(r, time.Time{}).Sub(RunStart(r)).Seconds(); w > 0 && !r.Partial() {
			h.Runs = append(h.Runs, w)
		}
	}
	jobs, steps := historyIndex(in)
	for k, ps := range jobs {
		for _, p := range ps {
			h.Jobs[k] = append(h.Jobs[k], p.v)
		}
	}
	for k, ps := range steps {
		for _, p := range ps {
			h.Steps[k] = append(h.Steps[k], p.v)
		}
	}
	return h
}
