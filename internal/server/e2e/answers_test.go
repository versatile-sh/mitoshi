package e2e

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestAnAnswerIsKeptAndAFailureIsNot(t *testing.T) {
	t.Parallel()
	now := noon
	a, asked := newAnswer[int](time.Minute, time.Second, func() time.Time { return now }), 0
	ask := func(err error) (int, error) {
		return a.get(t.Context(), "k", func(context.Context) (int, error) {
			asked++
			return asked, err
		})
	}
	if _, err := ask(errors.New("offline")); err == nil {
		t.Error("the failure is lost")
	}
	for range 2 {
		if v, err := ask(nil); v != 2 || err != nil {
			t.Errorf("answer = %d, %v", v, err)
		}
	}
	now = now.Add(2 * time.Minute)
	if v, err := ask(nil); v != 3 || err != nil {
		t.Errorf("an old answer = %d, %v", v, err)
	}
}

func TestARequestThatIsOverAsksNothing(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	asked := make(chan bool, 1)
	_, err := newAnswer[int](time.Minute, time.Second, time.Now).get(ctx, "k", func(context.Context) (int, error) {
		asked <- true
		return 1, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	select {
	case <-asked:
		t.Error("it asked")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestAQuestionWithoutAnAnswerEnds(t *testing.T) {
	t.Parallel()
	_, err := newAnswer[int](time.Minute, 10*time.Millisecond, time.Now).get(t.Context(), "k", func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
}

func TestWithoutAnAnswerARunIsComparedWithTheDefaultBranch(t *testing.T) {
	t.Parallel()
	src := &hub{pull: model.RunPull{Number: 7, Base: "release"}, takes: time.Hour}
	s, _ := setup(t, &src.source, nil)
	s.cfg.Source = src
	s.cfg.Branches.Set("o/r", "trunk")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if to := s.target(ctx, runOn(9, "e2e", "pull_request", "topic", 5)); to.Branch != "trunk" || to.Class != model.RefDefault || to.Pull != 0 {
		t.Errorf("target = %+v", to)
	}
}
