package follow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	repo = "Versatile-sh/vtc"
	ana  = "ana"
	bia  = "bia"
)

type hub struct {
	mu       sync.Mutex
	run      func(id int64, now time.Time) model.Run
	expected int
	pushed   bool
	err      error
	slow     time.Duration
	asked    []time.Time
	now, top int
}

func (h *hub) set(change func(h *hub)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	change(h)
}

func (h *hub) look(ctx context.Context, _ string, id int64, held model.Glimpse, fresh time.Duration) (model.Glimpse, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	if held.Pushed = h.pushed; h.pushed {
		held.Run = h.run(id, now)
	}
	if fresh == model.AnyAge || !held.At.IsZero() && now.Sub(held.At) < max(fresh, map[bool]time.Duration{true: 5 * time.Minute}[h.pushed]) {
		return held, nil
	}
	h.asked = append(h.asked, now)
	if h.now++; h.now > h.top {
		h.top = h.now
	}
	h.mu.Unlock()
	time.Sleep(h.slow)
	h.mu.Lock()
	h.now--
	if h.err != nil {
		return held, h.err
	}
	run, was := h.run(id, now), held.Run
	if was.Status == model.StatusCompleted && was.Attempt == run.Attempt && was.Conclusion == run.Conclusion && was.UpdatedAt.Equal(run.UpdatedAt) {
		held.At, held.RunAt = now, now
		return held, nil
	}
	return model.Glimpse{Run: run, At: now, RunAt: now, Pushed: h.pushed, ExpectedS: h.expected}, nil
}

func (h *hub) looks() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.asked)
}

type sent struct {
	sink string
	Message
}

type sinks struct {
	mu   sync.Mutex
	got  []sent
	fail func(sink string) error
}

func (s *sinks) send(_ context.Context, sink string, m Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		if err := s.fail(sink); err != nil {
			return err
		}
	}
	s.got = append(s.got, sent{sink, m})
	return nil
}

func (s *sinks) names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{}
	for _, m := range s.got {
		out = append(out, m.sink)
	}
	return out
}

func person(name string) string { return strings.Repeat("0", 64-len(name)) + name }

func memoryStore(t *testing.T) model.FollowStore {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	return st.(model.FollowStore)
}

func start(t *testing.T, cfg Config) (*Service, func()) {
	t.Helper()
	cfg.Zone = time.UTC
	s := New(cfg)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	stop := sync.OnceFunc(func() { cancel(); <-done })
	t.Cleanup(stop)
	synctest.Wait()
	return s, stop
}

func mustFollow(t *testing.T, s *Service, who string, id int64, sinks ...string) model.Follow {
	t.Helper()
	row, err := s.Follow(t.Context(), person(who), repo, id, sinks)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func only(t *testing.T, s *Service, who string) model.Follow {
	t.Helper()
	rows, err := s.Follows(t.Context(), person(who))
	if err != nil || len(rows) != 1 {
		t.Fatalf("%s follows %d runs, want one (%v)", who, len(rows), err)
	}
	return rows[0]
}

func pass(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func lasting(began time.Time, d time.Duration, jobs int, end model.Conclusion) func(int64, time.Time) model.Run {
	return func(id int64, now time.Time) model.Run {
		run := model.Run{
			RunRef: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1}, Number: 9, Workflow: "ci", Title: "fix: the thing", Branch: "fix/1",
			URL: "https://github.com/o/r/actions/runs/1", Status: model.StatusInProgress, CreatedAt: began, StartedAt: &began, UpdatedAt: began,
		}
		for i := range jobs {
			job := model.Job{ID: int64(i + 1), Name: fmt.Sprintf("job %d", i+1), Status: model.StatusInProgress, CreatedAt: began}
			if at := began.Add(d * time.Duration(i+1) / time.Duration(jobs)); !now.Before(at) {
				job.Status, job.Conclusion, job.CompletedAt = model.StatusCompleted, model.ConclusionSuccess, &at
				if end == model.ConclusionFailure && i+1 == jobs {
					job.Conclusion = end
					job.Steps = []model.Step{{Number: 1, Name: "go test", Status: model.StatusCompleted, Conclusion: end}}
				}
			}
			run.Jobs = append(run.Jobs, job)
		}
		if at := began.Add(d); !now.Before(at) {
			run.Status, run.Conclusion, run.CompletedAt, run.UpdatedAt = model.StatusCompleted, end, &at, at
		}
		return run
	}
}

func TestAFollowedRunIsLookedAtUntilItEndsAndEachSinkHearsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began, out := time.Now(), &sinks{}
		h := &hub{run: lasting(began, 30*time.Minute, 28, model.ConclusionFailure), expected: 30 * 60}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look, Send: out.send})
		mustFollow(t, s, ana, 1, "team", "mail")
		mustFollow(t, s, bia, 1, "team")
		pass(15*time.Minute + time.Second)
		if st := only(t, s, ana).State; st.Over() || st.JobsDone != 14 || st.JobsTotal != 28 || st.ExpectedS != 1800 || st.Note != "" {
			t.Fatalf("half way: %+v", st)
		}
		if got := out.names(); len(got) != 0 {
			t.Fatalf("told %v before the end", got)
		}
		pass(16 * time.Minute)
		if got := out.names(); !slices.Equal(got, []string{"mail", "team"}) {
			t.Fatalf("told %v, want each chosen sink once", got)
		}
		st := only(t, s, bia).State
		if !st.Over() || st.Conclusion != model.ConclusionFailure || st.JobsFailed != 1 || st.FirstFail != "job 28, step go test" || st.EndedAt.Sub(st.StartedAt) != 30*time.Minute {
			t.Fatalf("at the end: %+v", st)
		}
		if late := out.got[0].State.SeenEndAt.Sub(st.EndedAt); late > 5*time.Second {
			t.Fatalf("the end was told %s late", late)
		}
		t.Logf("%d looks for 30 minutes and two people", h.looks())
		if n := h.looks(); n > 150 {
			t.Fatalf("%d looks for one run of 30 minutes, want at most 150", n)
		}
		pass(23 * time.Hour)
		if got := out.names(); len(got) != 2 {
			t.Fatalf("told again: %v", got)
		}
		pass(2 * time.Hour)
		if rows, err := s.Follows(t.Context(), person(ana)); err != nil || len(rows) != 0 {
			t.Fatalf("a day after the end %+v is still followed (%v)", rows, err)
		}
		if n := h.looks(); n > 230 {
			t.Fatalf("%d looks in all, want few after the end", n)
		}
	})
}

func TestTheEndIsToldOnceAlsoWhenTheServerWasDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, out := memoryStore(t), &sinks{}
		h := &hub{run: lasting(time.Now(), 10*time.Minute, 2, model.ConclusionSuccess)}
		cfg := Config{Store: st, Look: h.look, Send: out.send}
		s, stop := start(t, cfg)
		mustFollow(t, s, ana, 1, "team")
		pass(time.Minute)
		stop()
		pass(time.Hour)
		for range 3 {
			_, stop = start(t, cfg)
			pass(time.Minute)
			stop()
		}
		if got := out.names(); !slices.Equal(got, []string{"team"}) {
			t.Fatalf("told %v, want once over three starts", got)
		}
	})
}

func TestAnEndThatWasSeenButNotToldIsToldAfterARestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, out := memoryStore(t), &sinks{}
		began := time.Now()
		h := &hub{run: lasting(began, time.Minute, 1, model.ConclusionSuccess), err: errors.New("no network")}
		pass(2 * time.Minute)
		run := h.run(1, time.Now())
		_, err := st.PutFollow(t.Context(), model.Follow{Person: person(ana), Repo: repo, ID: 1, Sinks: []string{"team"}, Tell: []string{"team"}, FollowedAt: began, State: stateOf(run, 0)})
		if err != nil {
			t.Fatal(err)
		}
		_, stop := start(t, Config{Store: st, Look: h.look, Send: out.send})
		pass(time.Second)
		stop()
		if got := out.names(); !slices.Equal(got, []string{"team"}) {
			t.Fatalf("told %v, want the message that was left, also without a network", got)
		}
	})
}

func TestARunThatEndedKeepsItsNameAfterARestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hub{run: lasting(time.Now(), time.Minute, 2, model.ConclusionSuccess)}
		cfg := Config{Store: memoryStore(t), Look: h.look, Send: (&sinks{}).send}
		s, stop := start(t, cfg)
		mustFollow(t, s, ana, 1)
		pass(2 * time.Minute)
		before := only(t, s, ana).State
		stop()
		s, stop = start(t, cfg)
		pass(6 * time.Minute)
		if after := only(t, s, ana).State; after.Title == "" || !after.CheckedAt.After(before.CheckedAt) || !sameLook(before, after) {
			t.Fatalf("after a restart %+v, want what was seen before, %+v", after, before)
		}
		stop()
		nameless := before
		nameless.Number, nameless.Workflow, nameless.Title, nameless.Branch = 0, "", "", ""
		if err := cfg.Store.SetFollowState(t.Context(), repo, 1, nameless, false); err != nil {
			t.Fatal(err)
		}
		s, _ = start(t, cfg)
		pass(6 * time.Minute)
		if after := only(t, s, ana).State; after.Title != before.Title || after.Workflow != before.Workflow {
			t.Fatalf("a row without a name stays without one: %+v", after)
		}
	})
}

func TestAStopWaitsShortlyForTheMessageOnItsWayAndLeavesTheRestForTheNextStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, slow := memoryStore(t), true
		var told []string
		send := func(ctx context.Context, sink string, _ Message) error {
			if slow {
				<-ctx.Done()
				return ctx.Err()
			}
			told = append(told, sink)
			return nil
		}
		h := &hub{run: lasting(time.Now(), time.Minute, 1, model.ConclusionSuccess)}
		cfg := Config{Store: st, Look: h.look, Send: send}
		s, stop := start(t, cfg)
		mustFollow(t, s, ana, 1, "a", "b", "c")
		pass(time.Minute + 6*time.Second)
		if len(told) != 0 {
			t.Fatalf("told %v too early", told)
		}
		began := time.Now()
		stop()
		if took := time.Since(began); took != Farewell {
			t.Fatalf("the stop took %s, want %s", took, Farewell)
		}
		slow = false
		start(t, cfg)
		pass(time.Second)
		if !slices.Equal(told, []string{"a", "b", "c"}) {
			t.Fatalf("told %v after the next start, want each sink once", told)
		}
	})
}

func TestARefusedMessageIsTriedAgainAndThenLeftWithANote(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, tries := &sinks{}, map[string]int{}
		out.fail = func(sink string) error {
			tries[sink]++
			switch {
			case sink == "gone":
				return ErrNoSink
			case sink == "down" || tries[sink] < 3:
				return errors.New("refused")
			}
			return nil
		}
		h := &hub{run: lasting(time.Now(), time.Minute, 1, model.ConclusionSuccess)}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look, Send: out.send})
		mustFollow(t, s, ana, 1, "down", "gone", "late")
		pass(2 * time.Minute)
		if note := only(t, s, ana).State.Note; !strings.HasPrefix(note, "No message reached down and late yet, next try at ") {
			t.Fatalf("note = %q", note)
		}
		pass(20 * time.Minute)
		if got := out.names(); !slices.Equal(got, []string{"late"}) {
			t.Fatalf("told %v", got)
		}
		pass(3 * time.Hour)
		if tries["gone"] != 1 || tries["down"] < 10 || tries["down"] > 14 {
			t.Fatalf("tries = %v, want one for a sink that is gone and an hour of them for one that is down", tries)
		}
		if note := only(t, s, ana).State.Note; note != "No message reached down" {
			t.Fatalf("note = %q", note)
		}
	})
}

func TestANewAttemptStartsTheRowAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began, out := time.Now(), &sinks{}
		first, second := lasting(began, 5*time.Minute, 1, model.ConclusionFailure), lasting(began.Add(20*time.Minute), 15*time.Minute, 1, model.ConclusionSuccess)
		h := &hub{run: func(id int64, now time.Time) model.Run {
			if now.Before(began.Add(20 * time.Minute)) {
				return first(id, now)
			}
			run := second(id, now)
			run.Attempt = 2
			return run
		}}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look, Send: out.send})
		mustFollow(t, s, ana, 1, "team")
		pass(10 * time.Minute)
		if st := only(t, s, ana).State; !st.Over() || st.Attempt != 1 {
			t.Fatalf("first attempt: %+v", st)
		}
		pass(15 * time.Minute)
		if st := only(t, s, ana).State; st.Over() || st.Attempt != 2 || st.JobsFailed != 0 || !st.EndedAt.IsZero() || !st.SeenEndAt.IsZero() {
			t.Fatalf("second attempt: %+v", st)
		}
		pass(20 * time.Minute)
		if len(out.got) != 2 || out.got[0].State.Attempt != 1 || out.got[1].State.Attempt != 2 || out.got[1].State.Conclusion != model.ConclusionSuccess {
			t.Fatalf("told %+v, want the end of each attempt", out.got)
		}
	})
}

func TestARunThatIsOverIsFollowedWithoutAMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out := &sinks{}
		h := &hub{run: lasting(time.Now().Add(-time.Hour), 5*time.Minute, 1, model.ConclusionSuccess)}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look, Send: out.send})
		row := mustFollow(t, s, ana, 1, "team")
		if !row.State.Over() || row.State.Conclusion != model.ConclusionSuccess || !slices.Equal(row.Sinks, []string{"team"}) {
			t.Fatalf("answered %+v", row)
		}
		pass(time.Hour)
		if got := out.names(); len(got) != 0 {
			t.Fatalf("told %v of a run that was over when it was followed", got)
		}
	})
}

func TestAPersonFollowsTwentyRunsAtMost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		long := lasting(time.Now(), 5*time.Hour, 2, model.ConclusionSuccess)
		h := &hub{run: long}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look})
		for id := range int64(Limit) {
			mustFollow(t, s, ana, id+1)
		}
		if _, err := s.Follow(t.Context(), person(ana), repo, 99, nil); !errors.Is(err, ErrFull) {
			t.Fatalf("one more: %v", err)
		}
		mustFollow(t, s, ana, 3, "team")
		mustFollow(t, s, bia, 99)
		h.set(func(h *hub) {
			h.run = func(id int64, now time.Time) model.Run {
				run := long(id, now)
				if id == 7 || id == 8 && now.Sub(run.CreatedAt) > 5*time.Minute {
					run.Status, run.Conclusion = model.StatusCompleted, model.ConclusionCancelled
				}
				return run
			}
		})
		pass(6 * time.Minute)
		mustFollow(t, s, ana, 99)
		rows, err := s.Follows(t.Context(), person(ana))
		if err != nil || len(rows) != Limit || rows[0].ID != 99 {
			t.Fatalf("%d rows, first %d (%v)", len(rows), rows[0].ID, err)
		}
		if slices.ContainsFunc(rows, func(r model.Follow) bool { return r.ID == 7 }) || !slices.ContainsFunc(rows, func(r model.Follow) bool { return r.ID == 8 }) {
			t.Fatal("the run that ended first has to give way")
		}
	})
}

func TestNothingIsAskedWhileTheRequestsAreUsedUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var left atomic.Pointer[Budget]
		left.Store(&Budget{})
		h := &hub{run: lasting(time.Now(), 5*time.Hour, 50, model.ConclusionSuccess)}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look, Budget: func() Budget { return *left.Load() }})
		mustFollow(t, s, ana, 1)
		pass(time.Minute)
		b := Budget{Until: time.Now().Add(40 * time.Minute)}
		left.Store(&b)
		until := b.Until.UTC().Format("15:04")
		pass(30 * time.Second)
		before := h.looks()
		pass(30 * time.Minute)
		if n := h.looks() - before; n != 0 {
			t.Fatalf("%d looks while nothing may be asked", n)
		}
		if st := only(t, s, ana).State; st.Note != "GitHub requests are used up, next look at "+until+" UTC" || !st.NextAt.Equal(b.Until) || st.JobsTotal != 50 {
			t.Fatalf("state = %+v", st)
		}
		if _, err := s.Follow(t.Context(), person(bia), repo, 1, nil); err != nil {
			t.Fatalf("a run that is known already: %v", err)
		}
		var limited interface{ RateLimitReset() time.Time }
		if _, err := s.Follow(t.Context(), person(bia), repo, 2, nil); !errors.As(err, &limited) || !limited.RateLimitReset().Equal(b.Until) {
			t.Fatalf("a run nothing is known of: %v", err)
		}
		pass(20 * time.Minute)
		if st := only(t, s, ana).State; st.Note != "" || h.looks() == before {
			t.Fatalf("afterwards %q and %d looks", st.Note, h.looks()-before)
		}
	})
}

type limitError struct{ reset time.Time }

func (limitError) Error() string               { return "rate limited" }
func (e limitError) RateLimitReset() time.Time { return e.reset }

func TestALimitThatGitHubAnswersIsWaitedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hub{run: lasting(time.Now(), 5*time.Hour, 50, model.ConclusionSuccess)}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look})
		mustFollow(t, s, ana, 1)
		reset := time.Now().Add(30 * time.Minute)
		h.set(func(h *hub) { h.err = limitError{reset} })
		pass(time.Minute)
		before := h.looks()
		pass(28 * time.Minute)
		if n := h.looks() - before; n != 0 || !strings.Contains(only(t, s, ana).State.Note, reset.UTC().Format("15:04")) {
			t.Fatalf("%d looks before the reset, note %q", n, only(t, s, ana).State.Note)
		}
		h.set(func(h *hub) { h.err = nil })
		pass(2 * time.Minute)
		if st := only(t, s, ana).State; st.Note != "" || h.looks() == before {
			t.Fatalf("after the reset %q", st.Note)
		}
	})
}

func TestLooksBecomeRareWhileGitHubFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hub{run: lasting(time.Now(), 5*time.Hour, 50, model.ConclusionSuccess)}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look})
		mustFollow(t, s, ana, 1)
		h.set(func(h *hub) { h.err = errors.New("bad gateway") })
		pass(20 * time.Second)
		if note := only(t, s, ana).State.Note; note != "" {
			t.Fatalf("one lost answer already says %q", note)
		}
		before := h.looks()
		pass(time.Hour)
		if n := h.looks() - before; n < 10 || n > 20 {
			t.Fatalf("%d looks in an hour of failures", n)
		}
		if note := only(t, s, ana).State.Note; !strings.HasPrefix(note, "GitHub does not answer, next look at ") {
			t.Fatalf("note = %q", note)
		}
		h.set(func(h *hub) { h.err = nil })
		pass(6 * time.Minute)
		if note := only(t, s, ana).State.Note; note != "" {
			t.Fatalf("afterwards %q", note)
		}
	})
}

func TestARunThatGitHubDoesNotShowIsLetGoAfterADay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hub{run: lasting(time.Now(), 5*time.Hour, 50, model.ConclusionSuccess)}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look})
		mustFollow(t, s, ana, 1)
		h.set(func(h *hub) { h.err = &github.APIError{Status: 404, Message: "Not Found"} })
		if _, err := s.Follow(t.Context(), person(bia), repo, 2, nil); err == nil {
			t.Fatal("a run that does not exist was followed")
		}
		pass(time.Minute)
		if note := only(t, s, ana).State.Note; note != "GitHub does not show this run any more" {
			t.Fatalf("note = %q", note)
		}
		pass(25 * time.Hour)
		if rows, _ := s.Follows(t.Context(), person(ana)); len(rows) != 0 {
			t.Fatalf("still followed: %+v", rows)
		}
		if n := h.looks(); n > 160 {
			t.Fatalf("%d looks at a run that is gone", n)
		}
	})
}

func TestWebhooksNeedHardlyAnyRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out := &sinks{}
		h := &hub{run: lasting(time.Now(), 30*time.Minute, 28, model.ConclusionSuccess), pushed: true}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look, Send: out.send, Budget: func() Budget { return Budget{Stretch: 20} }})
		mustFollow(t, s, ana, 1, "team")
		pass(31 * time.Minute)
		if n := h.looks(); n > 8 || len(out.got) != 1 {
			t.Fatalf("%d requests and %d messages", n, len(out.got))
		}
		if late := out.got[0].State.SeenEndAt.Sub(out.got[0].State.EndedAt); late > 5*time.Second {
			t.Fatalf("told %s late", late)
		}
	})
}

func TestAFewLooksAtOnceAndNoneTwice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hub{run: lasting(time.Now(), 5*time.Hour, 2, model.ConclusionSuccess)}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look})
		for id := range int64(Limit) {
			mustFollow(t, s, ana, id+1)
		}
		h.set(func(h *hub) { h.slow, h.asked, h.top = 2*time.Second, nil, 0 })
		pass(10 * time.Minute)
		if h.top != looksAtOnce {
			t.Fatalf("%d looks at once, want %d", h.top, looksAtOnce)
		}
		if n := h.looks(); n < 600 || n > 20*41 {
			t.Fatalf("%d looks at 20 runs in 10 minutes", n)
		}
	})
}

func TestASubscriberHearsWhatThePersonFollows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hub{run: lasting(time.Now(), 10*time.Minute, 2, model.ConclusionSuccess)}
		s, _ := start(t, Config{Store: memoryStore(t), Look: h.look})
		mine, theirs := s.Subscribe(person(ana)), s.Subscribe(person(bia))
		defer theirs.Close()
		heard := func(b *Sub) bool {
			select {
			case <-b.Ready():
				return true
			default:
				return false
			}
		}
		mustFollow(t, s, ana, 1)
		if !heard(mine) || heard(theirs) {
			t.Fatal("a new follow is told to its person and to nobody else")
		}
		pass(4 * time.Minute)
		if heard(mine) {
			t.Fatal("told though nothing changed")
		}
		pass(90 * time.Second)
		if !heard(mine) || heard(theirs) {
			t.Fatal("a job that ended is told")
		}
		if err := s.Unfollow(t.Context(), person(ana), strings.ToLower(repo), 1); err != nil || !heard(mine) {
			t.Fatalf("the end of a follow is told: %v", err)
		}
		mine.Close()
		mine.Close()
		var none *Sub
		none.Close()
		if none.Ready() != nil {
			t.Fatal("no Sub hears nothing")
		}
		before := h.looks()
		pass(time.Hour)
		if h.looks() != before {
			t.Fatal("a run nobody follows is still looked at")
		}
	})
}

func TestOneOfSeveralServersLooksForAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, out := memoryStore(t), &sinks{}
		h := &hub{run: lasting(time.Now(), 10*time.Minute, 2, model.ConclusionSuccess)}
		cfg := Config{Store: st, Look: h.look, Send: out.send, Shared: true, Zone: time.UTC}
		_, _ = start(t, cfg)
		other := New(cfg)
		mustFollow(t, other, ana, 1, "team")
		mustFollow(t, other, bia, 1, "team")
		pass(6 * time.Minute)
		if row := only(t, other, ana); row.State.JobsDone != 1 || time.Since(row.State.CheckedAt) > 90*time.Second {
			t.Fatalf("the other server answers %+v", row.State)
		}
		if _, err := other.Follow(t.Context(), person(bia), repo, 1, nil); err != nil {
			t.Fatal(err)
		}
		pass(10 * time.Minute)
		if got := out.names(); !slices.Equal(got, []string{"team"}) || !only(t, other, bia).State.Over() {
			t.Fatalf("told %v", got)
		}
		if err := other.Unfollow(t.Context(), person(ana), repo, 1); err != nil {
			t.Fatal(err)
		}
		if err := other.Unfollow(t.Context(), person(bia), repo, 1); err != nil {
			t.Fatal(err)
		}
		pass(time.Minute)
		before := h.looks()
		pass(time.Hour)
		if h.looks() != before {
			t.Fatal("a run that another server let go is still looked at")
		}
	})
}

func TestARepositoryThatIsNotReadHereIsLeftToTheServerThatReadsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, out := memoryStore(t), &sinks{}
		reads := &hub{run: lasting(time.Now(), 40*time.Hour, 80, model.ConclusionSuccess)}
		other := &hub{run: reads.run, err: ErrNotRead}
		one, stop := start(t, Config{Store: st, Look: reads.look, Send: out.send})
		mustFollow(t, one, ana, 1, "team")
		two, _ := start(t, Config{Store: st, Look: other.look, Send: out.send})
		if _, err := two.Follow(t.Context(), person(ana), repo, 2, nil); !errors.Is(err, ErrNotRead) {
			t.Fatalf("a run of a repository that is not read here: %v", err)
		}
		pass(30 * time.Hour)
		if n := other.looks(); n > 400 {
			t.Fatalf("the other server tried %d times in 30 hours", n)
		}
		kept, err := st.AllFollows(t.Context())
		if err != nil || len(kept) != 1 || !kept[0].State.MissingAt.IsZero() || kept[0].State.Note != "" || time.Since(kept[0].State.CheckedAt) > 2*time.Hour {
			t.Fatalf("the store holds %+v (%v)", kept, err)
		}
		pass(11 * time.Hour)
		if got := out.names(); !slices.Equal(got, []string{"team"}) || !only(t, two, ana).State.Over() {
			t.Fatalf("told %v, the other server shows %+v", got, only(t, two, ana).State)
		}
		stop()
		pass(25 * time.Hour)
		if kept, err := st.AllFollows(t.Context()); err != nil || len(kept) != 0 {
			t.Fatalf("a day after nobody looked any more: %+v (%v)", kept, err)
		}
	})
}

func TestAnAnswerThatIsOlderChangesNothing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	run := lasting(now.Add(-time.Hour), 30*time.Minute, 2, model.ConclusionSuccess)
	tr := newTracked(model.Follow{Repo: repo, ID: 1}, now)
	tr.take(model.Glimpse{Run: run(1, now), At: now}, now)
	if !tr.state.Over() || tr.state.JobsDone != 2 || len(tr.held.Run.Jobs) != 0 {
		t.Fatalf("state = %+v", tr.state)
	}
	going := run(1, now.Add(-40*time.Minute))
	for name, got := range map[string]model.Glimpse{
		"read before": {Run: going, At: now.Add(-time.Minute)}, "the same attempt goes on again": {Run: going, At: now.Add(time.Minute)}, "nothing": {At: now.Add(time.Minute)},
	} {
		if again := tr.take(got, now.Add(time.Minute)); again || !tr.state.Over() || tr.state.JobsDone != 2 {
			t.Errorf("%s: %+v", name, tr.state)
		}
	}
	bare := run(1, now)
	bare.Jobs = nil
	if tr.take(model.Glimpse{Run: bare, At: now.Add(time.Minute)}, now.Add(time.Minute)); tr.state.JobsDone != 2 || !tr.state.SeenEndAt.Equal(now) {
		t.Errorf("a run without its jobs: %+v", tr.state)
	}
}

func TestTextOfARunIsCutToOneShortLine(t *testing.T) {
	t.Parallel()
	run := lasting(time.Now(), time.Minute, 1, model.ConclusionFailure)(1, time.Now().Add(time.Hour))
	run.Title = "a\nb\x00\t c" + strings.Repeat("é", 2*maxText)
	run.Jobs[0].Steps[0].Name = strings.Repeat("s", 5*maxText)
	st := stateOf(run, 0)
	if !strings.HasPrefix(st.Title, "a b c") || len([]rune(st.Title)) != maxText || strings.ContainsAny(st.Title, "\n\x00\t") {
		t.Fatalf("title = %q", st.Title)
	}
	if len([]rune(st.FirstFail)) > 2*maxText {
		t.Fatalf("%d characters say what failed", len([]rune(st.FirstFail)))
	}
}

func TestPace(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	going := func(change func(st *model.FollowState)) model.FollowState {
		st := model.FollowState{Status: model.StatusInProgress, StartedAt: now.Add(-10 * time.Minute), ChangedAt: now.Add(-time.Minute), JobsDone: 1, JobsTotal: 3}
		change(&st)
		return st
	}
	ago := func(d time.Duration) func(*model.FollowState) {
		return func(st *model.FollowState) { st.Status, st.SeenEndAt = model.StatusCompleted, now.Add(-d) }
	}
	for name, tc := range map[string]struct {
		st   model.FollowState
		b    Budget
		want time.Duration
	}{
		"goes on":                          {going(func(*model.FollowState) {}), Budget{}, 15 * time.Second},
		"in the last tenth":                {going(func(st *model.FollowState) { st.ExpectedS = 660 }), Budget{}, 5 * time.Second},
		"before the last tenth":            {going(func(st *model.FollowState) { st.ExpectedS = 670 }), Budget{}, 15 * time.Second},
		"a little late":                    {going(func(st *model.FollowState) { st.ExpectedS = 560 }), Budget{}, 5 * time.Second},
		"very late":                        {going(func(st *model.FollowState) { st.ExpectedS = 300 }), Budget{}, 15 * time.Second},
		"the last tenth of hours is short": {going(func(st *model.FollowState) { st.StartedAt, st.ExpectedS = now.Add(-4*time.Hour), 4*3600+400 }), Budget{}, 15 * time.Second},
		"every job is done":                {going(func(st *model.FollowState) { st.JobsDone = 3 }), Budget{}, 5 * time.Second},
		"every job is done for long":       {going(func(st *model.FollowState) { st.JobsDone, st.ChangedAt = 3, now.Add(-3*time.Minute) }), Budget{}, 15 * time.Second},
		"nothing changes for 20 minutes":   {going(func(st *model.FollowState) { st.ChangedAt = now.Add(-20 * time.Minute) }), Budget{}, 30 * time.Second},
		"waits for days":                   {going(func(st *model.FollowState) { st.ChangedAt = now.Add(-50 * time.Hour) }), Budget{}, 10 * time.Minute},
		"half of the budget is spent":      {going(func(*model.FollowState) {}), Budget{Stretch: 3}, 45 * time.Second},
		"hardly anything is left":          {going(func(*model.FollowState) {}), Budget{Scarce: true}, time.Minute},
		"ended now":                        {going(ago(0)), Budget{}, time.Minute},
		"ended half an hour ago":           {going(ago(30 * time.Minute)), Budget{}, 5 * time.Minute},
		"ended hours ago":                  {going(ago(5 * time.Hour)), Budget{}, 30 * time.Minute},
	} {
		if got := gapOf(tc.st, tc.b, now); got != tc.want {
			t.Errorf("%s: a look every %s, want %s", name, got, tc.want)
		}
	}
}
