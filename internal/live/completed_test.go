package live

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestOnCompletedFiresOnceForASettledRunOutsideTheLock(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(9, model.StatusInProgress, 1))
		src.setRun(mkRun(9, model.StatusInProgress, 1))
		var mu sync.Mutex
		var got []model.RunView
		var p *Poller
		p = start(t, src, 2*time.Millisecond, 4*time.Millisecond, func(p *Poller) {
			p.opt.OnCompleted = func(v model.RunView) {
				p.Runs(repo)
				mu.Lock()
				got = append(got, v)
				mu.Unlock()
			}
		})
		if _, err := p.View(t.Context(), repo, 9, 0); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Millisecond)
		mu.Lock()
		if len(got) != 0 {
			t.Fatalf("a running run was reported as completed: %d", len(got))
		}
		mu.Unlock()

		done := mkRun(9, model.StatusCompleted, 1)
		done.Conclusion = model.ConclusionSuccess
		src.setRun(done)
		waitFor(t, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(got) > 0
		})
		time.Sleep(60 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		if len(got) != 1 || got[0].Run.Status != model.StatusCompleted || got[0].Run.ID != 9 {
			t.Fatalf("OnCompleted calls = %d, want one for the completed run", len(got))
		}
	})
}
