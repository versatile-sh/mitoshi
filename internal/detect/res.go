package detect

import (
	"cmp"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type stepCtx struct {
	job  model.Job
	step model.Step
	all  []model.Sample
	from time.Time
	to   time.Time
	win  []model.Sample
}

func stepWindows(in model.Input) []stepCtx {
	now := Clock(in)
	var out []stepCtx
	for _, j := range in.Run.Ran() {
		if len(in.Samples[j.ID]) == 0 {
			continue
		}
		all := OrderedSamples(in.Samples[j.ID])
		for _, s := range j.Steps {
			from, to, ok := StepWindow(s, now)
			if !ok {
				continue
			}
			win := SamplesIn(all, from, to)
			if len(win) == 0 {
				continue
			}
			out = append(out, stepCtx{job: j, step: s, all: all, from: from, to: to, win: win})
		}
	}
	return out
}

func resFinding(in model.Input, det string, c stepCtx, title, sev, vs string) model.Finding {
	f := newFinding(in, det, stepTarget(c.job, c.step), title, sev, "medium")
	f.JobID, f.Step = c.job.ID, c.step.Number
	f.Vs = vs
	f.Evidence["samples"] = metric(float64(len(c.win)), "count")
	f.Evidence["step_s"] = metric(StepDurationS(c.step, Clock(in)), "s")
	f.Untrusted = map[string]string{"job": c.job.Name, "step": c.step.Name}
	return f
}

type underusedRunner struct{}

func (underusedRunner) ID() string { return "RES001" }

func (underusedRunner) Needs() []string { return []string{"jobs", "samples"} }

func (underusedRunner) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	minJob, cpuBelow, minCores := Param(cfg, "RES001", "min_job_s", 120), Param(cfg, "RES001", "cpu_avg_pct", 25), Param(cfg, "RES001", "min_cores", 4)
	var out []model.Finding
	for _, j := range in.Run.Ran() {
		all := OrderedSamples(in.Samples[j.ID])
		d := JobDurationS(j, now)
		if len(all) < 3 || d < minJob {
			continue
		}
		fp := WindowFootprint(all, time.Time{}, time.Time{})
		cores := 0
		for _, s := range all {
			if s.Cores > cores {
				cores = s.Cores
			}
		}
		if float64(cores) < minCores || fp.CPUAvg >= cpuBelow {
			continue
		}
		f := newFinding(in, "RES001", jobTarget(j), "The machine was "+f0(fp.CPUAvg)+"% busy", model.SeverityLow, "medium")
		f.JobID = j.ID
		f.Happened = "It has " + itoa(cores) + " processor cores and used " + coresUsed(fp.CPUAvg/100*float64(cores)) + " of them."
		f.Vs = "a machine that is at least " + f0(cpuBelow) + "% busy"
		f.Evidence["cpu_avg"] = metric(fp.CPUAvg, "pct")
		f.Evidence["cores"] = metric(float64(cores), "cores")
		f.Evidence["job_s"] = metric(d, "s")
		f.Evidence["samples"] = metric(float64(len(all)), "count")
		f.Action = model.Action{Kind: "use_smaller_runner_or_parallelize", Text: "Take a smaller machine, or let the job do more at the same time."}
		f.Untrusted = map[string]string{"job": j.Name}
		out = append(out, f)
	}
	return out
}

func coresUsed(n float64) string {
	switch {
	case n < 0.75:
		return "less than one"
	case n < 1.5:
		return "about one"
	}
	return "about " + f0(n)
}

type hotStep struct {
	stepCtx
	samples int
	seconds float64
	fp      *model.Footprint
}

func hotSteps(in model.Input, hot func(model.Sample) bool, worse func(hotStep) float64) []hotStep {
	var out []hotStep
	for _, c := range stepWindows(in) {
		if n, s := longestStretch(c.win, hot); n >= minHotRun {
			out = append(out, hotStep{c, n, s, WindowFootprint(c.all, c.from, c.to)})
		}
	}
	slices.SortStableFunc(out, func(a, b hotStep) int {
		return cmp.Or(cmp.Compare(worse(b), worse(a)), cmp.Compare(b.seconds, a.seconds))
	})
	return out
}

func lasted(s hotStep) float64 { return s.seconds }

func resOfRun(in model.Input, det, sev string, steps []hotStep) (f model.Finding, jobs int) {
	worst, names := steps[0], []string{}
	for _, s := range steps {
		if !slices.Contains(names, s.job.Name) {
			names = append(names, s.job.Name)
		}
	}
	f = resFinding(in, det, worst.stepCtx, "", sev, "")
	f.Target, f.ID = "run", findingID(det, "run")
	f.Evidence["jobs"] = metric(float64(len(names)), "count")
	f.Evidence["hot_samples"] = metric(float64(worst.samples), "count")
	f.Evidence["hot_s"] = metric(worst.seconds, "s")
	if len(names) > 1 {
		f.Untrusted["jobs"] = inOrder(names)
	}
	return f, len(names)
}

type cpuSaturation struct{}

func (cpuSaturation) ID() string { return "RES002" }

func (cpuSaturation) Needs() []string { return []string{"jobs", "samples"} }

func (cpuSaturation) Detect(in model.Input) []model.Finding {
	hot := hotSteps(in, cpuHot, lasted)
	if len(hot) == 0 {
		return nil
	}
	f, jobs := resOfRun(in, "RES002", model.SeverityInfo, hot)
	f.Title = "The processor was at its limit" + inJobs(jobs)
	said := "For "
	if jobs > 1 {
		said = "The longest stretch was "
	}
	f.Happened = said + dur(hot[0].seconds) + " without a break. A step cannot get faster while the processor of its machine is full."
	f.Vs = "a processor that is less than 90% busy"
	f.Evidence["cpu_p95"] = metric(hot[0].fp.CPUP95, "pct")
	f.Evidence["cpu_avg"] = metric(hot[0].fp.CPUAvg, "pct")
	f.Evidence["psi_cpu_max"] = metric(hot[0].fp.PSICPUMax, "pct")
	f.Action = model.Action{Kind: "add_cpu_or_shard", Text: "Take a machine with more cores, or split the step over several jobs."}
	return []model.Finding{f}
}

type memoryPressure struct{}

func (memoryPressure) ID() string { return "RES003" }

func (memoryPressure) Needs() []string { return []string{"jobs", "samples"} }

func (memoryPressure) Detect(in model.Input) []model.Finding {
	var out []model.Finding
	killed := map[string]bool{}
	for _, c := range stepWindows(in) {
		oom := oomDelta(c.all, c.from, c.to)
		if oom == 0 {
			continue
		}
		killed[stepTarget(c.job, c.step)] = true
		title, said := "A process was stopped for lack of memory", "No memory was left, so the system stopped it (out of memory)."
		if oom > 1 {
			title, said = itoa(oom)+" processes were stopped for lack of memory", "No memory was left, so the system stopped them (out of memory)."
		}
		f := resFinding(in, "RES003", c, title, model.SeverityCritical, "")
		n, _ := longestStretch(c.win, memHot)
		f.Evidence["hot_samples"] = metric(float64(n), "count")
		f.Happened = said
		out = append(out, memoryFacts(f, WindowFootprint(c.all, c.from, c.to), oom))
	}
	hot := slices.DeleteFunc(hotSteps(in, memHot, func(s hotStep) float64 { return s.fp.MemPeakPct }), func(s hotStep) bool { return killed[stepTarget(s.job, s.step)] })
	if len(hot) == 0 {
		return out
	}
	f, jobs := resOfRun(in, "RES003", model.SeverityMedium, hot)
	fp := hot[0].fp
	f.Title = "Memory was nearly full" + inJobs(jobs)
	f.Happened = "At its fullest " + f0(fp.MemPeakPct) + "% was in use. When nothing is left, the system stops a process."
	if fp.MemPeakPct < 90 {
		f.Title = "Work waited for memory" + inJobs(jobs)
		f.Happened = "At its worst, work stood still " + f0(fp.PSIMemMax) + "% of the time until memory was free."
	}
	return append(out, memoryFacts(f, fp, 0))
}

func memoryFacts(f model.Finding, fp *model.Footprint, oom int) model.Finding {
	f.Vs = "memory that is less than 90% full"
	f.Evidence["mem_peak_pct"] = metric(fp.MemPeakPct, "pct")
	f.Evidence["psi_memory_max"] = metric(fp.PSIMemMax, "pct")
	f.Evidence["oom_kills"] = metric(float64(oom), "count")
	f.Action = model.Action{Kind: "reduce_memory", Text: "Let the step use less memory, or take a machine with more."}
	return f
}

type ioBound struct{}

func (ioBound) ID() string { return "RES004" }

func (ioBound) Needs() []string { return []string{"jobs", "samples"} }

func (ioBound) Detect(in model.Input) []model.Finding {
	hot := hotSteps(in, ioHot, func(s hotStep) float64 { return s.fp.PSIIOMax })
	if len(hot) == 0 {
		return nil
	}
	f, jobs := resOfRun(in, "RES004", model.SeverityLow, hot)
	fp := hot[0].fp
	f.Title = "The step waited for the disk"
	if jobs > 1 {
		f.Title = "Steps waited for the disk" + inJobs(jobs)
	}
	f.Happened = "At its worst, work stood still " + f0(fp.PSIIOMax) + "% of the time until the disk had answered."
	if fp.PSIIOMax < 20 {
		f.Happened = "For " + dur(hot[0].seconds) + " without a break the processor waited for the disk at least 20% of the time."
	}
	f.Vs = "a wait of less than 20% of the time"
	f.Evidence["iowait_avg"] = metric(fp.IOWaitAvg, "pct")
	f.Evidence["psi_io_max"] = metric(fp.PSIIOMax, "pct")
	f.Evidence["read"] = metric(fp.ReadBytes, "bytes")
	f.Evidence["write"] = metric(fp.WriteBytes, "bytes")
	f.Action = model.Action{Kind: "reduce_disk_io", Text: "Write less (a smaller cache, fewer files), or take a machine with a faster disk."}
	return []model.Finding{f}
}
