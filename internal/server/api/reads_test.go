package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var readsAt = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

type clockOf struct{ ns atomic.Int64 }

func (c *clockOf) now() time.Time { return readsAt.Add(time.Duration(c.ns.Load())) }

func (c *clockOf) add(d time.Duration) { c.ns.Add(int64(d)) }

func TestAReadIsKeptForItsLifeAndReadAgainForAWiderWindow(t *testing.T) {
	t.Parallel()
	var clock clockOf
	var calls atomic.Int64
	r := newReads(clock.now, 10*time.Minute, func(_ context.Context, key string, since time.Time, _ *readOf[int]) (int, time.Time, error) {
		return int(calls.Add(1)), since, nil
	})
	get := func(since time.Time) int { return r.gather(t.Context(), []string{"a"}, since)["a"].val }
	week, month := readsAt.Add(-7*24*time.Hour), readsAt.Add(-30*24*time.Hour)
	if get(week) != 1 || get(week) != 1 || get(readsAt) != 1 {
		t.Fatalf("a narrower window was read again: %d calls", calls.Load())
	}
	if get(month) != 2 || get(week) != 2 {
		t.Errorf("a wider window = %d calls, want 2", calls.Load())
	}
	clock.add(11 * time.Minute)
	if get(week) != 3 {
		t.Errorf("after its life = %d calls, want 3", calls.Load())
	}
}

func TestAFailureIsKeptForAMinuteAndSaidInAPlainSentence(t *testing.T) {
	t.Parallel()
	var clock clockOf
	var calls atomic.Int64
	fail := error(&github.APIError{Status: http.StatusForbidden, Message: "Resource not accessible by <b>token</b>"})
	r := newReads(clock.now, time.Hour, func(context.Context, string, time.Time, *readOf[int]) (int, time.Time, error) {
		calls.Add(1)
		return 0, time.Time{}, fail
	})
	repos := []string{"o/a"}
	for range 3 {
		r.gather(t.Context(), repos, time.Time{})
	}
	if calls.Load() != 1 {
		t.Errorf("a failure was tried %d times in a minute", calls.Load())
	}
	st := stateOf(clock.now(), repos, r.gather(t.Context(), repos, time.Time{}), "caches", "read access")
	if st.Unavailable != 1 || st.Reason != "The token may not read the caches (HTTP 403). It needs read access." || st.RetryAfterS != 0 {
		t.Errorf("state = %+v", st)
	}
	clock.add(2 * time.Minute)
	r.gather(t.Context(), repos, time.Time{})
	if calls.Load() != 2 {
		t.Errorf("after a minute = %d calls, want 2", calls.Load())
	}
	for err, want := range map[error]string{
		&github.RateLimitError{Reset: readsAt.Add(20 * time.Minute)}: "The GitHub request budget is spent until 12:20 UTC, so the caches were not read.",
		errors.ErrUnsupported:                                "This source has no caches.",
		errors.New("dial tcp 10.0.0.1: token ghp_x refused"): "The caches could not be read.",
		&github.APIError{Status: http.StatusBadGateway}:      "GitHub failed (HTTP 502), so the caches were not read.",
		fmt.Errorf("request failed: %w", noAnswer{}):         "GitHub did not answer in time, or could not be reached from this server, so the caches were not read.",
		context.DeadlineExceeded:                             "GitHub did not answer in time, or could not be reached from this server, so the caches were not read.",
	} {
		if got := unreadReason(err, "caches", "read access"); got != want {
			t.Errorf("%v = %q, want %q", err, got, want)
		}
	}
}

type noAnswer struct{}

func (noAnswer) Error() string   { return "Client.Timeout exceeded while awaiting headers" }
func (noAnswer) Timeout() bool   { return true }
func (noAnswer) Temporary() bool { return true }

func TestWhatCouldNotBeReadSaysWhenItIsTriedAgain(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		want int
	}{
		"no answer":             {noAnswer{}, 20},
		"a failure of GitHub":   {&github.APIError{Status: http.StatusBadGateway}, 20},
		"a spent budget":        {&github.RateLimitError{Reset: readsAt.Add(20 * time.Minute)}, 19*60 + 20},
		"a budget back by then": {&github.RateLimitError{Reset: readsAt.Add(45 * time.Second)}, 20},
		"no permission":         {&github.APIError{Status: http.StatusForbidden}, 0},
		"not there":             {&github.APIError{Status: http.StatusNotFound}, 0},
		"no such thing":         {errors.ErrUnsupported, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var clock clockOf
			var calls atomic.Int64
			r := newReads(clock.now, time.Hour, func(_ context.Context, key string, _ time.Time, _ *readOf[int]) (int, time.Time, error) {
				calls.Add(1)
				if key == "o/whole" {
					return 1, time.Time{}, nil
				}
				return 0, time.Time{}, tc.err
			})
			repos := []string{"o/whole", "o/a"}
			read := func() model.ReadState {
				return stateOf(clock.now(), repos, r.gather(t.Context(), repos, time.Time{}), "runs", "read access")
			}
			read()
			clock.add(40 * time.Second)
			got := read()
			if got.RetryAfterS != tc.want || got.Read != 1 || got.Unavailable != 1 {
				t.Fatalf("40 seconds later = %+v, want another try in %d seconds", got, tc.want)
			}
			if tc.want == 0 {
				return
			}
			clock.add(time.Duration(tc.want)*time.Second - time.Nanosecond)
			if tc.want == 20 && (read().Unavailable != 1 || calls.Load() != 2) {
				t.Errorf("it was tried again too early: %d calls", calls.Load())
			}
			clock.add(time.Nanosecond)
			if read(); calls.Load() != 3 {
				t.Errorf("after the named time = %d calls, want 3", calls.Load())
			}
		})
	}
}

func TestTheFirstOfSeveralFailuresToBeTriedAgainNamesTheTime(t *testing.T) {
	t.Parallel()
	got := map[string]readOf[int]{
		"o/a": {err: &github.APIError{Status: http.StatusForbidden}, until: readsAt.Add(time.Second)},
		"o/b": {err: noAnswer{}, until: readsAt.Add(50 * time.Second)},
		"o/c": {err: noAnswer{}, until: readsAt.Add(9500 * time.Millisecond)},
		"o/d": {err: noAnswer{}, until: readsAt.Add(30 * time.Second)},
	}
	if st := stateOf(readsAt, []string{"o/a", "o/b", "o/c", "o/d"}, got, "runs", "read access"); st.RetryAfterS != 10 || st.Unavailable != 4 {
		t.Errorf("state = %+v, want another try in 10 seconds", st)
	}
}

func TestASlowReadIsPendingAndAtMostFourRunAtOnce(t *testing.T) {
	t.Parallel()
	var clock clockOf
	var running, most atomic.Int64
	gate := make(chan struct{})
	r := newReads(clock.now, time.Hour, func(_ context.Context, key string, _ time.Time, _ *readOf[string]) (string, time.Time, error) {
		if n := running.Add(1); n > most.Load() {
			most.Store(n)
		}
		<-gate
		running.Add(-1)
		return strings.ToUpper(key), time.Time{}, nil
	})
	r.wait = 20 * time.Millisecond
	keys := strings.Split("abcdefghij", "")
	if got := r.gather(t.Context(), keys, time.Time{}); len(got) != 0 {
		t.Fatalf("a slow read answered: %v", got)
	}
	if st := stateOf(clock.now(), keys, map[string]readOf[string]{}, "runs", ""); st.Pending != 10 || st.Reason != "" {
		t.Errorf("state = %+v", st)
	}
	close(gate)
	r.wait = 5 * time.Second
	if got := r.gather(t.Context(), keys, time.Time{}); len(got) != 10 || got["j"].val != "J" {
		t.Errorf("then = %v", got)
	}
	if most.Load() > readWorkers {
		t.Errorf("%d reads ran at once, the most is %d", most.Load(), readWorkers)
	}
}

func TestOnlySoManyReadsAreKept(t *testing.T) {
	t.Parallel()
	var clock clockOf
	r := newReads(clock.now, time.Hour, func(_ context.Context, key int, _ time.Time, _ *readOf[int]) (int, time.Time, error) {
		return key, time.Time{}, nil
	})
	for i := range readsKept + 40 {
		clock.add(time.Second)
		r.gather(t.Context(), []int{i}, time.Time{})
	}
	if len(r.kept) != readsKept {
		t.Errorf("%d kept, the most is %d", len(r.kept), readsKept)
	}
	if _, ok := r.last(0); ok {
		t.Error("the oldest was not the one dropped")
	}
	if v, ok := r.last(readsKept + 39); !ok || v != readsKept+39 {
		t.Error("the newest was dropped")
	}
}

func pastOf(workflow string, n int, every time.Duration) []finishedRun {
	out := make([]finishedRun, n)
	for i := range out {
		out[i] = finishedRun{Run: model.Run{RunRef: model.RunRef{Repo: "o/r", ID: int64(i + 1)}, Workflow: workflow, CreatedAt: readsAt.Add(-time.Duration(i) * every)}}
	}
	return out
}

func TestTheSampleTakesFromEveryWorkflow(t *testing.T) {
	t.Parallel()
	refs := sampleRuns(append(pastOf("busy", 400, time.Minute), pastOf("rare", 3, 24*time.Hour)...), 20, 21)
	got := map[string]int{}
	for _, r := range refs {
		got[r.rs.Workflow]++
	}
	if len(refs) != 21 || got["rare"] != 3 || got["busy"] != 18 {
		t.Errorf("%d runs: %v", len(refs), got)
	}
}

func TestThePlanOfTheQueueKeepsTheNewestRunsWithoutAGap(t *testing.T) {
	t.Parallel()
	var runs []scanRef
	for _, r := range pastOf("ci", 1000, time.Hour) {
		runs = append(runs, scanRef{repo: r.Repo, rs: r.summary()})
	}
	picked, whole := planRuns(runs)
	if len(picked) != replayRuns+spreadRuns || whole != replayRuns || picked[whole-1].rs.ID != replayRuns {
		t.Fatalf("%d picked, %d without a gap", len(picked), whole)
	}
	if last := picked[len(picked)-1].rs.ID; last < 950 {
		t.Errorf("the rest stops at run %d of 1000", last)
	}
	if few, all := planRuns(runs[:10]); len(few) != 10 || all != 10 {
		t.Errorf("a short window = %d of %d", all, len(few))
	}
}
