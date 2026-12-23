package api

import (
	"context"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/queue"
)

const (
	replayRuns = 100
	spreadRuns = 50
)

func planRuns(runs []scanRef) (picked []scanRef, whole int) {
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b scanRef) int { return b.rs.CreatedAt.Compare(a.rs.CreatedAt) })
	if len(runs) <= replayRuns+spreadRuns {
		return runs, len(runs)
	}
	picked = append(picked, runs[:replayRuns]...)
	rest := runs[replayRuns:]
	for i := range spreadRuns {
		picked = append(picked, rest[i*len(rest)/spreadRuns])
	}
	return picked, replayRuns
}

type queueRuns struct {
	refs     []scanRef
	views    []model.RunView
	whole    time.Time
	cut      bool
	reads    model.ReadState
	coverage model.StatsCoverage
}

func (s *Handlers) queueRuns(ctx context.Context, ask tuningAsk) queueRuns {
	p := s.past(ctx, ask.repos, ask.since)
	listed := s.begun(p, ask.filter, ask.since, ask.until)
	refs, whole := planRuns(listed)
	out := queueRuns{refs: refs, whole: ask.since, reads: p.state}
	if whole < len(refs) {
		out.whole = refs[whole-1].rs.CreatedAt
	}
	for _, at := range p.reach() {
		if at.After(out.whole) {
			out.whole = at
		}
	}
	views, failed, pending := s.lightRuns(ctx, refs)
	out.views = views
	out.cut = failed+pending > 0 || p.state.Read < p.state.Repositories || ask.filter != runFilter{}
	out.coverage = model.StatsCoverage{RunsConsidered: len(listed), RunsAnalysed: len(views), RunsFailed: failed, Truncated: len(refs) < len(listed), Pending: pending}
	return out
}

func (q queueRuns) jobsSince(since time.Time) []queue.Entry {
	out := []queue.Entry{}
	for _, v := range q.views {
		if v.Run.CreatedAt.Before(since) {
			continue
		}
		for _, j := range withJobs(v).Executions() {
			out = append(out, queue.Entry{Repo: v.Run.Repo, Job: j})
		}
	}
	return out
}
