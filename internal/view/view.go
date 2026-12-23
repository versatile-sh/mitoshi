// Package view derives the RunView the dashboard and agents read from a run, its history, samples and findings.
package view

import (
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	trendMinPoints = 3
	trendPct       = 10
	trendMinS      = 10
)

// Build computes the RunView of in.Run; it is pure, and Analysis carries the findings passed in with totals and no coverage.
func Build(in model.Input, findings []model.Finding) model.RunView {
	in.Config = detect.Resolve(in.Config)
	now := detect.Clock(in)
	in.Now = now
	run := in.Run
	start := detect.RunStart(run)
	hist := detect.HistoryDurations(in)

	critical := map[int64]bool{}
	for _, id := range detect.CriticalPath(run) {
		critical[id] = true
	}

	if findings == nil {
		findings = []model.Finding{}
	}
	v := model.RunView{
		Run:       run,
		Jobs:      make([]model.JobView, 0, len(run.Jobs)),
		Shards:    detect.ShardSets(run, now, in.Config),
		ElapsedS:  math.Max(0, detect.RunEnd(run, now).Sub(start).Seconds()),
		HasSample: hasSamples(in.Samples),
		At:        now,
		Analysis: model.Analysis{
			Schema:   model.SchemaVersion,
			Run:      run.RunRef,
			URL:      run.URL,
			Status:   run.Status,
			Totals:   detect.TotalsOf(in, findings),
			Coverage: model.Coverage{Sources: []string{"jobs"}, Skipped: []model.Skipped{}},
			Findings: findings,
			Engine:   "mitoshi/view",
			At:       now,
		},
	}
	if v.Shards == nil {
		v.Shards = []model.ShardSet{}
	}
	if run.Status == model.StatusCompleted && !run.Partial() {
		v.Trend = trend(v.ElapsedS, hist.Runs)
	}

	for _, j := range run.Jobs {
		jv := jobView(in, j, start, now, critical[j.ID], hist, findings)
		if jv.Progress != nil && j.Status == model.StatusInProgress && jv.Progress.ETAS > v.ETAS {
			v.ETAS = jv.Progress.ETAS
		}
		v.Jobs = append(v.Jobs, jv)
	}
	return v
}

func hasSamples(m map[int64][]model.Sample) bool {
	for _, s := range m {
		if len(s) > 0 {
			return true
		}
	}
	return false
}

func keptView(j model.Job, findings []model.Finding) model.JobView {
	jv := model.JobView{Job: j, StepViews: make([]model.StepView, 0, len(j.Steps)), Progress: &model.StepProgress{Level: model.ProgressDone, Pct: 100, Basis: "completed in an earlier attempt"}}
	for _, s := range j.Steps {
		jv.StepViews = append(jv.StepViews, model.StepView{Step: s, Kind: detect.StepKind(s.Name), Progress: jv.Progress, Findings: stepFindings(findings, j.ID, s.Number)})
	}
	return jv
}

func jobView(in model.Input, j model.Job, runStart, now time.Time, critical bool, hist detect.History, findings []model.Finding) model.JobView {
	if j.Kept {
		return keptView(j, findings)
	}
	dur := detect.JobDurationS(j, now)
	all := detect.OrderedSamples(in.Samples[j.ID])
	jv := model.JobView{
		Job:       j,
		QueueS:    detect.QueueS(j, now),
		DurationS: dur,
		Critical:  critical,
		BilledMin: detect.BilledMinutes(j, now),
		Footprint: detect.WindowFootprint(all, time.Time{}, time.Time{}),
		StepViews: make([]model.StepView, 0, len(j.Steps)),
	}
	at := j.CreatedAt
	if j.StartedAt != nil {
		at = *j.StartedAt
	}
	jv.OffsetS = math.Max(0, at.Sub(runStart).Seconds())
	jobHist := hist.Jobs[j.Name]
	switch j.Status {
	case model.StatusCompleted:
		jv.Progress = &model.StepProgress{Level: model.ProgressDone, Pct: 100, Basis: "completed"}
		if j.StartedAt != nil && j.Conclusion != model.ConclusionSkipped {
			jv.Trend = trend(dur, jobHist)
		}
	case model.StatusInProgress:
		jv.Progress = estimate(dur, jobHist)
	}
	dupes := duplicateNames(j.Steps)
	for _, s := range j.Steps {
		sv := stepView(s, dur, now, all, hist.Steps[detect.StepKey(j.Name, s.Name)], dupes[s.Name])
		sv.Findings = stepFindings(findings, j.ID, s.Number)
		jv.StepViews = append(jv.StepViews, sv)
	}
	return jv
}

func duplicateNames(steps []model.Step) map[string]bool {
	seen, dupes := map[string]bool{}, map[string]bool{}
	for _, s := range steps {
		if seen[s.Name] {
			dupes[s.Name] = true
		}
		seen[s.Name] = true
	}
	return dupes
}

func markedWindow(all []model.Sample, name string) (from, to time.Time, ok bool) {
	if name == "" {
		return time.Time{}, time.Time{}, false
	}
	for _, s := range all {
		if s.Step != name {
			continue
		}
		if !ok {
			from, ok = s.T, true
		}
		to = s.T.Add(time.Nanosecond)
	}
	return from, to, ok
}

func stepView(s model.Step, jobDur float64, now time.Time, all []model.Sample, hist []float64, ambiguous bool) model.StepView {
	d := detect.StepDurationS(s, now)
	sv := model.StepView{Step: s, DurationS: d, Kind: detect.StepKind(s.Name)}
	if jobDur > 0 {
		sv.PctOfJob = d / jobDur * 100
	}
	from, to, started := detect.StepWindow(s, now)
	if !ambiguous {
		if mf, mt, ok := markedWindow(all, s.Name); ok {
			from, to, started = mf, mt, true
		}
	}
	if started {
		sv.Footprint = detect.WindowFootprint(all, from, to)
		stepStats(&sv, all, from, to)
	}
	switch s.Status {
	case model.StatusCompleted:
		sv.Progress = &model.StepProgress{Level: model.ProgressDone, Pct: 100, Basis: "completed"}
		if started && s.Conclusion != model.ConclusionSkipped {
			sv.Trend = trend(d, hist)
		}
	case model.StatusInProgress:
		sv.Progress = runningStep(s, d, all, hist)
	}
	return sv
}

func stepFindings(findings []model.Finding, jobID int64, step int) []string {
	out := []string{}
	for _, f := range findings {
		if f.JobID == jobID && f.Step > 0 && f.Step == step {
			out = append(out, f.ID)
		}
	}
	return out
}

func runningStep(s model.Step, elapsed float64, all []model.Sample, hist []float64) *model.StepProgress {
	if s.StartedAt != nil && len(all) > 0 {
		last := all[len(all)-1]
		if p := last.Progress; p != nil && p.Total > 0 && !last.T.Before(*s.StartedAt) {
			if model.CountsSpecs(p.Runner) {
				return specProgress(*p, elapsed, hist)
			}
			done := math.Min(float64(p.Done), float64(p.Total))
			sp := &model.StepProgress{
				Level: model.ProgressMeasured,
				Pct:   done / float64(p.Total) * 100,
				Basis: p.Runner + ": " + strconv.Itoa(p.Done) + " of " + strconv.Itoa(p.Total),
			}
			if done > 0 {
				sp.ETAS = elapsed * (float64(p.Total) - done) / done
			}
			return sp
		}
	}
	return estimate(elapsed, hist)
}

func specProgress(p model.TestProgress, elapsed float64, hist []float64) *model.StepProgress {
	total := max(p.Total-p.Carried, 0)
	done := min(max(p.Done-p.Carried, 0), total)
	if done == 0 {
		return estimate(elapsed, hist)
	}
	sp := &model.StepProgress{
		Level: model.ProgressMeasured,
		Pct:   float64(done) / float64(total) * 100,
		ETAS:  elapsed * float64(total-done) / float64(done),
		Basis: p.Runner + ": " + strconv.Itoa(done) + " of " + strconv.Itoa(total) + " specs",
	}
	if p.Carried > 0 {
		sp.Basis += ", " + strconv.Itoa(p.Carried) + " more from an earlier attempt"
	}
	return sp
}

func estimate(elapsed float64, hist []float64) *model.StepProgress {
	if len(hist) == 0 {
		return &model.StepProgress{Level: model.ProgressIndeterminate, Basis: "no measurement and no history"}
	}
	med := detect.Median(hist)
	sp := &model.StepProgress{
		Level: model.ProgressEstimated,
		Basis: "from " + strconv.Itoa(len(hist)) + " earlier runs",
		ETAS:  math.Max(0, med-elapsed),
	}
	if med > 0 {
		sp.Pct = math.Min(99, elapsed/med*100)
	}
	return sp
}

func trend(cur float64, hist []float64) *model.Trend {
	t := &model.Trend{N: len(hist), Verdict: model.TrendUnknown}
	if len(hist) == 0 {
		return t
	}
	sorted := append([]float64(nil), hist...)
	sort.Float64s(sorted)
	t.P50S = detect.Percentile(sorted, 50)
	t.P90S = detect.Percentile(sorted, 90)
	t.DeltaS = cur - t.P50S
	if t.P50S > 0 {
		t.DeltaPct = t.DeltaS / t.P50S * 100
	}
	if len(hist) < trendMinPoints {
		return t
	}
	switch {
	case t.DeltaPct >= trendPct && t.DeltaS >= trendMinS:
		t.Verdict = model.TrendWorse
	case t.DeltaPct <= -trendPct && t.DeltaS <= -trendMinS:
		t.Verdict = model.TrendBetter
	default:
		t.Verdict = model.TrendSame
	}
	return t
}
