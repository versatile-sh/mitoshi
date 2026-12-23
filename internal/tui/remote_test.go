package tui

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/remote"
)

type fakeAPI struct {
	mu      sync.Mutex
	runs    []model.RunSummary
	view    model.RunView
	err     error
	listed  int
	viewReq int
}

func (f *fakeAPI) Runs(context.Context, string) ([]model.RunSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listed++
	return f.runs, f.err
}

func (f *fakeAPI) RunView(context.Context, string, int64, int) (model.RunView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.viewReq++
	return f.view, f.err
}

func (f *fakeAPI) PullRequests(context.Context, string, string, int) ([]model.PRSummary, error) {
	return []model.PRSummary{{Number: 7}}, f.err
}

func (f *fakeAPI) PullRequest(context.Context, string, int) (model.PRDetail, error) {
	return model.PRDetail{PR: model.PRSummary{Number: 7}}, f.err
}

func fastHub(ctx context.Context, api remoteAPI) *remoteHub {
	h := newRemoteHub(ctx, api)
	h.runsTick, h.viewTick = time.Millisecond, time.Millisecond
	return h
}

func next(t *testing.T, ch <-chan model.Event) model.Event {
	t.Helper()
	select {
	case e, ok := <-ch:
		if !ok {
			t.Fatal("channel closed")
		}
		return e
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
	}
	return model.Event{}
}

func TestRemoteHubSendsRunsOnlyWhenTheyChange(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api := &fakeAPI{runs: fixtureSummaries()}
	ch, stop := fastHub(ctx, api).Subscribe("versatile-sh/vtc", 0)
	defer stop()
	first := next(t, ch)
	rows, ok := first.Data.([]model.RunSummary)
	if first.Type != model.EventRuns || !ok || len(rows) != len(fixtureSummaries()) {
		t.Fatalf("first event = %+v", first)
	}
	api.mu.Lock()
	api.runs = api.runs[:2]
	api.mu.Unlock()
	second := next(t, ch)
	if got := second.Data.([]model.RunSummary); len(got) != 2 {
		t.Fatalf("second event rows = %d", len(got))
	}
}

func TestRemoteHubSendsTheRunsAgainAfterAFailedReading(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api := &fakeAPI{runs: fixtureSummaries()}
	ch, stop := fastHub(ctx, api).Subscribe("versatile-sh/vtc", 0)
	defer stop()
	for _, step := range []struct {
		err  error
		want string
	}{{nil, model.EventRuns}, {errors.New("no route to host"), eventUnread}, {nil, model.EventRuns}} {
		api.mu.Lock()
		api.err = step.err
		api.mu.Unlock()
		for e := next(t, ch); e.Type != step.want; e = next(t, ch) {
			if e.Type != eventUnread {
				t.Fatalf("event = %+v, want %s", e, step.want)
			}
		}
	}
}

func TestRemoteHubStopsAfterARejectedSession(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api := &fakeAPI{err: remote.ErrUnauthorized}
	ch, _ := fastHub(ctx, api).Subscribe("o/r", 0)
	e := next(t, ch)
	if e.Type != eventUnread {
		t.Fatalf("event = %+v", e)
	}
	select {
	case _, open := <-ch:
		if open {
			t.Fatal("unexpected second event")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("poll loop kept running after a 401")
	}
}

func TestRemoteHubFollowsARunUntilItCompletes(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v := fixtureView(t)
	v.Run.Status = model.StatusCompleted
	api := &fakeAPI{view: v}
	ch, _ := fastHub(ctx, api).Subscribe("versatile-sh/vtc", 5)
	if e := next(t, ch); e.Type != model.EventRunCompleted {
		t.Fatalf("event = %+v", e)
	}
	if _, open := <-ch; open {
		t.Fatal("channel stayed open after completion")
	}
}

func TestRemoteHubRunsNeverDoesIO(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{err: errors.New("down")}
	h := fastHub(context.Background(), api)
	if h.Runs("o/r") != nil || h.Runs("o/r") != nil {
		t.Fatal("expected no rows")
	}
	if api.listed != 0 {
		t.Fatalf("listed %d times; Runs runs on the UI goroutine and must not fetch", api.listed)
	}
}

func TestRemotePRsAdaptsTheServerAPI(t *testing.T) {
	t.Parallel()
	p := remotePRs{api: &fakeAPI{}}
	pr, err := p.PullRequest(context.Background(), "o/r", 7)
	if err != nil || pr.Number != 7 {
		t.Fatalf("pr = %+v err=%v", pr, err)
	}
	if n, _ := p.OpenPRCount(context.Background(), "o/r"); n != 1 {
		t.Fatalf("open = %d", n)
	}
}

func TestApplyEventShowsAndClearsRemoteErrors(t *testing.T) {
	t.Parallel()
	s := newState(theme{}, []string{"o/r"})
	s.applyEvent("o/r", errorEvent(errors.New("server not reachable")))
	if s.err != "server not reachable" {
		t.Fatalf("err = %q", s.err)
	}
	s.applyEvent("o/r", model.Event{Type: model.EventRuns, Data: fixtureSummaries()})
	if s.err != "" {
		t.Fatalf("err not cleared: %q", s.err)
	}
}
