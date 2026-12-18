package detect

import (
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
	for _, j := range in.Run.Jobs {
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
	for _, j := range in.Run.Jobs {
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
		f := newFinding(in, "RES001", jobTarget(j), "Runner mostly idle: "+f0(fp.CPUAvg)+"% CPU on "+itoa(cores)+" cores", model.SeverityLow, "medium")
		f.JobID = j.ID
		f.Vs = "rule: average CPU below " + f0(cpuBelow) + "% on at least " + f0(minCores) + " cores over a job of at least " + f0(minJob) + " s"
		f.Evidence["cpu_avg"] = metric(fp.CPUAvg, "pct")
		f.Evidence["cores"] = metric(float64(cores), "cores")
		f.Evidence["job_s"] = metric(d, "s")
		f.Evidence["samples"] = metric(float64(len(all)), "count")
		f.Action = model.Action{Kind: "use_smaller_runner_or_parallelize", Text: "Use a runner with fewer cores, or run more work in parallel inside the job: it used " + f0(fp.CPUAvg) + "% of " + itoa(cores) + " cores on average."}
		f.Untrusted = map[string]string{"job": j.Name}
		out = append(out, f)
	}
	return out
}

type cpuSaturation struct{}

func (cpuSaturation) ID() string { return "RES002" }

func (cpuSaturation) Needs() []string { return []string{"jobs", "samples"} }

func (cpuSaturation) Detect(in model.Input) []model.Finding {
	var out []model.Finding
	for _, c := range stepWindows(in) {
		run := longestRun(c.win, cpuHot)
		if run < minHotRun {
			continue
		}
		fp := WindowFootprint(c.all, c.from, c.to)
		f := resFinding(in, "RES002", c, "CPU saturated for "+itoa(run)+" consecutive samples", model.SeverityInfo, "cpu >= 90% or psi_cpu >= 20 in at least 2 consecutive samples")
		f.Evidence["hot_samples"] = metric(float64(run), "count")
		f.Evidence["cpu_p95"] = metric(fp.CPUP95, "pct")
		f.Evidence["cpu_avg"] = metric(fp.CPUAvg, "pct")
		f.Evidence["psi_cpu_max"] = metric(fp.PSICPUMax, "pct")
		f.Action = model.Action{Kind: "add_cpu_or_shard", Text: "Give the step more CPU or split its work across jobs."}
		out = append(out, f)
	}
	return out
}

type memoryPressure struct{}

func (memoryPressure) ID() string { return "RES003" }

func (memoryPressure) Needs() []string { return []string{"jobs", "samples"} }

func (memoryPressure) Detect(in model.Input) []model.Finding {
	var out []model.Finding
	for _, c := range stepWindows(in) {
		run := longestRun(c.win, memHot)
		oom := oomDelta(c.all, c.from, c.to)
		if run < minHotRun && oom == 0 {
			continue
		}
		fp := WindowFootprint(c.all, c.from, c.to)
		sev, title := model.SeverityMedium, "Memory pressure for "+itoa(run)+" consecutive samples"
		if oom > 0 {
			sev, title = model.SeverityCritical, "Out-of-memory kill during the step"
		}
		f := resFinding(in, "RES003", c, title, sev, "memory >= 90% or psi_memory >= 10 in at least 2 consecutive samples, or any OOM kill")
		f.Evidence["hot_samples"] = metric(float64(run), "count")
		f.Evidence["mem_peak_pct"] = metric(fp.MemPeakPct, "pct")
		f.Evidence["psi_memory_max"] = metric(fp.PSIMemMax, "pct")
		f.Evidence["oom_kills"] = metric(float64(oom), "count")
		f.Action = model.Action{Kind: "reduce_memory", Text: "Lower the memory the step needs or move it to a runner with more memory."}
		out = append(out, f)
	}
	return out
}

type ioBound struct{}

func (ioBound) ID() string { return "RES004" }

func (ioBound) Needs() []string { return []string{"jobs", "samples"} }

func (ioBound) Detect(in model.Input) []model.Finding {
	var out []model.Finding
	for _, c := range stepWindows(in) {
		run := longestRun(c.win, ioHot)
		if run < minHotRun {
			continue
		}
		fp := WindowFootprint(c.all, c.from, c.to)
		f := resFinding(in, "RES004", c, "I/O bound for "+itoa(run)+" consecutive samples", model.SeverityLow, "iowait >= 20% or psi_io >= 20 in at least 2 consecutive samples")
		f.Evidence["hot_samples"] = metric(float64(run), "count")
		f.Evidence["iowait_avg"] = metric(fp.IOWaitAvg, "pct")
		f.Evidence["psi_io_max"] = metric(fp.PSIIOMax, "pct")
		f.Evidence["read"] = metric(fp.ReadBytes, "bytes")
		f.Evidence["write"] = metric(fp.WriteBytes, "bytes")
		f.Action = model.Action{Kind: "reduce_disk_io", Text: "Reduce disk traffic: cache less, write to a RAM disk or use a runner with faster storage."}
		out = append(out, f)
	}
	return out
}
