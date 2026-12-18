package detect

import (
	"sort"
	"strconv"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

func itoa(i int) string { return strconv.Itoa(i) }

type setupOverhead struct{}

func (setupOverhead) ID() string { return "SET001" }

func (setupOverhead) Needs() []string { return []string{"jobs"} }

func (setupOverhead) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	var out []model.Finding
	for _, j := range in.Run.Jobs {
		jd := JobDurationS(j, now)
		if jd < 60 {
			continue
		}
		var setup float64
		for _, s := range j.Steps {
			if StepKind(s.Name) == KindSetup {
				setup += StepDurationS(s, now)
			}
		}
		if setup <= 0.25*jd {
			continue
		}
		f := newFinding(in, "SET001", jobTarget(j), "Setup steps take "+f0(setup/jd*100)+"% of the job", model.SeverityLow, "low")
		f.JobID = j.ID
		f.Vs = "job duration " + f0(jd) + " s; rule: setup above 25% of a job of at least 60 s"
		f.Evidence["setup_s"] = metric(setup, "s")
		f.Evidence["job_s"] = metric(jd, "s")
		f.Evidence["share"] = metric(setup/jd, "ratio")
		f.Savings = model.Savings{Seconds: ptr(round2(setup)), Method: "upper bound: all setup time removed; a cache or a prebuilt image recovers part of it"}
		f.Action = model.Action{Kind: "reduce_setup", Text: "Cache the toolchain or move setup into a prebuilt image."}
		f.Untrusted = map[string]string{"job": j.Name}
		out = append(out, f)
	}
	return out
}

type cacheCost struct{}

func (cacheCost) ID() string { return "CAC001" }

func (cacheCost) Needs() []string { return []string{"jobs"} }

func (cacheCost) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	var out []model.Finding
	for _, j := range in.Run.Jobs {
		for _, s := range j.Steps {
			d := StepDurationS(s, now)
			if StepKind(s.Name) != KindCache || d < 30 {
				continue
			}
			f := newFinding(in, "CAC001", stepTarget(j, s), "Cache step took "+f0(d)+" s", model.SeverityLow, "low")
			f.JobID, f.Step = j.ID, s.Number
			f.Vs = "30 s rule"
			f.Evidence["step_s"] = metric(d, "s")
			f.Action = model.Action{Kind: "review_cache", Text: "Check the cache key and size: a slow restore or save often means a miss or an oversized cache."}
			f.Untrusted = map[string]string{"job": j.Name, "step": s.Name}
			out = append(out, f)
		}
	}
	return out
}

type timeoutProximity struct{}

func (timeoutProximity) ID() string { return "REL003" }

func (timeoutProximity) Needs() []string { return []string{"jobs"} }

func (timeoutProximity) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	cfg := Resolve(in.Config)
	var out []model.Finding
	for _, j := range in.Run.Jobs {
		if j.StartedAt == nil || skippedJob(j) {
			continue
		}
		minutes := j.TimeoutMinutes
		if minutes <= 0 {
			minutes = 360
		}
		limit := float64(minutes) * 60
		d := JobDurationS(j, now)
		if d < cfg.TimeoutRatio*limit {
			continue
		}
		sev := model.SeverityMedium
		if d >= limit {
			sev = model.SeverityHigh
		}
		f := newFinding(in, "REL003", jobTarget(j), "Job used "+f0(d/limit*100)+"% of its timeout", sev, "high")
		f.JobID = j.ID
		f.Vs = "timeout " + itoa(minutes) + " min"
		f.Evidence["duration_s"] = metric(d, "s")
		f.Evidence["timeout_s"] = metric(limit, "s")
		f.Evidence["ratio"] = metric(d/limit, "ratio")
		f.Action = model.Action{Kind: "raise_or_cut_timeout", Text: "Shorten the job or raise its timeout before it is cancelled."}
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
