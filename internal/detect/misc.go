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
	for _, j := range in.Run.Ran() {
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
		f := newFinding(in, "SET001", jobTarget(j), "Getting ready takes "+percentOf(setup, jd)+" of this job", model.SeverityLow, "low")
		f.JobID = j.ID
		f.Happened = dur(setup) + " of " + dur(jd) + " went into setting up tools, not into the work itself."
		f.Vs = "the whole job, " + dur(jd)
		f.Evidence["setup_s"] = metric(setup, "s")
		f.Evidence["job_s"] = metric(jd, "s")
		f.Evidence["share"] = metric(setup/jd, "ratio")
		f.Savings = model.Savings{Seconds: ptr(round2(setup)), Method: "at most: all of this time gone; a cache or a prepared image wins back a part of it"}
		f.Action = model.Action{Kind: "reduce_setup", Text: "Keep the tools in a cache or in a prepared image."}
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
		title, said := "A cache step takes "+dur(e.maxS), ""
		if n := len(e.jobs); n > 1 {
			title, said = "A cache step takes up to "+dur(e.maxS)+inJobs(n), dur(e.totalS)+" in all. "
		}
		f := newFinding(in, "CAC001", k, title, model.SeverityLow, "low")
		f.JobID, f.Step = e.worst.ID, e.number
		f.Happened = said + "A cache that is never found, or is too big, costs more than it saves."
		f.Vs = "a cache step of less than " + dur(stepMin)
		f.Evidence["jobs"] = metric(float64(len(e.jobs)), "count")
		f.Evidence["step_s"] = metric(e.maxS, "s")
		f.Evidence["total_step_s"] = metric(e.totalS, "s")
		f.Action = model.Action{Kind: "review_cache", Text: "Look whether the cache is found, and how big it is."}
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
		may := hoursOrMinutes(minutes)
		title, said, vs := "A job used "+percentOf(d, limit)+" of its time limit", took(finished(j), d)+" of the "+may+" it may take. GitHub stops a job that runs longer.", "a limit of "+may
		switch {
		case timedOut && !known:
			title, said, vs = "A job ran into its time limit", "It ran "+dur(d)+", then GitHub stopped it.", "the time limit of the job"
		case !known:
			vs = "the limit of GitHub, " + may
			said = took(finished(j), d) + ". The limit of GitHub is " + may + ", as long as the workflow names none."
		case timedOut || d >= limit:
			title, said = "A job ran into its time limit", "It ran "+dur(d)+", and its limit is "+may+". GitHub stops a job that runs longer."
		}
		f := newFinding(in, "REL003", jobTarget(j), title, sev, "high")
		f.JobID = j.ID
		f.Happened = said
		f.Vs = vs
		f.Evidence["duration_s"] = metric(d, "s")
		f.Evidence["timeout_s"] = metric(limit, "s")
		f.Evidence["ratio"] = metric(d/limit, "ratio")
		f.Action = model.Action{Kind: "raise_or_cut_timeout", Text: "Make the job shorter. Raise the limit only if the work is meant to take this long."}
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
	f := newFinding(in, "CST001", "run", "This run took "+minutesText(total)+" of paid machines", sev, "medium")
	f.Happened = "It adds up to " + minutesText(total) + ", each job rounded up to a full one. GitHub bills neither public repositories nor machines of your own."
	f.Vs = "the list price of GitHub's standard machines"
	f.Evidence["billed_min"] = metric(float64(total), "count")
	for _, os := range oses {
		f.Evidence["billed_min_"+os] = metric(float64(minutes[os]), "count")
	}
	if usd != nil {
		f.Evidence["cost"] = metric(*usd, "usd")
		f.Title = "This run cost about " + dollars(*usd) + " at list price"
		if in.Run.Status != model.StatusCompleted {
			f.Title = "This run has cost about " + dollars(*usd) + " so far, at list price"
		}
	}
	if over {
		f.Evidence["budget"] = metric(cfg.BudgetUSD, "usd")
		f.Vs = "a budget of " + dollars(cfg.BudgetUSD)
		f.Happened = "That is over the budget of " + dollars(cfg.BudgetUSD) + ". " + f.Happened
	}
	f.Action = model.Action{Kind: "review_cost", Text: "Start with the longest jobs."}
	if minutes["macos"]+minutes["windows"] > 0 {
		f.Action.Text += " macOS and Windows machines cost more per minute than Linux."
	}
	return []model.Finding{f}
}

func minutesText(n int) string {
	if n == 1 {
		return "1 minute"
	}
	return itoa(n) + " minutes"
}
