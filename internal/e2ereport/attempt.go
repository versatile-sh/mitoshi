package e2ereport

import (
	"cmp"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func lastAttempts(artifacts []*Artifact) map[string]int {
	last := map[string]int{}
	for _, a := range artifacts {
		for _, r := range a.Reports {
			last[r.Split] = max(last[r.Split], r.Attempt)
		}
	}
	return last
}

func (s source) origin(fromAttempt int) int {
	made, old := s.from.Attempt, s.from.Earlier
	if n := s.report.Attempt; n > 0 && (made == 0 || n < made) {
		made, old = n, old || made > 0
	}
	switch {
	case fromAttempt > 0 && (made == 0 || fromAttempt < made):
		return fromAttempt
	case old:
		return made
	}
	return 0
}

func (s source) ran() bool {
	return s.origin(0) == 0 && (len(s.report.Tests) == 0 || slices.ContainsFunc(s.report.Tests, func(t model.E2ETestRecord) bool {
		return s.origin(t.Test.FromAttempt) == 0
	}))
}

func partFrom(r *Report, t model.E2ETest, from, to int) part {
	return part{report: r, from: from, to: to, took: t.DurationMS, attempt: t.FromAttempt, outcome: t.Outcome, retries: t.Retries}
}

func bothFrom(a, b int) int {
	if a == 0 || b == 0 {
		return 0
	}
	return max(a, b)
}

func earlier(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.Before(*a)) {
		return b
	}
	return a
}

func (h *held) origin() (int, *model.E2ERan) {
	last := 0
	for _, p := range h.parts {
		last = max(last, p.attempt)
	}
	if last == 0 {
		return 0, nil
	}
	own := slices.DeleteFunc(slices.Clone(h.parts), func(p part) bool { return p.attempt > 0 })
	if len(own) == 0 {
		return last, nil
	}
	ran := &model.E2ERan{Outcome: own[0].outcome, DurationMS: longest(own), Retries: own[0].retries}
	for _, p := range own[1:] {
		ran.Outcome = worse(ran.Outcome, p.outcome)
		ran.Retries = mostRetries(ran.Retries, p.retries)
	}
	return 0, ran
}

func mostRetries(a, b *int) *int {
	if a == nil || b == nil {
		return nil
	}
	return ptr(max(*a, *b))
}

func (m *merger) carried(run model.E2ERun, tests []model.E2ETestRecord) []model.E2ECarried {
	by := map[int]*model.E2ECarried{}
	at := func(attempt int) *model.E2ECarried {
		if by[attempt] == nil {
			by[attempt] = &model.E2ECarried{FromAttempt: attempt, Shards: []int{}}
		}
		return by[attempt]
	}
	for _, t := range tests {
		if t.Test.FromAttempt > 0 {
			at(t.Test.FromAttempt).Tests++
		}
		for _, a := range t.Attempts {
			if a.FromAttempt > 0 {
				at(a.FromAttempt)
			}
		}
	}
	for _, s := range run.Specs {
		if s.FromAttempt > 0 && s.NotRunReason == "" {
			at(s.FromAttempt).Specs++
		}
	}
	shards := map[int]int{}
	for _, s := range m.used {
		n := s.origin(0)
		if known, seen := shards[s.report.Shard]; seen {
			n = bothFrom(known, n)
		}
		shards[s.report.Shard] = n
	}
	delete(shards, 0)
	for shard, attempt := range shards {
		if attempt > 0 {
			at(attempt).Shards = append(at(attempt).Shards, shard)
		}
	}
	var out []model.E2ECarried
	for _, c := range by {
		slices.Sort(c.Shards)
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b model.E2ECarried) int { return cmp.Compare(a.FromAttempt, b.FromAttempt) })
	return out
}
