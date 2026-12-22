package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestOnlyWhatIsOldIsReadAgain(t *testing.T) {
	t.Parallel()
	refs := []scanRef{{rs: model.RunSummary{RunRef: model.RunRef{Repo: "o/r", ID: 1}}}, {rs: model.RunSummary{RunRef: model.RunRef{Repo: "o/r", ID: 2}}}, {rs: model.RunSummary{RunRef: model.RunRef{Repo: "o/r", ID: 3}}}}
	reads := map[int64]int{}
	l := newLoader(time.Now, func(_ context.Context, ref scanRef) (int64, error) {
		reads[ref.rs.ID]++
		if ref.rs.ID == 3 {
			return 0, errors.New("no")
		}
		return ref.rs.ID, nil
	}, func(int64) time.Duration { return 0 })
	l.sem = make(chan struct{}, 1)
	for range 2 {
		if vals, failed, pending := l.gather(t.Context(), refs, time.Minute); len(vals) != 2 || failed != 1 || pending != 0 {
			t.Fatalf("%v, %d failed, %d pending", vals, failed, pending)
		}
	}
	l.drop(func(v int64) bool { return v != 2 })
	if _, _, pending := l.gather(t.Context(), refs, time.Minute); pending != 0 || reads[1] != 2 || reads[2] != 1 || reads[3] != 1 {
		t.Fatalf("reads = %v", reads)
	}
}
