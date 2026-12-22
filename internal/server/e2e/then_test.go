package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestTheNextReaderGetsARunAfterItsReportsWereRead(t *testing.T) {
	t.Parallel()
	src := &source{rec: oneTest()}
	s, st := setup(t, src, nil)
	stored := make(chan int, 1)
	s.Then(func(ctx context.Context, run model.Run) {
		runs, _, _ := st.E2ERuns(ctx, run.Repo, model.E2EWindow{})
		stored <- len(runs)
	})
	go s.Work(t.Context())
	s.Completed(func(model.RunView) {})(model.RunView{Run: run(model.StatusCompleted, time.Now())})
	select {
	case n := <-stored:
		if n != 1 {
			t.Errorf("%d runs were stored when the next reader was asked", n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the next reader was never asked")
	}
	if got := s.Globs(); got != nil {
		t.Errorf("globs = %v", got)
	}
}
