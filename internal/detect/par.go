package detect

import (
	"slices"
	"sort"
	"strings"

	runcost "github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type shardImbalance struct{}

func (shardImbalance) ID() string { return "PAR001" }

func (shardImbalance) Needs() []string { return []string{"jobs"} }

func (shardImbalance) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	byID := map[int64]model.Job{}
	for _, j := range in.Run.Ran() {
		byID[j.ID] = j
	}
	path := CriticalPath(in.Run)
	var out []model.Finding
	for _, g := range ShardSets(in.Run, now, cfg) {
		if g.Balanced {
			continue
		}
		slow, allDone := 0, true
		for i, id := range g.JobIDs {
			if g.DurationS[i] > g.DurationS[slow] {
				slow = i
			}
			if byID[id].Status != model.StatusCompleted {
				allDone = false
			}
		}
		slowJob := byID[g.JobIDs[slow]]
		if !allDone && slowJob.Status == model.StatusCompleted {
			continue
		}
		saved := g.MaxS - g.IdealS
		sev := model.SeverityMedium
		if g.Ratio >= 2 && saved >= 120 {
			sev = model.SeverityHigh
		}
		n := len(g.JobIDs)
		others := (g.MeanS*float64(n) - g.MaxS) / float64(n-1)
		f := newFinding(in, "PAR001", g.Group, unevenTitle(n, g.MaxS, others), sev, "high")
		f.JobID = slowJob.ID
		f.Happened = unevenStory(slowJob, n, g.MaxS, others, slices.Contains(path, slowJob.ID))
		f.Vs = "the " + itoa(n) + " jobs took " + dur(g.MeanS) + " on average"
		f.Evidence["ratio"] = metric(g.Ratio, "ratio")
		f.Evidence["max_s"] = metric(g.MaxS, "s")
		f.Evidence["mean_s"] = metric(g.MeanS, "s")
		f.Evidence["ideal_s"] = metric(g.IdealS, "s")
		f.Evidence["jobs"] = metric(float64(len(g.JobIDs)), "count")
		f.Evidence["cv"] = metric(g.CV, "ratio")
		f.Baseline = &model.Baseline{Metric: "job_duration", Statistic: "mean", Value: round2(g.MeanS), Unit: "s", N: len(g.JobIDs), Cohort: "siblings"}
		f.Savings = model.Savings{Seconds: ptr(round2(saved)), Method: "what the slowest job would lose with an even split; the run gains no more than its longest path allows"}
		f.Action = model.Action{Kind: "rebalance_shards", Text: "Split the work by how long it takes, not by the number of files. Evenly split, " + allOf(n) + " would end after about " + dur(g.IdealS) + "."}
		f.Untrusted = map[string]string{"group": g.Group, "slowest_job": slowJob.Name}
		out = append(out, f)
	}
	return out
}

type criticalPath struct{}

func (criticalPath) ID() string { return "PAR002" }

func (criticalPath) Needs() []string { return []string{"jobs"} }

func (criticalPath) Detect(in model.Input) []model.Finding {
	ids := CriticalPath(in.Run)
	if len(ids) == 0 {
		return nil
	}
	now := Clock(in)
	byID := map[int64]model.Job{}
	for _, j := range in.Run.Ran() {
		byID[j.ID] = j
	}
	var pathS, longest float64
	var names []string
	for _, id := range ids {
		d := JobDurationS(byID[id], now)
		pathS, longest = pathS+d, max(longest, d)
		names = append(names, byID[id].Name)
	}
	wall := RunEnd(in.Run, now).Sub(RunStart(in.Run)).Seconds()
	done := in.Run.Status == model.StatusCompleted
	f := newFinding(in, "PAR002", "run", pathTitle(len(ids)), model.SeverityInfo, "medium")
	f.JobID = ids[len(ids)-1]
	f.Happened = pathStory(len(ids), pathS, wall, done)
	f.Vs = "the run took " + dur(wall)
	f.Evidence["jobs"] = metric(float64(len(ids)), "count")
	f.Evidence["path_s"] = metric(pathS, "s")
	f.Evidence["wall_s"] = metric(wall, "s")
	f.Action = model.Action{Kind: "shorten_critical_path", Text: pathAdvice(len(ids), longest, done)}
	f.Untrusted = map[string]string{"path": strings.Join(names, " > ")}
	return []model.Finding{f}
}

// DominantStepMinS is the shortest step PAR004 reports: a step under it is too small to be worth splitting.
const DominantStepMinS = 120

type dominantStep struct{}

func (dominantStep) ID() string { return "PAR004" }

func (dominantStep) Needs() []string { return []string{"jobs"} }

type domEntry struct {
	family string
	step   string
	jobs   []string
	worst  model.Job
	number int
	maxS   float64
	maxJob float64
	totalS float64
	onPath int
	runs   bool
}

func (e *domEntry) title(ratio float64) string {
	switch {
	case len(e.jobs) == 1:
		return "One step takes " + percentOf(e.maxS, e.maxJob) + " of its job"
	case ratio >= 0.5:
		return itoa(len(e.jobs)) + " jobs spend most of their time in the same step"
	}
	return itoa(len(e.jobs)) + " jobs spend much of their time in the same step"
}

func (e *domEntry) story() string {
	said, off := "It", "this job is not"
	if len(e.jobs) > 1 {
		said, off = "The longest one", "none of these jobs is"
	}
	if e.runs {
		said += " has been running for " + dur(e.maxS) + ", and its job for " + dur(e.maxJob) + "."
	} else {
		said += " ran " + dur(e.maxS) + " of " + dur(e.maxJob) + "."
	}
	if e.onPath > 0 {
		return said + " A job cannot end before its longest step."
	}
	return said + " Even with a faster step" + sameEnd + off + offTheir + "."
}

func (e *domEntry) advice() model.Action {
	if e.onPath > 0 {
		return model.Action{Kind: "split_step", Text: "Split the step over several machines, or make it faster."}
	}
	return model.Action{Kind: "speed_up_step", Text: "Make it faster to save machine time."}
}

func (dominantStep) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	domMin := Param(cfg, "PAR004", "min_s", DominantStepMinS)
	path := CriticalPath(in.Run)
	entries := map[string]*domEntry{}
	for _, j := range CurrentJobs(in.Run) {
		jd := JobDurationS(j, now)
		for _, s := range j.Steps {
			sd := StepDurationS(s, now)
			if s.Conclusion == model.ConclusionSkipped || sd < domMin || sd <= cfg.DominantStepRatio*jd {
				continue
			}
			key := family(j) + "|" + normalizeName(s.Name)
			e := entries[key]
			if e == nil {
				e = &domEntry{family: family(j), step: s.Name}
				entries[key] = e
			}
			e.jobs = append(e.jobs, j.Name)
			e.totalS += sd
			if slices.Contains(path, j.ID) {
				e.onPath++
			}
			if sd > e.maxS {
				e.maxS, e.maxJob, e.worst, e.number, e.runs = sd, jd, j, s.Number, s.CompletedAt == nil
			}
		}
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []model.Finding
	for _, k := range keys {
		e := entries[k]
		n := len(e.jobs)
		f := newFinding(in, "PAR004", k, e.title(cfg.DominantStepRatio), model.SeverityInfo, "medium")
		f.JobID, f.Step = e.worst.ID, e.number
		f.Happened = e.story()
		f.Vs = "its job took " + dur(e.maxJob)
		f.Evidence["jobs"] = metric(float64(n), "count")
		f.Evidence["step_s"] = metric(e.maxS, "s")
		f.Evidence["total_step_s"] = metric(e.totalS, "s")
		f.Evidence["job_s"] = metric(e.maxJob, "s")
		f.Evidence["share"] = metric(e.maxS/e.maxJob, "ratio")
		f.Evidence["path_jobs"] = metric(float64(e.onPath), "count")
		f.Action = e.advice()
		f.Untrusted = map[string]string{"job": e.worst.Name, "jobs": listJobs(e.jobs), "step": e.step}
		out = append(out, f)
	}
	return out
}

const (
	repeatedJobs = 3
	repeatedS    = 120
)

type duplicateWork struct{}

func (duplicateWork) ID() string { return "PAR005" }

func (duplicateWork) Needs() []string { return []string{"jobs"} }

type dupEntry struct {
	name   string
	kind   string
	jobs   map[int64]bool
	total  float64
	usd    float64
	priced bool
}

func (duplicateWork) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	prices := runcost.New(Resolve(in.Config).PricePerMinute)
	entries := map[string]*dupEntry{}
	for _, j := range CurrentJobs(in.Run) {
		for _, s := range j.Steps {
			kind := StepKind(s.Name)
			if (kind != KindBuild && kind != KindInstall) || s.StartedAt == nil || s.Conclusion == model.ConclusionSkipped {
				continue
			}
			key := kind + "|" + normalizeName(s.Name)
			e := entries[key]
			if e == nil {
				e = &dupEntry{name: s.Name, kind: kind, jobs: map[int64]bool{}}
				entries[key] = e
			}
			d := StepDurationS(s, now)
			e.jobs[j.ID] = true
			e.total += d
			if !selfHosted(j) {
				e.usd += d / 60 * prices.Rate(j)
				e.priced = true
			}
		}
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []model.Finding
	for _, k := range keys {
		e := entries[k]
		n := len(e.jobs)
		if n < repeatedJobs || e.total < repeatedS {
			continue
		}
		saved := e.total - e.total/float64(n)
		sev := model.SeverityLow
		if saved >= 600 {
			sev = model.SeverityMedium
		}
		f := newFinding(in, "PAR005", k, itoa(n)+" jobs repeat the same "+e.kind+" step", sev, "medium")
		f.Happened = "It ran about " + dur(e.total/float64(n)) + " in each, " + dur(e.total) + " of machine time in all."
		f.Vs = "running it once"
		f.Evidence["jobs"] = metric(float64(n), "count")
		f.Evidence["total_s"] = metric(e.total, "s")
		f.Evidence["mean_s"] = metric(e.total/float64(n), "s")
		f.Savings = model.Savings{Seconds: ptr(round2(saved)), Method: "machine time saved by running the step once instead of in every job"}
		if e.priced {
			f.Savings.USD = ptr(round2(e.usd * (1 - 1/float64(n))))
		}
		f.Action = model.Action{Kind: "share_step_result", Text: "Run it once and hand the result on as an artifact or through a cache."}
		f.Untrusted = map[string]string{"step": e.name}
		out = append(out, f)
	}
	return out
}

type queueWait struct{}

func (queueWait) ID() string { return "PAR006" }

func (queueWait) Needs() []string { return []string{"jobs"} }

func (queueWait) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	var total, worst float64
	var worstJob model.Job
	count := 0
	for _, j := range in.Run.Ran() {
		q := QueueS(j, now)
		if q < cfg.QueueMinS {
			continue
		}
		count++
		total += q
		if q > worst {
			worst, worstJob = q, j
		}
	}
	if count == 0 {
		return nil
	}
	sev := model.SeverityLow
	if worst >= 300 {
		sev = model.SeverityMedium
	}
	title, said := "One job waited for a free machine", "It waited "+dur(worst)+" before it started."
	switch {
	case count > 1:
		title, said = itoa(count)+" jobs waited for a free machine", "They waited "+dur(total)+" in all, one of them "+dur(worst)+"."
	case worstJob.StartedAt == nil:
		title, said = "One job waits for a free machine", "It has been waiting for "+dur(worst)+"."
	}
	f := newFinding(in, "PAR006", "run", title, sev, "high")
	f.JobID = worstJob.ID
	f.Happened = said
	f.Vs = "a start within " + dur(cfg.QueueMinS)
	f.Evidence["jobs"] = metric(float64(count), "count")
	f.Evidence["total_s"] = metric(total, "s")
	f.Evidence["worst_s"] = metric(worst, "s")
	f.Savings = model.Savings{Seconds: ptr(round2(worst)), Method: "at most: the longest wait gone; the run gains no more than its longest path allows"}
	f.Action = model.Action{Kind: "add_runner_capacity", Text: "Add machines, or start fewer jobs at once."}
	f.Untrusted = map[string]string{"worst_job": worstJob.Name}
	return []model.Finding{f}
}
