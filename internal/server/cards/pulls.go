package cards

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/card"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const mostRunsRead = 12

func (h *Handlers) pullCard(ctx context.Context, t target) (card.Card, bool) {
	if h.cfg.Pull == nil {
		return card.Card{}, false
	}
	pr, held, ok := h.cfg.Pull(ctx, t.repo, int(t.id))
	if !ok {
		return card.Card{}, false
	}
	return card.Pull(h.workOf(pr, held, h.listed(t.repo))), true
}

func (h *Handlers) workOf(pr model.PRSummary, held []model.Check, list []model.RunSummary) (model.PRSummary, []model.Check) {
	runs, first := runsOf(list, pr.HeadSHA)
	others := slices.DeleteFunc(slices.Clone(held), func(c model.Check) bool {
		return slices.ContainsFunc(runs, func(r model.RunSummary) bool { return r.ID == c.RunID })
	})
	endedSince := slices.ContainsFunc(others, func(c model.Check) bool {
		return c.Status != model.StatusCompleted && c.RunID != 0 && c.RunID < first
	})
	countedLongAgo := len(held) == 0 && len(runs) == 0 && pr.Checks.Running+pr.Checks.Queued > 0
	if endedSince || countedLongAgo {
		pr.Checks = model.CheckRollup{}
		return pr, nil
	}
	work := slices.Clone(others)
	for i, r := range runs {
		checks := h.checksOf(r, held, i < mostRunsRead)
		if len(checks) == 0 {
			return pr, append(others, inWhole(runs)...)
		}
		work = append(work, checks...)
	}
	return pr, work
}

func runsOf(list []model.RunSummary, sha string) (runs []model.RunSummary, first int64) {
	newest := map[int64]model.RunSummary{}
	for i, r := range list {
		if i == 0 || r.ID < first {
			first = r.ID
		}
		if last, seen := newest[r.ID]; sha != "" && r.SHA == sha && (!seen || r.Attempt > last.Attempt) {
			newest[r.ID] = r
		}
	}
	return slices.SortedFunc(maps.Values(newest), func(a, b model.RunSummary) int { return cmp.Compare(a.ID, b.ID) }), first
}

func (h *Handlers) checksOf(r model.RunSummary, held []model.Check, mayRead bool) []model.Check {
	held = slices.DeleteFunc(slices.Clone(held), func(c model.Check) bool { return c.RunID != r.ID })
	right := fits(r, held)
	if mayRead && (r.Attempt > 1 || !right) {
		if jobs := h.jobsOf(r); fits(r, jobs) {
			return jobs
		}
	}
	if right {
		return held
	}
	return nil
}

func fits(r model.RunSummary, checks []model.Check) bool {
	n := model.Rollup(checks)
	goesOn := n.Running+n.Queued > 0
	if goesOn || r.Status != model.StatusCompleted {
		return goesOn && r.Status != model.StatusCompleted
	}
	switch model.CheckState(model.Check{Status: r.Status, Conclusion: r.Conclusion}) {
	case "success":
		return n.Success > 0 && n.Failure+n.Cancelled == 0
	case "failure":
		return n.Failure > 0
	case "cancelled":
		return n.Failure+n.Cancelled > 0
	}
	return n.Total > 0
}

func (h *Handlers) jobsOf(r model.RunSummary) (out []model.Check) {
	v, _ := h.known(r.Repo, r.ID, r.Attempt)
	for _, j := range v.Jobs {
		took := j.DurationS
		if j.Kept {
			took = model.Span(j.StartedAt, j.CompletedAt, time.Time{})
		}
		out = append(out, model.Check{Name: j.Name, RunID: r.ID, JobID: j.ID, Status: j.Status, Conclusion: j.Conclusion, StartedAt: j.StartedAt, DurationS: took})
	}
	return out
}

func inWhole(runs []model.RunSummary) (out []model.Check) {
	for _, r := range runs {
		at := r.CreatedAt
		out = append(out, model.Check{Name: model.WorkflowOf(r.Workflow), RunID: r.ID, Status: r.Status, Conclusion: r.Conclusion, StartedAt: &at, DurationS: r.DurationS})
	}
	return out
}
