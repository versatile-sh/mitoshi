package tui

import (
	"context"
	"errors"
	"maps"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/sampler"
)

const eventUnread = "tui.unread"

type localHub struct {
	*live.Poller
	src  listing
	news chan struct{}

	mu  sync.Mutex
	why map[string]string
}

type listing struct {
	*github.DiagSource
	done func(repo string, err error)
}

func (l listing) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	runs, err := l.DiagSource.ListRuns(ctx, repo, opt)
	if !errors.Is(err, context.Canceled) {
		l.done(repo, err)
	}
	return runs, err
}

func newLocalHub(c *github.Client, repos []string) *localHub {
	h := &localHub{news: make(chan struct{}, 1), why: map[string]string{}}
	h.src = listing{DiagSource: github.NewDiagSource(github.NewSource(c), c, nil), done: h.listed}
	h.Poller = live.New(live.Options{Repos: repos, Source: h.src, Engine: engine.New(h.src, sampler.GitHubSamples(c))})
	return h
}

func (h *localHub) listed(repo string, err error) {
	why := ""
	if err != nil {
		why = github.Explain(err).Error()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.why[repo] == why {
		return
	}
	h.why[repo] = why
	select {
	case h.news <- struct{}{}:
	default:
	}
}

func (h *localHub) tell(ctx context.Context, send func(tea.Msg)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.news:
			h.mu.Lock()
			why := maps.Clone(h.why)
			h.mu.Unlock()
			for repo, text := range why {
				send(eventMsg{repo: repo, ev: model.Event{Type: eventUnread, Data: text}})
			}
		}
	}
}
