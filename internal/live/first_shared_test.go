package live

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/bus"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestAnEmptyDatabaseIsNoListUntilTheLeaderAskedGitHub(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		leads, polls bool
		why          string
		wait         time.Duration
		rows, asked  int
	}{
		"the leader":            {leads: true, why: model.UnreadPending, wait: 700 * time.Millisecond, rows: 3, asked: 1},
		"the leader that polls": {leads: true, polls: true, why: model.UnreadPending, wait: 700 * time.Millisecond, rows: 3, asked: 1},
		"another server":        {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				runs := newMemRuns()
				v := visitFirst(t, 700*time.Millisecond, func(o *Options) {
					o.OnDemand = func(string) bool { return !one.polls }
					o.Shared = NewShared(runs, bus.NewLocal(), func() bool { return one.leads })
					o.Source = o.Shared.Source(o.Source, store.NewSource(runs, "fake"))
				}, "o/a")
				if why, _ := v.Unread("o/a"); why != one.why {
					t.Errorf("before anybody asked: %q, want %q", why, one.why)
				}
				if st, _ := v.SyncFor(t.Context(), "o/a"); st.Syncing != one.leads {
					t.Errorf("before anybody asked: syncing is %v", st.Syncing)
				}
				if first := v.firstEvent(t, "o/a"); (first == nil) != one.leads {
					t.Errorf("a page that opens is told %v", first)
				}
				if took := v.awaits(github.WithStale(t.Context()), "o/a"); took != one.wait || len(v.Runs("o/a")) != one.rows {
					t.Errorf("answered after %s with %d runs", took, len(v.Runs("o/a")))
				}
				if st, _ := v.SyncFor(t.Context(), "o/a"); st.Syncing || v.firstEvent(t, "o/a") == nil {
					t.Errorf("after the list: syncing is %v, or a page that opens is told nothing", st.Syncing)
				}
				if why, _ := v.Unread("o/a"); why != "" || int(v.src.listN.Load()) != one.asked {
					t.Errorf("the list is %q after %d questions to GitHub", why, v.src.listN.Load())
				}
			})
		})
	}
}

func (v firstVisit) firstEvent(t *testing.T, repo string) *model.Event {
	t.Helper()
	events, stop := v.Subscribe(repo, 0)
	defer stop()
	synctest.Wait()
	select {
	case e := <-events:
		return &e
	default:
		return nil
	}
}
