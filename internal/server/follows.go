package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/versatile-sh/mitoshi/internal/follow"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

const scarceRequests = 100

type followParts struct {
	store  model.Store
	hub    core.Glancer
	sinks  *notify.Notifier
	budget live.Pacer
	left   func() int
	base   string
	shared bool
	zone   *time.Location
	log    *slog.Logger
}

func newFollows(p followParts) *follow.Service {
	kept, ok := p.store.(model.FollowStore)
	if !ok {
		return nil
	}
	return follow.New(follow.Config{
		Store: kept, Shared: p.shared, Zone: p.zone, Log: p.log, Budget: p.requests, Send: p.tell,
		Look: func(ctx context.Context, repo string, id int64, held model.Glimpse, fresh time.Duration) (model.Glimpse, error) {
			got, err := p.hub.Glance(ctx, repo, id, held, fresh)
			if errors.Is(err, live.ErrNotFollowed) {
				err = follow.ErrNotRead
			}
			return got, err
		},
	})
}

func (p followParts) requests() follow.Budget {
	var b follow.Budget
	if p.budget != nil {
		pace := p.budget.Pace()
		if b.Stretch = pace.Stretch; pace.Paused || pace.Exhausted {
			b.Until = pace.Until
		}
	}
	if p.left != nil {
		left := p.left()
		b.Scarce = left >= 0 && left < scarceRequests
	}
	return b
}

func (p followParts) tell(ctx context.Context, sink string, m follow.Message) error {
	st := m.State
	err := p.sinks.SendFollowed(ctx, sink, notify.RunInfo{
		Repo: m.Repo, ID: m.ID, Attempt: st.Attempt, Workflow: st.Workflow, Branch: st.Branch, Title: st.Title, Conclusion: string(st.Conclusion), URL: st.URL,
	}, notify.FollowedRun{
		Number: st.Number, StartedAt: st.StartedAt.UTC(), EndedAt: st.EndedAt.UTC(), DurationS: int(st.EndedAt.Sub(st.StartedAt).Seconds()),
		JobsTotal: st.JobsTotal, JobsFailed: st.JobsFailed, FirstFailure: st.FirstFail, Page: fmt.Sprintf("%s/#/run/%s/%d/%d", p.base, m.Repo, m.ID, st.Attempt),
	})
	if errors.Is(err, notify.ErrNoSink) {
		return follow.ErrNoSink
	}
	return err
}

func runFollows(ctx context.Context, s *follow.Service) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}
