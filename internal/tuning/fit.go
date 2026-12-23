package tuning

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type seenLeg struct {
	job                 model.Job
	created, start, end float64
}

type seenRun struct {
	ref  model.RunRef
	at   time.Time
	hold float64
	wall float64
	legs map[string]seenLeg
}

func (r seenRun) shape() string {
	names := make([]string, 0, len(r.legs))
	for n := range r.legs {
		names = append(names, n)
	}
	slices.Sort(names)
	return strings.Join(names, "\x00")
}

func observe(run model.Run) (seenRun, bool) {
	if run.Status != model.StatusCompleted || run.Conclusion != model.ConclusionSuccess || run.Attempt > 1 {
		return seenRun{}, false
	}
	out := seenRun{ref: run.RunRef, at: run.CreatedAt, legs: map[string]seenLeg{}}
	var jobs []model.Job
	var zero time.Time
	for _, j := range run.Jobs {
		if j.Conclusion == model.ConclusionSkipped || j.Conclusion == model.ConclusionCancelled && j.StartedAt == nil {
			continue
		}
		if j.StartedAt == nil || j.CompletedAt == nil || j.CompletedAt.Before(*j.StartedAt) {
			return seenRun{}, false
		}
		if j.CreatedAt.IsZero() || j.CreatedAt.After(*j.StartedAt) {
			j.CreatedAt = *j.StartedAt
		}
		if zero.IsZero() || j.CreatedAt.Before(zero) {
			zero = j.CreatedAt
		}
		jobs = append(jobs, j)
	}
	if len(jobs) == 0 {
		return seenRun{}, false
	}
	for _, j := range jobs {
		leg := seenLeg{job: j, created: j.CreatedAt.Sub(zero).Seconds(), start: j.StartedAt.Sub(zero).Seconds(), end: j.CompletedAt.Sub(zero).Seconds()}
		if _, twice := out.legs[j.Name]; twice {
			return seenRun{}, false
		}
		out.legs[j.Name] = leg
		out.wall = math.Max(out.wall, leg.end)
	}
	if !run.CreatedAt.IsZero() {
		out.hold = math.Max(0, zero.Sub(run.CreatedAt).Seconds())
	}
	out.wall += out.hold
	return out, true
}

func commonShape(runs []seenRun) []seenRun {
	groups := map[string][]seenRun{}
	best := ""
	for _, r := range runs {
		k := r.shape()
		groups[k] = append(groups[k], r)
		if best == "" {
			best = k
		}
	}
	for _, r := range runs {
		if k := r.shape(); len(groups[k]) > len(groups[best]) {
			best = k
		}
	}
	return groups[best]
}

// Fit builds the model of one workflow from its runs, given newest first, and the jobs its file declares; defs may be empty.
// Only runs that passed at the first attempt count, and of those the largest set that ran the same jobs.
func Fit(runs []model.Run, defs []model.WorkflowJob) (Model, Reason) {
	var seen []seenRun
	for _, r := range runs[:min(len(runs), MaxRuns)] {
		if o, ok := observe(r); ok {
			seen = append(seen, o)
		}
	}
	if len(seen) == 0 {
		return Model{Check: Check{Considered: len(runs)}}, ReasonNoRuns
	}
	fitted := commonShape(seen)
	m := Model{Repo: fitted[0].ref.Repo, Newest: fitted[0].ref, Check: Check{Considered: len(runs), Runs: len(fitted)}}
	for _, r := range runs {
		if r.RunRef == m.Newest {
			m.Workflow = r.Workflow
		}
	}
	switch {
	case len(fitted) < MinRuns:
		return m, ReasonFewRuns
	case len(fitted[0].legs) > maxLegs:
		return m, ReasonTooLarge
	}
	m.Jobs = connect(fitted, defs)
	order, ok := sorted(m.Jobs)
	if !ok {
		return m, ReasonUnexplained
	}
	m.Jobs = order
	measure(&m, fitted)
	m.Check = replay(m, fitted)
	m.Check.Considered = len(runs)
	if m.Check.ErrorPct > MaxErrorPct {
		return m, ReasonUnexplained
	}
	return m, ""
}

func measure(m *Model, runs []seenRun) {
	holds := make([]float64, len(runs))
	for i, r := range runs {
		holds[i] = r.hold
	}
	m.HoldS = detect.Median(holds)
	for i := range m.Jobs {
		j := &m.Jobs[i]
		for k := range j.Legs {
			leg := &j.Legs[k]
			waits, spans := make([]float64, len(runs)), make([]float64, len(runs))
			for n, r := range runs {
				seen := r.legs[leg.Name]
				waits[n] = math.Max(0, seen.start-readyAt(*m, *j, r))
				spans[n] = seen.end - seen.start
			}
			leg.WaitS = detect.Median(waits)
			leg.Steps, leg.OutsideS = steps(leg.Name, runs, detect.Median(spans))
			leg.Class = cost.Class(runs[0].legs[leg.Name].job)
		}
	}
}

func readyAt(m Model, j Job, r seenRun) float64 {
	ready := 0.0
	for _, need := range j.Needs {
		for _, leg := range m.job(need).Legs {
			ready = math.Max(ready, r.legs[leg.Name].end)
		}
	}
	return ready
}

const minToCompare = 5

func fastest(vs []float64) float64 {
	if len(vs) < minToCompare {
		return detect.Median(vs)
	}
	s := slices.Clone(vs)
	slices.Sort(s)
	return s[(len(s)+3)/4-1]
}

type stepKey struct {
	name string
	nth  int
}

func steps(leg string, runs []seenRun, spanS float64) ([]Step, float64) {
	var order []stepKey
	spans := map[stepKey][]float64{}
	for i, r := range runs {
		nth := map[string]int{}
		for _, s := range r.legs[leg].job.Steps[:min(maxStep, len(r.legs[leg].job.Steps))] {
			key := stepKey{s.Name, nth[s.Name]}
			nth[s.Name]++
			if _, ok := spans[key]; !ok {
				order = append(order, key)
				spans[key] = make([]float64, len(runs))
			}
			if s.StartedAt != nil && s.CompletedAt != nil && s.Conclusion != model.ConclusionSkipped {
				spans[key][i] = detect.StepDurationS(s, time.Time{})
			}
		}
	}
	out := make([]Step, 0, len(order))
	total := 0.0
	for _, key := range order {
		s := Step{Name: key.name, Kind: detect.StepKind(key.name), S: detect.Median(spans[key]), FastS: fastest(spans[key])}
		total += s.S
		out = append(out, s)
	}
	if total <= spanS || total == 0 {
		return out, math.Max(0, spanS-total)
	}
	for i := range out {
		out[i].S *= spanS / total
		out[i].FastS = math.Min(out[i].FastS, out[i].S)
	}
	return out, 0
}
