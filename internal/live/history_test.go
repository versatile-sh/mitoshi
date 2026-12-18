package live

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type partialSource struct {
	model.Source
	calls atomic.Int32
	err   error
}

func (s *partialSource) History(context.Context, model.Run, int) ([]model.Run, error) {
	s.calls.Add(1)
	return []model.Run{{}}, s.err
}

func TestHistoryCachesPartialResultsButNotFailures(t *testing.T) {
	t.Parallel()
	partial := &model.PartialError{Reason: "1 earlier runs unavailable"}
	src := &partialSource{err: partial}
	h := cacheHistory(src, New(Options{}))
	run := model.Run{RunRef: model.RunRef{Repo: repo, ID: 1}}
	for range 3 {
		runs, err := h.History(context.Background(), run, 10)
		var got *model.PartialError
		if !errors.As(err, &got) || len(runs) != 1 {
			t.Fatalf("runs=%d err=%v", len(runs), err)
		}
	}
	if src.calls.Load() != 1 {
		t.Fatalf("partial result fetched %d times, want 1", src.calls.Load())
	}
	src.err = errors.New("boom")
	other := model.Run{RunRef: model.RunRef{Repo: repo, ID: 2}}
	_, _ = h.History(context.Background(), other, 10)
	_, _ = h.History(context.Background(), other, 10)
	if src.calls.Load() != 3 {
		t.Fatalf("failure was cached: %d calls", src.calls.Load())
	}
}
