package e2ereport

import (
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const sameTimeMS = 2

type alike struct {
	keys  map[digest]int
	words map[digest][]int
	taken map[int]*Report
}

func newAlike(tool string) *alike {
	if !unitReport(&Report{Framework: tool}) {
		return nil
	}
	x := &alike{keys: map[digest]int{}, taken: map[int]*Report{}}
	switch tool {
	case model.StackJest, model.StackVitest, model.StackNode, model.StackMocha:
		x.words = map[digest][]int{}
	}
	return x
}

func keyOf(t model.E2ETest) digest { return digestOf(t.Project, model.TestKey(t.Spec, t.TitlePath...)) }

func (x *alike) add(t model.E2ETest, r *Report, at int) {
	if key := keyOf(t); x.keys[key] == 0 {
		x.keys[key] = at + 1
	}
	if x.words != nil && r.Source != model.E2ESourceTAP {
		key := digestOf(model.TestKey("", t.TitlePath...))
		x.words[key] = append(x.words[key], at)
	}
}

func (x *alike) find(tests []held, t model.E2ETest, r *Report, at int, seen bool) (int, bool, bool) {
	if !seen {
		if i := x.keys[keyOf(t)] - 1; i >= 0 && tests[i].parts[0].report.Source != r.Source {
			at, seen = i, true
		}
	}
	if !seen {
		at, seen = x.sameWords(tests, t, r)
	}
	if !seen {
		return 0, false, false
	}
	h := &tests[at]
	hidden := t.Outcome == model.E2EFailed && h.Test.Outcome != model.E2EFailed
	return at, true, h.parts[0].report.rank() > r.rank() && !hidden
}

func (x *alike) sameWords(tests []held, t model.E2ETest, r *Report) (int, bool) {
	if x.words == nil {
		return 0, false
	}
	for _, key := range []digest{digestOf(model.TestKey("", t.TitlePath...)), digestOf(model.TestKey("", append([]string{t.Spec}, t.TitlePath...)...))} {
		for _, i := range x.words[key] {
			h := &tests[i]
			if h.parts[0].report.rank() <= r.rank() || x.taken[i] == r || !sameResult(h.Test, t) {
				continue
			}
			x.taken[i] = r
			return i, true
		}
	}
	return 0, false
}

func sameResult(a, b model.E2ETest) bool {
	if a.Outcome != b.Outcome && (a.Outcome != model.E2EFlaky || b.Outcome != model.E2EPassed) {
		return false
	}
	apart := known(a.DurationMS) - known(b.DurationMS)
	return a.DurationMS == nil || b.DurationMS == nil || a.Outcome == model.E2EFlaky || (apart <= sameTimeMS && apart >= -sameTimeMS)
}

func (m *merger) copied(r *Report) bool {
	return len(r.Tests) > 0 && !slices.ContainsFunc(r.Tests, func(t model.E2ETestRecord) bool {
		i, seen := m.index[t.Test.ID]
		return !seen || !slices.ContainsFunc(m.tests[i].parts, func(p part) bool {
			return p.report.Source == r.Source && p.outcome == t.Test.Outcome && same(p.took, t.Test.DurationMS) &&
				same(p.report.StartedAt, r.StartedAt) && p.report.Shard == r.Shard
		})
	})
}

func (m *merger) tellWhere() {
	names := map[*Report]string{}
	for _, s := range m.used {
		names[s.report] = s.machine
	}
	for i := range m.tests {
		h := &m.tests[i]
		if len(h.parts) < 2 || (h.Test.Outcome != model.E2EFailed && h.Test.Outcome != model.E2EFlaky) ||
			!slices.ContainsFunc(h.parts, func(p part) bool { return p.from == p.to }) {
			continue
		}
		var all []model.E2EAttempt
		for _, p := range h.parts {
			if p.from < p.to {
				all = append(all, h.Attempts[p.from:p.to]...)
				continue
			}
			only := model.E2ETestRecord{Test: model.E2ETest{Outcome: p.outcome, DurationMS: p.took, FromAttempt: p.attempt}}.Tries()
			for j := range only {
				only[j].Machine, only[j].Shard = names[p.report], p.report.Shard
			}
			all = append(all, only...)
		}
		h.Attempts = all
	}
}
