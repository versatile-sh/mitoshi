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
	for _, j := range in.Run.Jobs {
		byID[j.ID] = j
	}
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
		f := newFinding(in, "PAR001", g.Group, "Shard imbalance: slowest job is "+f2(g.Ratio)+"x the group mean", sev, "high")
		f.JobID = slowJob.ID
		f.Vs = "siblings mean " + f0(g.MeanS) + " s"
		f.Evidence["ratio"] = metric(g.Ratio, "ratio")
		f.Evidence["max_s"] = metric(g.MaxS, "s")
		f.Evidence["mean_s"] = metric(g.MeanS, "s")
		f.Evidence["ideal_s"] = metric(g.IdealS, "s")
		f.Evidence["jobs"] = metric(float64(len(g.JobIDs)), "count")
		f.Evidence["cv"] = metric(g.CV, "ratio")
		f.Baseline = &model.Baseline{Metric: "job_duration", Statistic: "mean", Value: round2(g.MeanS), Unit: "s", N: len(g.JobIDs), Cohort: "siblings"}
		f.Savings = model.Savings{Seconds: ptr(round2(saved)), Method: "slowest job reduced to the group mean with perfect balancing; wall clock gain is bounded by the critical path"}
		f.Action = model.Action{Kind: "rebalance_shards", Text: "Rebalance the " + itoa(len(g.JobIDs)) + " sibling jobs so they finish together: the slowest ran " + f0(g.MaxS) + " s against a mean of " + f0(g.MeanS) + " s. Split the work by measured duration, not by file count."}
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
	for _, j := range in.Run.Jobs {
		byID[j.ID] = j
	}
	var pathS float64
	var names []string
	for _, id := range ids {
		pathS += JobDurationS(byID[id], now)
		names = append(names, byID[id].Name)
	}
	wall := RunEnd(in.Run, now).Sub(RunStart(in.Run)).Seconds()
	f := newFinding(in, "PAR002", "run", criticalPathTitle(len(ids)), model.SeverityInfo, "medium")
	f.JobID = ids[len(ids)-1]
	f.Vs = "wall clock " + f0(wall) + " s"
	f.Evidence["jobs"] = metric(float64(len(ids)), "count")
	f.Evidence["path_s"] = metric(pathS, "s")
	f.Evidence["wall_s"] = metric(wall, "s")
	f.Action = model.Action{Kind: "shorten_critical_path", Text: criticalPathAdvice(len(ids), wall)}
	f.Untrusted = map[string]string{"path": strings.Join(names, " > ")}
	return []model.Finding{f}
}

func criticalPathTitle(jobs int) string {
	if jobs == 1 {
		return "Critical path: 1 job sets the run end"
	}
	return "Critical path: " + nJobs(jobs) + " set the run end"
}

func criticalPathAdvice(jobs int, wall float64) string {
	if jobs == 1 {
		return "Shorten or split this job: it alone sets the end of the " + f0(wall) + " s run. Speeding up any other job does not shorten the run."
	}
	return "Shorten or parallelize the " + nJobs(jobs) + " on this chain: they ran one after another up to the end of the " + f0(wall) + " s run, so only they set when it ends. Speeding up any other job does not shorten the run."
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
}

func (e *domEntry) advice() model.Action {
	took := "it takes " + f0(e.maxS) + " s of a " + f0(e.maxJob) + " s job"
	if e.onPath > 0 {
		return model.Action{Kind: "split_step", Text: "Split or speed up the step: " + took + ", so the job cannot finish faster than that step does."}
	}
	off := "This job is not"
	if len(e.jobs) > 1 {
		off = "None of these jobs is"
	}
	return model.Action{Kind: "speed_up_step", Text: "Speed up the step to save runner time: " + took + ". " + off + " on the longest path, so the run ends at the same time."}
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
				e.maxS, e.maxJob, e.worst, e.number = sd, jd, j, s.Number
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
		title := "One step takes " + f0(e.maxS/e.maxJob*100) + "% of its job"
		if n > 1 {
			title = "The same step takes up to " + f0(e.maxS/e.maxJob*100) + "% of its job in " + itoa(n) + " jobs"
		}
		f := newFinding(in, "PAR004", k, title, model.SeverityInfo, "medium")
		f.JobID, f.Step = e.worst.ID, e.number
		f.Vs = "worst job duration " + f0(e.maxJob) + " s; rule: more than " + f0(cfg.DominantStepRatio*100) + "% of the job and at least " + f0(domMin) + " s, one finding per step name and job group"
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
			if (kind != KindBuild && kind != KindInstall && kind != KindSetup) || s.StartedAt == nil || s.Conclusion == model.ConclusionSkipped {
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
		if n < 3 || e.total < 120 {
			continue
		}
		saved := e.total - e.total/float64(n)
		sev := model.SeverityLow
		if saved >= 600 {
			sev = model.SeverityMedium
		}
		f := newFinding(in, "PAR005", k, itoa(n)+"x the same "+e.kind+" step: "+f0(e.total)+" s of runner time", sev, "medium")
		f.Vs = "rule: same normalized step in at least 3 jobs and at least 120 s in total"
		f.Evidence["jobs"] = metric(float64(n), "count")
		f.Evidence["total_s"] = metric(e.total, "s")
		f.Evidence["mean_s"] = metric(e.total/float64(n), "s")
		f.Savings = model.Savings{Seconds: ptr(round2(saved)), Method: "runner seconds saved by doing the step once instead of in every job"}
		if e.priced {
			f.Savings.USD = ptr(round2(e.usd * (1 - 1/float64(n))))
		}
		f.Action = model.Action{Kind: "share_step_result", Text: "Run the step once and share its result: it ran in " + itoa(n) + " jobs for " + f0(e.total) + " s of runner time in all. Pass the output on through an artifact or a cache."}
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
	for _, j := range in.Run.Jobs {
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
	f := newFinding(in, "PAR006", "run", nJobs(count)+" waited for a runner: "+f0(total)+" s in total", sev, "high")
	f.JobID = worstJob.ID
	f.Vs = "rule: queue of at least " + f0(cfg.QueueMinS) + " s per job"
	f.Evidence["jobs"] = metric(float64(count), "count")
	f.Evidence["total_s"] = metric(total, "s")
	f.Evidence["worst_s"] = metric(worst, "s")
	f.Savings = model.Savings{Seconds: ptr(round2(worst)), Method: "upper bound: the longest wait removed; the gain on wall clock is bounded by the critical path"}
	f.Action = model.Action{Kind: "add_runner_capacity", Text: "Add runner capacity or start fewer jobs at once: " + nJobs(count) + " waited at least " + f0(cfg.QueueMinS) + " s and the longest wait was " + f0(worst) + " s."}
	f.Untrusted = map[string]string{"worst_job": worstJob.Name}
	return []model.Finding{f}
}
