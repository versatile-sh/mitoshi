package tui

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/remote"
)

const (
	remoteRunsEvery = 4 * time.Second
	remoteViewEvery = 2 * time.Second
	remoteTimeout   = 15 * time.Second
	eventError      = "tui.error"
)

type remoteAPI interface {
	Runs(ctx context.Context, repo string) ([]model.RunSummary, error)
	RunView(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error)
	PullRequests(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error)
	PullRequest(ctx context.Context, repo string, number int) (model.PRDetail, error)
}

type remoteHub struct {
	ctx      context.Context
	api      remoteAPI
	runsTick time.Duration
	viewTick time.Duration

	mu    sync.Mutex
	runs  map[string][]model.RunSummary
	tried map[string]bool
}

func newRemoteHub(ctx context.Context, api remoteAPI) *remoteHub {
	return &remoteHub{ctx: ctx, api: api, runsTick: remoteRunsEvery, viewTick: remoteViewEvery, runs: map[string][]model.RunSummary{}, tried: map[string]bool{}}
}

func (h *remoteHub) Runs(repo string) []model.RunSummary {
	h.mu.Lock()
	cached, ok := h.runs[repo]
	tried := h.tried[repo]
	h.tried[repo] = true
	h.mu.Unlock()
	if ok || tried {
		return cached
	}
	rows, err := h.fetchRuns(h.ctx, repo)
	if err != nil {
		return nil
	}
	return rows
}

func (h *remoteHub) fetchRuns(ctx context.Context, repo string) ([]model.RunSummary, error) {
	ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()
	rows, err := h.api.Runs(ctx, repo)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.runs[repo] = rows
	h.mu.Unlock()
	return rows, nil
}

func (h *remoteHub) View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	return h.api.RunView(ctx, repo, id, attempt)
}

func (h *remoteHub) Subscribe(repo string, id int64) (<-chan model.Event, func()) {
	ctx, cancel := context.WithCancel(h.ctx)
	ch := make(chan model.Event, 4)
	go func() {
		defer close(ch)
		if id == 0 {
			h.pollRuns(ctx, repo, ch)
			return
		}
		h.pollView(ctx, repo, id, ch)
	}()
	return ch, cancel
}

func send(ctx context.Context, ch chan<- model.Event, e model.Event) bool {
	select {
	case ch <- e:
		return true
	case <-ctx.Done():
		return false
	}
}

func errorEvent(err error) model.Event {
	return model.Event{Type: eventError, Data: err.Error()}
}

func (h *remoteHub) pollRuns(ctx context.Context, repo string, ch chan<- model.Event) {
	var last []model.RunSummary
	first := true
	tick := time.NewTicker(h.runsTick)
	defer tick.Stop()
	for {
		rows, err := h.fetchRuns(ctx, repo)
		switch {
		case err != nil && ctx.Err() == nil:
			if !send(ctx, ch, errorEvent(err)) || errors.Is(err, remote.ErrUnauthorized) {
				return
			}
		case err == nil && (first || !reflect.DeepEqual(rows, last)):
			first, last = false, rows
			if !send(ctx, ch, model.Event{Type: model.EventRuns, Data: rows}) {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (h *remoteHub) pollView(ctx context.Context, repo string, id int64, ch chan<- model.Event) {
	var last model.RunView
	first := true
	tick := time.NewTicker(h.viewTick)
	defer tick.Stop()
	for {
		cctx, cancel := context.WithTimeout(ctx, remoteTimeout)
		v, err := h.api.RunView(cctx, repo, id, 0)
		cancel()
		switch {
		case err != nil && ctx.Err() == nil:
			if !send(ctx, ch, errorEvent(err)) || errors.Is(err, remote.ErrUnauthorized) {
				return
			}
		case err == nil && (first || !reflect.DeepEqual(v, last)):
			first, last = false, v
			typ := model.EventRunView
			if v.Run.Status == model.StatusCompleted {
				typ = model.EventRunCompleted
			}
			if !send(ctx, ch, model.Event{Type: typ, Run: &v.Run.RunRef, Data: v}) {
				return
			}
			if typ == model.EventRunCompleted {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

type remotePRs struct{ api remoteAPI }

func (p remotePRs) PullRequests(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	return p.api.PullRequests(ctx, repo, state, limit)
}

func (p remotePRs) PullRequest(ctx context.Context, repo string, number int) (model.PRSummary, error) {
	d, err := p.api.PullRequest(ctx, repo, number)
	return d.PR, err
}

func (p remotePRs) Checks(ctx context.Context, repo, _, _ string) ([]model.Check, error) {
	return nil, errors.New("checks are read through the server")
}

func (p remotePRs) OpenPRCount(ctx context.Context, repo string) (int, error) {
	rows, err := p.api.PullRequests(ctx, repo, model.PRStateOpen, 100)
	return len(rows), err
}

func (p remotePRs) DefaultBranch(context.Context, string) (string, error) {
	return "", errors.New("the default branch is read through the server")
}
