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
)

// Queue serves waiting time per runner label and repository, and saturation from the moment on since which every run was read.
func (s *Handlers) Queue(w http.ResponseWriter, r *http.Request) {
	ask, ok := s.tuningAsk(w, r, false)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	q := s.queueRuns(ctx, ask)
	inv, status := s.runnerInventory(ctx, q.refs)
	rep := queue.Build(q.jobsSince(time.Time{}), q.whole, ask.until, s.now(), inv)
	rep.Runners, rep.Reads, rep.Coverage = status, q.reads, q.coverage
	httpx.WriteJSON(w, http.StatusOK, rep)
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
