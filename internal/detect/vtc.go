package detect

import (
	"sort"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxVTCFindings = 10

type vtcHints struct{}

func (vtcHints) ID() string { return "VTC001" }

func (vtcHints) Needs() []string { return nil }

func (vtcHints) Detect(in model.Input) []model.Finding {
	type hit struct {
		hint model.VTCHint
		run  model.VTCRun
	}
	var hits []hit
	for _, r := range in.VTC {
		for _, h := range r.Hints {
			if h.Kind != "" && h.Subject != "" {
				hits = append(hits, hit{h, r})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].hint.ImpactMS > hits[j].hint.ImpactMS })
	var out []model.Finding
	seen := map[string]bool{}
	for _, h := range hits {
		target := h.hint.Kind + "/" + h.hint.Subject
		if seen[target] || len(out) == maxVTCFindings {
			continue
		}
		seen[target] = true
		f := newFinding(in, "VTC001", target, "vtc: "+h.hint.Kind+" in "+h.hint.Subject, model.SeverityInfo, "high")
		f.Vs = "found by vtc in its own run, without history"
		f.Evidence["impact"] = metric(float64(h.hint.ImpactMS)/1000, "s")
		f.Evidence["wall"] = metric(float64(h.run.WallMS)/1000, "s")
		if h.hint.ImpactMS > 0 {
			f.Savings = model.Savings{Seconds: ptr(round2(float64(h.hint.ImpactMS) / 1000)), Method: "the impact vtc estimated for this hint"}
		}
		f.Action = model.Action{Kind: "vtc_hint", Text: "Follow the hint vtc printed for this run: it names the package or test and what to change.", Params: map[string]any{"kind": h.hint.Kind, "subject": h.hint.Subject}}
		f.Untrusted = map[string]string{"detail": h.hint.Detail, "subject": h.hint.Subject}
		out = append(out, f)
	}
	return out
}
