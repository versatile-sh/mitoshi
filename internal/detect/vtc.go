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
		words := hintWords(h.hint.Kind)
		f := newFinding(in, "VTC001", target, words.title, model.SeverityInfo, "high")
		f.Happened = "vtc saw this while it ran the tests."
		if h.hint.ImpactMS > 0 {
			f.Happened = "vtc saw this while it ran the tests. By its count " + dur(float64(h.hint.ImpactMS)/1000) + " could be saved."
		}
		f.Vs = "vtc measured it in this run"
		f.Evidence["impact"] = metric(float64(h.hint.ImpactMS)/1000, "s")
		f.Evidence["wall"] = metric(float64(h.run.WallMS)/1000, "s")
		if h.hint.ImpactMS > 0 {
			f.Savings = model.Savings{Seconds: ptr(round2(float64(h.hint.ImpactMS) / 1000)), Method: "what vtc counted for this hint"}
		}
		f.Action = model.Action{Kind: "vtc_hint", Text: words.advice, Params: map[string]any{"kind": h.hint.Kind, "subject": h.hint.Subject}}
		f.Untrusted = map[string]string{"detail": h.hint.Detail, "subject": h.hint.Subject}
		out = append(out, f)
	}
	return out
}

type hintText struct{ title, advice string }

var hintTexts = map[string]hintText{
	"slow-tests":      {"A few tests take most of the test time", "Look at the slowest tests first and give them less to do."},
	"slow-package":    {"One package takes most of the test time", "Look at the slowest tests of the package first and give them less to do."},
	"dominant-test":   {"One test takes most of the time of its package", "Split the test into parts that can run at the same time."},
	"setup-heavy":     {"Tests spend much of their time on getting ready", "Prepare once what these tests share, or only in the tests that need it."},
	"serial-package":  {"Tests that could run together run one by one", "Let the tests that do not touch each other run at the same time."},
	"wait-bound":      {"Tests spend their time waiting", "Replace pauses by a signal or a fake clock, and keep the network and the disk out of unit tests."},
	"shard-imbalance": {"One part of the tests takes much longer", "Split the longest package by test, so that its parts can run on several machines."},
}

func hintWords(kind string) hintText {
	if w, ok := hintTexts[kind]; ok {
		return w
	}
	return hintText{"vtc has a hint about this run", "Follow the hint in the log of the job: it names the package or the test, and what to change."}
}
