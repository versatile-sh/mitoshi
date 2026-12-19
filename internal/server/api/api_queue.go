package api

import (
	"context"
	"net/http"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/queue"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// Queue serves queue wait per runner label and repository, and saturation over the selected time range.
func (s *Handlers) Queue(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	repos, ok := s.readableRepos(w, r, org)
	if !ok {
		return
	}
	refs, truncated := s.statsTargets(repos, since, until, "", "", true)
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	views, failed := s.analysedRuns(actx, refs)
	now := s.now()
	if until.IsZero() {
		until = now
	}
	rep := BuildQueue(views, since, until, now)
	rep.Coverage = model.StatsCoverage{RunsConsidered: len(refs), RunsAnalysed: len(views), RunsFailed: failed, Truncated: truncated}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

// BuildQueue builds the queue report of the given runs.
func BuildQueue(views []model.RunView, since, until, now time.Time) model.QueueReport {
	var entries []queue.Entry
	for _, v := range views {
		for _, jv := range v.Jobs {
			entries = append(entries, queue.Entry{Repo: v.Run.Repo, Job: jv.Job})
		}
	}
	return queue.Build(entries, since, until, now)
}
