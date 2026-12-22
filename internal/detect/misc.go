package detect

import (
	"sort"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func itoa(i int) string { return strconv.Itoa(i) }

func nJobs(n int) string {
	if n == 1 {
		return "1 job"
	}
	return itoa(n) + " jobs"
}

type setupOverhead struct{}

func (setupOverhead) ID() string { return "SET001" }

func (setupOverhead) Needs() []string { return []string{"jobs"} }

func (setupOverhead) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	minJob, share := Param(cfg, "SET001", "min_job_s", 60), Param(cfg, "SET001", "share", 0.25)
	var out []model.Finding
	for _, j := range in.Run.Jobs {
		jd := JobDurationS(j, now)
		if jd < minJob {
			continue
		}
		var setup float64
		for _, s := range j.Steps {
			if StepKind(s.Name) == KindSetup {
				setup += StepDurationS(s, now)
			}
		}
		if setup <= share*jd {
			continue
		}
		f := newFinding(in, "SET001", jobTarget(j), "Setup steps take "+f0(setup/jd*100)+"% of the job", model.SeverityLow, "low")
		f.JobID = j.ID
		f.Vs = "job duration " + f0(jd) + " s; rule: setup above " + f0(share*100) + "% of a job of at least " + f0(minJob) + " s"
		f.Evidence["setup_s"] = metric(setup, "s")
		f.Evidence["job_s"] = metric(jd, "s")
		f.Evidence["share"] = metric(setup/jd, "ratio")
		f.Savings = model.Savings{Seconds: ptr(round2(setup)), Method: "upper bound: all setup time removed; a cache or a prebuilt image recovers part of it"}
		f.Action = model.Action{Kind: "reduce_setup", Text: "Cache the toolchain or move setup into a prebuilt image: setup takes " + f0(setup) + " s of this " + f0(jd) + " s job."}
		f.Untrusted = map[string]string{"job": j.Name}
		out = append(out, f)
	}
	return out
}

// CacheStepMinS and CacheTotalMinS are the per-step and per-pattern floors of CAC001.
const (
	CacheStepMinS  = 30
	CacheTotalMinS = 60
)

type cacheCost struct{}

func (cacheCost) ID() string { return "CAC001" }

func (cacheCost) Needs() []string { return []string{"jobs"} }

type cacheEntry struct {
	step   string
	jobs   []string
	worst  model.Job
	number int
	maxS   float64
	totalS float64
}

func (cacheCost) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	stepMin, totalMin := Param(cfg, "CAC001", "step_min_s", CacheStepMinS), Param(cfg, "CAC001", "total_min_s", CacheTotalMinS)
	entries := map[string]*cacheEntry{}
	for _, j := range CurrentJobs(in.Run) {
		for _, s := range j.Steps {
			d := StepDurationS(s, now)
			if StepKind(s.Name) != KindCache || d < stepMin {
				continue
			}
			key := family(j) + "|" + normalizeName(s.Name)
			e := entries[key]
			if e == nil {
				e = &cacheEntry{step: s.Name}
				entries[key] = e
			}
			e.jobs = append(e.jobs, j.Name)
			e.totalS += d
			if d > e.maxS {
				e.maxS, e.worst, e.number = d, j, s.Number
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
		if e.totalS < totalMin {
			continue
		}
		title := "Cache step took " + f0(e.maxS) + " s"
		if len(e.jobs) > 1 {
			title = "Cache step took up to " + f0(e.maxS) + " s in " + itoa(len(e.jobs)) + " jobs"
		}
		f := newFinding(in, "CAC001", k, title, model.SeverityLow, "low")
		f.JobID, f.Step = e.worst.ID, e.number
		f.Vs = "rule: cache step of at least " + f0(stepMin) + " s and " + f0(totalMin) + " s in total, one finding per step name and job group"
		f.Evidence["jobs"] = metric(float64(len(e.jobs)), "count")
		f.Evidence["step_s"] = metric(e.maxS, "s")
		f.Evidence["total_step_s"] = metric(e.totalS, "s")
		f.Action = model.Action{Kind: "review_cache", Text: "Check the cache key and size: the step took up to " + f0(e.maxS) + " s and " + f0(e.totalS) + " s in total, which often means a miss or an oversized cache."}
		f.Untrusted = map[string]string{"job": e.worst.Name, "jobs": listJobs(e.jobs), "step": e.step}
		out = append(out, f)
	}
	return out
}

// DefaultTimeoutMinutes is the GitHub job timeout when a workflow sets none.
const DefaultTimeoutMinutes = 360

type timeoutProximity struct{}

func (timeoutProximity) ID() string { return "REL003" }

func (timeoutProximity) Needs() []string { return []string{"jobs"} }

func (timeoutProximity) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	var out []model.Finding
	for _, j := range CurrentJobs(in.Run) {
		if j.StartedAt == nil || skippedJob(j) {
			continue
		}
		known := j.TimeoutMinutes > 0
		minutes := j.TimeoutMinutes
		if !known {
			minutes = DefaultTimeoutMinutes
		}
		limit := float64(minutes) * 60
		d := JobDurationS(j, now)
		timedOut := j.Conclusion == model.ConclusionTimedOut
		if timedOut && !known {
			limit = d
		}
		if !timedOut && d < cfg.TimeoutRatio*limit {
			continue
		}
		sev := model.SeverityMedium
		if timedOut || d >= limit {
			sev = model.SeverityHigh
		}
		vs := "timeout " + itoa(minutes) + " min"
		switch {
		case timedOut && !known:
			vs = "ended as timed_out; timeout-minutes is not reported by the provider"
		case !known:
			vs = "timeout " + itoa(minutes) + " min (provider default: timeout-minutes is not reported)"
		}
		f := newFinding(in, "REL003", jobTarget(j), "Job used "+f0(d/limit*100)+"% of its timeout", sev, "high")
		f.JobID = j.ID
		f.Vs = vs
		f.Evidence["duration_s"] = metric(d, "s")
		f.Evidence["timeout_s"] = metric(limit, "s")
		f.Evidence["ratio"] = metric(d/limit, "ratio")
		f.Action = model.Action{Kind: "raise_or_cut_timeout", Text: "Shorten the job, or raise its timeout only if the work is meant to take this long: it ran " + f0(d) + " s against a limit of " + f0(limit) + " s."}
		f.Untrusted = map[string]string{"job": j.Name}
		out = append(out, f)
	}
	return out
}

type cost struct{}

func (cost) ID() string { return "CST001" }

func (cost) Needs() []string { return []string{"jobs"} }

func (cost) Detect(in model.Input) []model.Finding {
	cfg := Resolve(in.Config)
	minutes, usd := billed(in)
	if len(minutes) == 0 {
		return nil
	}
	total := 0
	oses := make([]string, 0, len(minutes))
	for os, m := range minutes {
		total += m
		oses = append(oses, os)
	}
	sort.Strings(oses)
	sev := model.SeverityInfo
	over := usd != nil && cfg.BudgetUSD > 0 && *usd > cfg.BudgetUSD
	if over {
		sev = model.SeverityMedium
	}
	title := "Run billed " + itoa(total) + " min"
	f := newFinding(in, "CST001", "run", title, sev, "medium")
	f.Vs = "GitHub standard hosted runner list price; public repositories and self-hosted runners are not billed"
	f.Evidence["billed_min"] = metric(float64(total), "count")
	for _, os := range oses {
		f.Evidence["billed_min_"+os] = metric(float64(minutes[os]), "count")
	}
	if usd != nil {
		f.Evidence["cost"] = metric(*usd, "usd")
		f.Title = title + ", about $" + f2(*usd) + " at list price"
	}
	if over {
		f.Evidence["budget"] = metric(cfg.BudgetUSD, "usd")
		f.Vs = "budget $" + f2(cfg.BudgetUSD)
	}
	f.Action = model.Action{Kind: "review_cost", Text: "Review the longest jobs and the most expensive operating systems first."}
	return []model.Finding{f}
}
