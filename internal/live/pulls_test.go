package live_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type pullAsked struct {
	model.PRLook
	err   error
	times int
}

func (a *pullAsked) ask(context.Context) (model.PRLook, error) {
	a.times++
	return a.PRLook, a.err
}

func TestAnOpenPullRequestIsLookedAtSoonWhileItChanges(t *testing.T) {
	budget := &budgetPace{}
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), time.Hour, 1, 1, model.ConclusionSuccess))
		h.takes = 0
		p := onDemand(t, h, func(o *live.Options) { o.Budget = budget })
		hub := &pullAsked{}
		look := func(what string, want time.Duration, asked int) {
			t.Helper()
			before := hub.times
			next, err := p.LookAtPull(t.Context(), seenRepo, 7, hub.ask)
			if err != nil || next != want || hub.times-before != asked {
				t.Errorf("%s: look again in %v after %d requests, %v; want %v after %d", what, next, hub.times-before, err, want, asked)
			}
		}
		hub.PRLook = model.PRLook{GoesOn: true}
		look("the first look at one that goes on", 5*time.Second, 1)
		time.Sleep(3 * time.Second)
		look("another page 3 seconds later", 2*time.Second, 0)
		time.Sleep(2 * time.Second)
		look("nothing changed for 5 seconds", 5*time.Second, 1)
		time.Sleep(time.Minute)
		look("nothing changed for a minute", 10*time.Second, 1)
		hub.PRLook = model.PRLook{Changed: true}
		time.Sleep(10 * time.Second)
		look("the last job ended", 5*time.Second, 1)
		hub.PRLook = model.PRLook{}
		time.Sleep(time.Minute)
		look("nothing goes on", 15*time.Second, 1)
		hub.PRLook = model.PRLook{GoesOn: true}
		time.Sleep(time.Minute)
		look("a check was started again", 5*time.Second, 1)
		hub.PRLook = model.PRLook{}
		time.Sleep(time.Minute)
		look("and ended", 15*time.Second, 1)

		budget.Store(&github.Pace{Stretch: 4})
		time.Sleep(10 * time.Second)
		look("little budget is left, and somebody just looked", 50*time.Second, 0)
		time.Sleep(50 * time.Second)
		look("little budget is left", time.Minute, 1)
		budget.Store(&github.Pace{Stretch: 4, Paused: true, Until: time.Now().Add(17 * time.Minute)})
		time.Sleep(4 * time.Minute)
		look("no budget is left", 13*time.Minute, 0)
		budget.Store(nil)
		p.ApplyHook(jobEvent(h.run(time.Now()), 0))
		look("webhooks tell, and nothing goes on", time.Minute, 1)
		time.Sleep(time.Minute)
		hub.PRLook = model.PRLook{Changed: true, GoesOn: true}
		look("webhooks tell", 30*time.Second, 1)

		if next, err := p.LookAtPull(t.Context(), "x/y", 7, hub.ask); next != 0 || err != nil {
			t.Errorf("a repository nobody follows: %v, %v", next, err)
		}
	})
}

func TestALookThatFailedComesAgainAndALimitIsKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := onDemand(t, newFakeHub(busy(time.Now(), time.Hour, 1, 1, model.ConclusionSuccess)))
		hub := &pullAsked{err: errors.New("no answer"), PRLook: model.PRLook{Changed: true, GoesOn: true}}
		if next, err := p.LookAtPull(t.Context(), seenRepo, 7, hub.ask); err == nil || next != 15*time.Second {
			t.Errorf("after a look that failed: %v, %v", next, err)
		}
		time.Sleep(time.Minute)
		hub.err = &github.RateLimitError{Reset: time.Now().Add(20 * time.Minute)}
		if next, err := p.LookAtPull(t.Context(), seenRepo, 7, hub.ask); err == nil || next < 19*time.Minute {
			t.Errorf("after GitHub named its limit: %v, %v", next, err)
		}
		before := hub.times
		time.Sleep(time.Minute)
		if _, err := p.LookAtPull(t.Context(), seenRepo, 8, hub.ask); err != nil || hub.times != before {
			t.Errorf("another pull request was asked for inside the limit: %d requests, %v", hub.times-before, err)
		}
	})
}

func TestManyOpenPullRequestsKeepTheirPaceApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := onDemand(t, newFakeHub(busy(time.Now(), time.Hour, 1, 1, model.ConclusionSuccess)))
		hub := &pullAsked{PRLook: model.PRLook{GoesOn: true}}
		for n := range 100 {
			if next, err := p.LookAtPull(t.Context(), seenRepo, n+1, hub.ask); err != nil || next != 5*time.Second {
				t.Fatalf("pull request %d: %v, %v", n+1, next, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if hub.times != 100 {
			t.Errorf("%d requests for 100 pull requests", hub.times)
		}
		if _, err := p.LookAtPull(t.Context(), seenRepo, 100, hub.ask); err != nil || hub.times != 100 {
			t.Errorf("the newest was asked for again at once: %d, %v", hub.times, err)
		}
	})
}

func TestWhatALookAtAPullRequestReadIsKnownOfItsRuns(t *testing.T) {
	watched(t, time.Hour, 1, func(t *testing.T, h *fakeHub, p looked, heard *tellings) {
		heard.take()
		run := told(h.run(time.Now()))
		run.Jobs = nil
		hub := &pullAsked{PRLook: model.PRLook{GoesOn: true, Runs: []model.Run{run}}}
		if _, err := p.LookAtPull(t.Context(), seenRepo, 7, hub.ask); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := heard.take(); len(got) != 0 {
			t.Errorf("told %q of a run that is as it was", got)
		}
		run.Status, run.Conclusion, run.UpdatedAt = model.StatusCompleted, model.ConclusionFailure, time.Now()
		hub.Runs = []model.Run{run}
		time.Sleep(5 * time.Second)
		if _, err := p.LookAtPull(t.Context(), seenRepo, 7, hub.ask); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if rows := p.Runs(seenRepo); len(rows) == 0 || rows[0].Conclusion != model.ConclusionFailure {
			t.Errorf("the list does not say that the run ended: %+v", rows)
		}
		if got := heard.take(); len(got) == 0 {
			t.Error("nobody was told that the run ended")
		}
	})
}

func TestAnOpenListIsListedAgainInItsPace(t *testing.T) {
	budget := &budgetPace{}
	synctest.Test(t, func(t *testing.T) {
		ends := 20 * time.Minute
		h := newFakeHub(busy(time.Now(), ends, 1, 1, model.ConclusionSuccess))
		h.takes = 0
		p := onDemand(t, h, func(o *live.Options) { o.Budget = budget })
		if next := p.LookAtList(seenRepo, 1); next != 15*time.Second {
			t.Errorf("a list nobody read yet: %v", next)
		}
		p.Refresh(t.Context(), seenRepo)
		synctest.Wait()
		look := func(what string, shown int, want time.Duration, lists int) {
			t.Helper()
			h.forget()
			next := p.LookAtList(seenRepo, shown)
			synctest.Wait()
			if asked, _, _ := h.counts(); next != want || asked["list"] != lists {
				t.Errorf("%s: look again in %v after %v; want %v and the list %d times", what, next, asked, want, lists)
			}
		}
		look("a run goes on, and the list was just read", 1, 15*time.Second, 0)
		time.Sleep(15 * time.Second)
		look("15 seconds later", 1, 15*time.Second, 1)
		time.Sleep(15 * time.Second)
		look("one of 12 lists", 12, 45*time.Second, 0)
		look("the page only counts what goes on", 0, 45*time.Second, 0)
		time.Sleep(44 * time.Second)
		look("the same a moment before its time", 0, time.Minute, 1)
		time.Sleep(15 * time.Second)
		look("a list again", 1, 15*time.Second, 1)
		time.Sleep(15 * time.Second)
		budget.Store(&github.Pace{Stretch: 2})
		look("half of the budget is spent", 1, 15*time.Second, 0)
		budget.Store(&github.Pace{Stretch: 2, Paused: true, Until: time.Now().Add(10 * time.Minute)})
		time.Sleep(time.Minute)
		look("no budget is left", 1, 9*time.Minute, 0)
		budget.Store(nil)
		p.ApplyHook(jobEvent(h.run(time.Now()), 0))
		look("webhooks tell", 1, 15*time.Second, 1)
		time.Sleep(15 * time.Second)
		look("webhooks tell, and the list was just read", 1, 45*time.Second, 0)
		time.Sleep(ends)
		p.Refresh(t.Context(), seenRepo)
		synctest.Wait()
		time.Sleep(10 * time.Second)
		look("nothing goes on", 1, 5*time.Second, 0)
		time.Sleep(5 * time.Second)
		look("nothing goes on for 15 seconds", 1, 15*time.Second, 1)
		time.Sleep(15 * time.Second)
		look("one of 55 quiet lists", 55, 260*time.Second, 0)
		time.Sleep(260 * time.Second)
		look("its time has come, and a run may have begun", 55, 15*time.Second, 1)
		if next := p.LookAtList("x/y", 1); next != 0 {
			t.Errorf("a repository nobody follows: %v", next)
		}
	})
}
