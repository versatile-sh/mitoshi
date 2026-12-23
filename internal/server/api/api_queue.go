package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/queue"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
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
	repos, ok := s.readableRepos(w, r, org, rbac.ActionReadRuns)
	if !ok {
		return
	}
	refs, truncated := s.statsTargets(repos, since, until, "", "", true)
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	views, failed, pending := s.lightRuns(actx, refs)
	now := s.now()
	if until.IsZero() {
		until = now
	}
	inv, status := s.runnerInventory(actx, refs)
	rep := BuildQueue(views, since, until, now, inv)
	rep.Runners = status
	rep.Coverage = model.StatsCoverage{RunsConsidered: len(refs), RunsAnalysed: len(views), RunsFailed: failed, Truncated: truncated, Pending: pending}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

// BuildQueue builds the queue report of the given runs.
func BuildQueue(views []model.RunView, since, until, now time.Time, inv queue.Inventory) model.QueueReport {
	var entries []queue.Entry
	for _, v := range views {
		for _, jv := range v.Jobs {
			entries = append(entries, queue.Entry{Repo: v.Run.Repo, Job: jv.Job})
		}
	}
	return queue.Build(entries, since, until, now, inv)
}

const runnerWorkers = 4

func (s *Handlers) runnerInventory(ctx context.Context, refs []scanRef) (queue.Inventory, model.QueueRunners) {
	src, ok := s.deps.Source.(model.RunnerSource)
	if !ok {
		return queue.Inventory{}, model.QueueRunners{Reason: "this source does not list runners"}
	}
	var repos []string
	for _, ref := range refs {
		if !slices.Contains(repos, ref.repo) {
			repos = append(repos, ref.repo)
		}
	}
	lists := make([][]model.RunnerInfo, len(repos))
	errs := make([]error, len(repos))
	var wg sync.WaitGroup
	sem := make(chan struct{}, runnerWorkers)
	for i, repo := range repos {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			lists[i], errs[i] = s.runnersOf(ctx, src, repo)
		}()
	}
	wg.Wait()
	var status model.QueueRunners
	inv := queue.Inventory{}
	seen := map[int64]bool{}
	for i := range repos {
		if errs[i] != nil {
			status.Unavailable++
			if status.Reason == "" {
				status.Reason = runnerReason(errs[i])
			}
			continue
		}
		status.Read++
		inv.Read = true
		for _, r := range lists[i] {
			if !seen[r.ID] {
				seen[r.ID] = true
				inv.Runners = append(inv.Runners, r)
			}
		}
	}
	return inv, status
}

func runnerReason(err error) string {
	var api *github.APIError
	var rate *github.RateLimitError
	switch {
	case errors.As(err, &api) && (api.Status == http.StatusForbidden || api.Status == http.StatusNotFound):
		return "the token cannot list self-hosted runners (HTTP " + strconv.Itoa(api.Status) + "); it needs admin access to the repository or organization"
	case errors.As(err, &rate):
		return "GitHub rate limit reached before the runners could be listed"
	case errors.Is(err, errors.ErrUnsupported):
		return "this source does not list runners"
	}
	return "the runner list could not be read"
}

const runnersTTL = 2 * time.Minute

type runnerList struct {
	runners []model.RunnerInfo
	err     error
}

func (s *Handlers) runnersOf(ctx context.Context, src model.RunnerSource, repo string) ([]model.RunnerInfo, error) {
	l, err := s.runnerCache.Of(ctx, repo, func(ctx context.Context) (runnerList, error) {
		rs, err := src.Runners(ctx, repo)
		return runnerList{runners: rs, err: err}, ctx.Err()
	})
	return l.runners, cmp.Or(l.err, err)
}
