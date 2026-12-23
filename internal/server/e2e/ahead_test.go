package e2e

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func readAhead(t *testing.T) context.Context {
	t.Helper()
	ctx, end := ahead.Bind(t.Context())
	t.Cleanup(end)
	return ctx
}

func TestAReportReadAheadIsWholeOrMissedAndIsNotKept(t *testing.T) {
	t.Parallel()
	src, at := &source{rec: oneTest()}, time.Now()
	s, st := setup(t, src, nil)
	for range 2 {
		ctx := readAhead(t)
		if rep, err := s.Report(ctx, run(model.StatusInProgress, at)); err != nil || len(rep.Runs) != 1 || ahead.Missed(ctx) {
			t.Errorf("a run that goes on = %+v, %v", rep, err)
		}
		ctx = readAhead(t)
		if rep, err := s.Report(ctx, run(model.StatusCompleted, at)); err == nil || len(rep.Runs) != 0 || !ahead.Missed(ctx) {
			t.Errorf("results that nobody stored yet = %+v, %v", rep, err)
		}
	}
	if n := src.calls.Load(); n != 4 || len(s.reading) != 0 {
		t.Errorf("%d reads, %d go on: what was read ahead is kept nowhere", n, len(s.reading))
	}
	if runs, _, err := st.E2ERuns(t.Context(), "o/r", model.E2EWindow{}); len(runs) != 0 || err != nil {
		t.Errorf("stored = %+v, %v", runs, err)
	}

	want, err := s.Report(t.Context(), run(model.StatusCompleted, at))
	if err != nil || len(want.Runs) != 1 {
		t.Fatalf("the page after it = %+v, %v", want, err)
	}
	n, ctx := src.calls.Load(), readAhead(t)
	if rep, err := s.Report(ctx, run(model.StatusCompleted, at)); err != nil || !reflect.DeepEqual(rep, want) || ahead.Missed(ctx) || src.calls.Load() != n {
		t.Errorf("stored results = %+v, %v after %d more reads", rep, err, src.calls.Load()-n)
	}
	src.rec = func(model.Run) (model.E2ERecord, error) { panic("a broken reader") }
	if _, err := s.Report(readAhead(t), run(model.StatusInProgress, at)); err == nil {
		t.Error("a broken reader gave a report")
	}
}

func TestAReadAheadFetchesNoPicture(t *testing.T) {
	t.Parallel()
	c, built := newMediaCache(t.TempDir()), 0
	t.Cleanup(c.close)
	fetch := func(ctx context.Context) error {
		f, err := c.fetch(ctx, "a", func(context.Context) error { built++; return c.save("a", strings.NewReader("png"), 10) })
		if err == nil {
			err = f.Close()
		}
		return err
	}
	if err := fetch(readAhead(t)); !errors.Is(err, ahead.ErrNotHeld) || built != 0 {
		t.Errorf("a picture that nobody opened: %v, fetched %d times", err, built)
	}
	if err := fetch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := fetch(readAhead(t)); err != nil || built != 1 {
		t.Errorf("a picture that is here: %v, fetched %d times", err, built)
	}
}

func TestAReadAheadOpensNoRecording(t *testing.T) {
	t.Parallel()
	var closed atomic.Int32
	c := newReplays(discard())
	defer c.close()
	ctx := readAhead(t)
	if r, err := c.get(ctx, "a", opener(&closed, nil)); r != nil || !errors.Is(err, ErrOpening) || !ahead.Missed(ctx) || len(c.opening) != 0 {
		t.Errorf("a recording that nobody opened = %v, %v, %d being opened", r, err, len(c.opening))
	}
	opened(t, c, "a", opener(&closed, nil)).Release()
	ctx = readAhead(t)
	r, err := c.get(ctx, "a", opener(&closed, nil))
	if err != nil || ahead.Missed(ctx) {
		t.Fatalf("a recording that is open: %v", err)
	}
	r.Release()
}

func TestAnAnswerReadAheadIsNotKept(t *testing.T) {
	t.Parallel()
	a, asked := newAnswer[int](time.Minute, time.Second, func() time.Time { return noon }), 0
	ask := func(ctx context.Context) int {
		v, err := a.get(ctx, "k", func(context.Context) (int, error) { asked++; return asked, nil })
		if err != nil {
			t.Error(err)
		}
		return v
	}
	if first, click, again := ask(readAhead(t)), ask(t.Context()), ask(readAhead(t)); first != 1 || click != 2 || again != 2 {
		t.Errorf("read ahead %d, clicked %d, read ahead of it %d", first, click, again)
	}
}
