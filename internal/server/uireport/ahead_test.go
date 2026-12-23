package uireport

import (
	"context"
	"reflect"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func readAhead(t *testing.T) context.Context {
	t.Helper()
	ctx, end := ahead.Bind(t.Context())
	t.Cleanup(end)
	return ctx
}

func TestAnInterfaceReadAheadIsWholeOrMissedAndIsNotKept(t *testing.T) {
	t.Parallel()
	ended, open := runOn(1, "e2e", "main", 1), runOn(2, "e2e", "topic", 2)
	open.Status = model.StatusInProgress
	h := &hub{files: map[int64]string{1: screen("/", "Pay+"), 2: screen("/", "Pay")}}
	s, st := service(t, h, 0)
	for range cap(s.slots) {
		s.slots <- struct{}{}
	}
	for range 2 {
		ctx := readAhead(t)
		if got, err := s.Coverage(ctx, ended, false); err == nil || !ahead.Missed(ctx) {
			t.Errorf("what nobody stored yet = %+v, %v", got, err)
		}
		ctx = readAhead(t)
		if got, err := s.Coverage(ctx, open, false); err != nil || ahead.Missed(ctx) || got.Total == nil {
			t.Errorf("a run that goes on, while others read = %+v, %v", got, err)
		}
	}
	if n := h.reads.Load(); n < 4 {
		t.Errorf("%d reads: what was read ahead is kept", n)
	}
	if kept, _, err := st.UIRuns(t.Context(), "o/r", model.E2EWindow{}); len(kept) != 0 || err != nil {
		t.Errorf("stored = %+v, %v", kept, err)
	}

	for range cap(s.slots) {
		<-s.slots
	}
	want, err := s.Coverage(t.Context(), ended, false)
	if err != nil {
		t.Fatal(err)
	}
	n, ctx := h.reads.Load(), readAhead(t)
	if got, err := s.Coverage(ctx, ended, false); err != nil || ahead.Missed(ctx) || !reflect.DeepEqual(got, want) || h.reads.Load() != n {
		t.Errorf("a stored one = %+v, %v after %d more reads, want %+v", got, err, h.reads.Load()-n, want)
	}
}
