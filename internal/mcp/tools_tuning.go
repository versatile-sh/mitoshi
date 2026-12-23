package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/versatile-sh/mitoshi/internal/tuning"
)

const (
	defaultTuningRows = 10
	maxTuningRows     = 40
	maxTuningSteps    = 12
	maxTuningText     = 300
)

// TuningReader reads where the machine time of a window went with the changes worth making, and asks the model of one workflow what a set of changes would do.
type TuningReader interface {
	Tuning(ctx context.Context, repo, since, until string) (tuning.Report, error)
	WhatIf(ctx context.Context, repo, workflow string, edits []string, since, until string) (tuning.WhatIf, error)
}

func init() {
	Register(Spec{
		Name: "get_tuning",
		Description: "Get what to change to make CI faster or cheaper: where the machine time went, what of it was lost (overtaken runs, repeated steps, documentation-only runs, retries) and the next changes with their expected saving per run and per month, how it was estimated, its confidence and the YAML to paste. Nothing is applied. " +
			"With repo and workflow it returns the model of that workflow instead: its jobs, its longest path (critical_path) and its cost today, and with edits what those changes would do to them. Read the check first: error_pct is how far the model is from the measured runs.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"repo":     prop("string", "Repository as owner/name. Default: every repository you can read."),
			"workflow": prop("string", "Workflow name; with repo, returns the model of this workflow."),
			"edits": map[string]any{
				"type": "array", "items": map[string]any{"type": "string"}, "maxItems": tuning.MaxEdits,
				"description": "Changes to try on the workflow: shards:JOB:N, runner:JOB:CLASS, cache:JOB, undep:JOB:NEED, drop:JOB:STEP, split:JOB:STEP or merge:JOB:INTO.",
			},
			"limit": prop("integer", "Maximum rows per list, 1 to 40. Default 10."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getTuning)
}

func getTuning(ctx context.Context, b TuningReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo     string   `json:"repo"`
		Workflow string   `json:"workflow"`
		Edits    []string `json:"edits"`
		Since    string   `json:"since"`
		Until    string   `json:"until"`
		Limit    int      `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, a.Workflow != "" || len(a.Edits) > 0); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultTuningRows, maxTuningRows)
	if err != nil {
		return nil, err
	}
	switch {
	case len(a.Workflow) > maxTuningText:
		return nil, Public(fmt.Sprintf("workflow must be at most %d characters", maxTuningText))
	case len(a.Edits) > 0 && a.Workflow == "":
		return nil, Public("edits need a workflow")
	case len(a.Edits) > tuning.MaxEdits:
		return nil, Public(fmt.Sprintf("at most %d edits can be tried at once", tuning.MaxEdits))
	}
	if a.Since == "" {
		a.Since = defaultWindow
	}
	if a.Workflow != "" {
		ans, err := b.WhatIf(ctx, a.Repo, a.Workflow, a.Edits, a.Since, a.Until)
		if err != nil {
			return nil, err
		}
		return whatIfDoc(ans, limit), nil
	}
	rep, err := b.Tuning(ctx, a.Repo, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	return tuningDoc(rep, limit), nil
}

func flowText(workflow string) map[string]any {
	return map[string]any{"workflow": clipText(workflow, clipLine)}
}

func suggestionRows(list []tuning.Suggestion, limit int) []map[string]any {
	out := make([]map[string]any, 0, min(len(list), limit))
	for _, s := range list[:min(len(list), limit)] {
		text := flowText(s.Workflow)
		text["yaml"], text["edits"] = clipText(s.YAML, clipMessage), clipTexts(s.Edits, tuning.MaxEdits)
		if s.Job != "" {
			text["job"] = clipText(s.Job, clipLine)
		}
		if s.Subject != "" {
			text["subject"] = clipText(s.Subject, clipLine)
		}
		out = append(out, map[string]any{
			"kind": s.Kind, "repo": s.Repo, "title": s.Title, "saving": s.Saving, "method": s.Method, "confidence": s.Confidence, "caution": s.Caution, "untrusted": text,
		})
	}
	return out
}

func tuningDoc(rep tuning.Report, limit int) map[string]any {
	losses := make([]map[string]any, 0, min(len(rep.Losses), limit))
	for _, l := range rep.Losses[:min(len(rep.Losses), limit)] {
		text := flowText(l.Workflow)
		if l.Step != "" {
			text["step"] = clipText(l.Step, clipLine)
		}
		losses = append(losses, map[string]any{
			"kind": l.Kind, "repo": l.Repo, "runs": l.Runs, "runs_read": l.Of, "runner_s": l.RunnerS, "cost_micros": l.CostMicros, "share_pct": l.Pct, "detector": l.Detector, "untrusted": text,
		})
	}
	flows := make([]map[string]any, 0, min(len(rep.Workflows), limit))
	for _, w := range rep.Workflows[:min(len(rep.Workflows), limit)] {
		row := map[string]any{"repo": w.Repo, "rate": w.Rate, "untrusted": flowText(w.Workflow)}
		if w.Reason != "" {
			row["no_model"] = w.Reason
		} else {
			row["check"] = w.Check
		}
		flows = append(flows, row)
	}
	return map[string]any{
		"runner_s": rep.Map.RunnerS, "cost_micros": rep.Map.CostMicros, "runs": rep.Map.Runs, "runs_read": rep.Map.Analysed, "kinds": rep.Map.Kinds,
		"suggestions": suggestionRows(rep.Suggestions, limit), "suggestions_total": len(rep.Suggestions), "losses": losses, "losses_total": len(rep.Losses),
		"workflows": flows, "workflows_total": len(rep.Workflows), "micros_per_unit": rep.MicrosPerUnit, "partial_before": rep.PartialBefore,
		"coverage": rep.Coverage, "reads": rep.Reads, "notice": UntrustedNotice,
	}
}

type planDoc struct {
	WallS       float64        `json:"wall_s"`
	RunnerS     float64        `json:"runner_s"`
	Minutes     int            `json:"minutes"`
	CostMicros  int64          `json:"cost_micros"`
	MachinesMax int            `json:"machines_max"`
	Untrusted   map[string]any `json:"untrusted"`
}

func planOf(p *tuning.Plan) *planDoc {
	if p == nil {
		return nil
	}
	return &planDoc{WallS: p.WallS, RunnerS: p.RunnerS, Minutes: p.Minutes, CostMicros: p.CostMicros, MachinesMax: p.MachinesMax, Untrusted: map[string]any{"critical_path": clipTexts(p.Critical, maxTuningRows)}}
}

func whatIfDoc(a tuning.WhatIf, limit int) map[string]any {
	jobs := make([]map[string]any, 0, len(a.Jobs))
	for _, j := range a.Jobs[:min(len(a.Jobs), maxTuningRows)] {
		steps := make([]map[string]any, 0, min(len(j.Steps), maxTuningSteps))
		for _, s := range j.Steps[:min(len(j.Steps), maxTuningSteps)] {
			steps = append(steps, map[string]any{"name": clipText(s.Name, clipLine), "kind": s.Kind, "s": s.S})
		}
		jobs = append(jobs, map[string]any{
			"machines": j.Machines, "wait_s": j.WaitS, "duration_s": j.DurationS, "ceiling_s": j.CeilingS, "critical": j.Critical, "can_be_sharded": j.Shardable, "cache_gain_s": j.CacheGainS, "usage": j.Usage,
			"untrusted": map[string]any{"id": clipText(j.ID, clipLine), "needs": clipTexts(j.Needs, maxTuningRows), "runner": clipText(j.Class, clipLine), "steps": steps},
		})
	}
	ideas := make([]map[string]any, 0, min(len(a.Ideas), limit))
	for _, i := range a.Ideas[:min(len(a.Ideas), limit)] {
		ideas = append(ideas, map[string]any{"kind": i.Kind, "wall_s": i.WallS, "runner_s": i.RunnerS, "cost_micros": i.CostMicros, "best_case": i.BestCase, "untrusted": map[string]any{"edits": clipTexts(i.Edits, tuning.MaxEdits)}})
	}
	text := flowText(a.Workflow)
	text["edits"] = clipTexts(a.Edits, tuning.MaxEdits)
	return map[string]any{
		"repo": a.Repo, "no_model": a.Reason, "check": a.Check, "rate": a.Rate, "today": planOf(a.Today), "after": planOf(a.After), "assumptions": a.Assumptions, "jobs": jobs, "jobs_total": len(a.Jobs), "ideas": ideas,
		"micros_per_unit": a.MicrosPerUnit, "coverage": a.Coverage, "reads": a.Reads, "untrusted": text, "notice": UntrustedNotice,
	}
}

func clipTexts(list []string, most int) []string {
	out := make([]string, 0, min(len(list), most))
	for _, t := range list[:min(len(list), most)] {
		out = append(out, clipText(t, clipLine))
	}
	return out
}
