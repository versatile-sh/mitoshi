package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/queue"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	replayRuns   = 100
	spreadRuns   = 50
	maxOffsetMin = 14 * 60
)

func planRuns(runs []finishedRun) (picked []finishedRun, whole int) {
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b finishedRun) int { return b.CreatedAt.Compare(a.CreatedAt) })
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

// QueuePlan serves the wait by weekday and hour, and what more or fewer runners would have done to it. offset_min shifts the hours from UTC to those of the reader.
func (s *Handlers) QueuePlan(w http.ResponseWriter, r *http.Request) {
	offset := 0
	if v := r.URL.Query().Get("offset_min"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < -maxOffsetMin || n > maxOffsetMin {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "offset_min must be the minutes from UTC, at most 14 hours")
			return
		}
		offset = n
	}
	ask, ok := s.tuningAsk(w, r, false)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	p := s.past(ctx, ask.repos, ask.since)
	listed := s.finished(p, ask.filter, ask.since, ask.until)
	picked, whole := planRuns(listed)
	refs := make([]scanRef, len(picked))
	since := ask.since
	for i, l := range picked {
		refs[i] = scanRef{repo: l.Repo, rs: l.summary()}
		if i == whole-1 && whole < len(picked) {
			since = l.CreatedAt
		}
	}
	for _, at := range p.reach() {
		if at.After(since) {
			since = at
		}
	}
	views, failed, pending := s.lightRuns(ctx, refs)
	all, tail := []queue.Entry{}, []queue.Entry{}
	for _, v := range views {
		for _, jv := range v.Jobs {
			e := queue.Entry{Repo: v.Run.Repo, Job: jv.Job}
			all = append(all, e)
			if !v.Run.CreatedAt.Before(since) {
				tail = append(tail, e)
			}
		}
	}
	inv, status := s.runnerInventory(ctx, refs)
	cut := failed+pending > 0 || p.state.Read < p.state.Repositories || ask.filter != runFilter{}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, model.QueuePlan{
		Heat: queue.Heat(all, time.Duration(offset)*time.Minute), Capacity: queue.Capacity(tail, inv, cut), ReplayedSince: since, Runners: status, Reads: p.state,
		Coverage: model.StatsCoverage{RunsConsidered: len(listed), RunsAnalysed: len(views), RunsFailed: failed, Truncated: len(refs) < len(listed), Pending: pending},
	})
}
