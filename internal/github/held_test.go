package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

type page struct {
	status int
	body   string
	to     string
}

type tellingGitHub struct {
	*httptest.Server
	mu    sync.Mutex
	pages map[string]page
	asked []string
	busy  int
	most  int
	gate  chan struct{}
}

func newTellingGitHub(t *testing.T) *tellingGitHub {
	t.Helper()
	g := &tellingGitHub{pages: map[string]page{}}
	g.Server = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(func() { g.release(); g.Close() })
	return g
}

func (g *tellingGitHub) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	p, gate := g.pages[r.URL.Path], g.gate
	g.asked = append(g.asked, r.URL.Path)
	g.busy++
	g.most = max(g.most, g.busy)
	g.mu.Unlock()
	defer func() { g.mu.Lock(); g.busy--; g.mu.Unlock() }()
	if gate != nil {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
	}
	if p.to != "" {
		http.Redirect(w, r, "http://"+r.Host+p.to, http.StatusFound)
		return
	}
	if p.status != 0 {
		w.WriteHeader(p.status)
		_, _ = fmt.Fprintf(w, `{"message":%q}`, http.StatusText(p.status))
		return
	}
	tag := fmt.Sprintf("%q", p.body)
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write([]byte(p.body))
}

func (g *tellingGitHub) set(path string, p page) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pages[path] = p
}

func (g *tellingGitHub) hold() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.gate = make(chan struct{})
}

func (g *tellingGitHub) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.gate != nil {
		close(g.gate)
		g.gate = nil
	}
}

func (g *tellingGitHub) serving(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		g.mu.Lock()
		busy := g.busy
		g.mu.Unlock()
		if busy >= n {
			return
		}
	}
	t.Fatalf("GitHub never got %d requests at once", n)
}

func (g *tellingGitHub) take() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := g.asked
	g.asked = nil
	return out
}

type testClock struct{ ns atomic.Int64 }

func newTestClock() *testClock {
	c := &testClock{}
	c.ns.Store(time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC).UnixNano())
	return c
}

func (c *testClock) now() time.Time      { return time.Unix(0, c.ns.Load()).UTC() }
func (c *testClock) add(d time.Duration) { c.ns.Add(int64(d)) }

type told struct {
	repo, piece string
	found       trail.Outcome
}

type heldClient struct {
	*Client
	told chan told
}

func (g *tellingGitHub) client(cache *memCache, clock *testClock) heldClient {
	c := heldClient{Client: NewClient("tok", g.URL), told: make(chan told, 1024)}
	c.now = clock.now
	if cache != nil {
		c.SetCache(cache)
	}
	c.OnChecked(func(_ context.Context, repo, piece string, found trail.Outcome) {
		c.told <- told{repo, strings.Replace(piece, g.URL, "", 1), found}
	})
	return c
}

func (c heldClient) next(t *testing.T) told {
	t.Helper()
	select {
	case got := <-c.told:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("no check ended")
		return told{}
	}
}

func (c heldClient) pending() bool {
	c.behind.mu.Lock()
	defer c.behind.mu.Unlock()
	return len(c.behind.queued) > 0
}

func (c heldClient) text(ctx context.Context, path string) string {
	var out struct{ V string }
	if err := c.GetJSON(ctx, path, &out); err != nil {
		return err.Error()
	}
	return out.V
}

func ended(ctx context.Context, at time.Time) context.Context { return model.WithEnded(ctx, &at) }

const branches = "/repos/o/r/branches"

func TestWhatWasReadOnceIsAnsweredAtOnceAndCheckedBehindTheAnswer(t *testing.T) {
	t.Parallel()
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart %v", restart), func(t *testing.T) {
			t.Parallel()
			gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
			gh.set(branches, page{body: `{"v":"one"}`})
			c := gh.client(cache, clock)
			if got := c.text(WithStale(t.Context()), branches); got != "one" {
				t.Fatalf("first read = %q", got)
			}
			if restart {
				c = gh.client(cache, clock)
			}
			gh.take()
			clock.add(time.Hour)

			gh.hold()
			if got := c.text(WithStale(t.Context()), branches); got != "one" {
				t.Fatalf("second read = %q", got)
			}
			gh.release()
			if got, want := c.next(t), (told{"o/r", branches, trail.Same}); got != want {
				t.Fatalf("check told %+v, want %+v", got, want)
			}

			clock.add(time.Hour)
			gh.set(branches, page{body: `{"v":"two"}`})
			if got := c.text(WithStale(t.Context()), branches); got != "one" {
				t.Fatalf("read before the check ended = %q", got)
			}
			if got, want := c.next(t), (told{"o/r", branches, trail.Changed}); got != want {
				t.Fatalf("check told %+v, want %+v", got, want)
			}
			gh.take()
			if got := c.text(WithHeld(t.Context()), branches); got != "two" {
				t.Fatalf("read after the change = %q", got)
			}
			if asked := gh.take(); len(asked) != 0 {
				t.Fatalf("a read that a check caused asked GitHub again: %v", asked)
			}
		})
	}
}

func TestAPageOpenedManyTimesAsksOnce(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"one"}`})
	c := gh.client(nil, clock)
	c.text(t.Context(), branches)
	gh.take()
	clock.add(checkGap)

	gh.hold()
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() { c.text(WithStale(t.Context()), branches) })
	}
	wg.Wait()
	gh.release()
	c.next(t)
	for range 100 {
		c.text(WithStale(t.Context()), branches)
	}
	if asked := gh.take(); len(asked) != 1 {
		t.Fatalf("asked %d times, want once until the gap is over", len(asked))
	}
	clock.add(checkGap)
	c.text(WithStale(t.Context()), branches)
	c.next(t)
	if asked := gh.take(); len(asked) != 1 {
		t.Fatalf("asked %d times after the gap", len(asked))
	}
}

func TestAFailedCheckIsNotRepeatedWithinTheGap(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"one"}`})
	c := gh.client(nil, clock)
	c.text(t.Context(), branches)
	clock.add(time.Hour)
	gh.set(branches, page{status: http.StatusBadGateway})
	gh.take()
	read := func() {
		t.Helper()
		if got := c.text(WithStale(t.Context()), branches); got != "one" {
			t.Fatalf("read = %q while GitHub fails", got)
		}
	}
	read()
	if got := c.next(t); got.found != trail.Failed {
		t.Fatalf("told %+v", got)
	}
	if asked := gh.take(); len(asked) == 0 {
		t.Fatal("the check never asked GitHub")
	}
	for range 3 {
		read()
	}
	for c.pending() {
		time.Sleep(time.Millisecond)
	}
	if asked := gh.take(); len(asked) != 0 {
		t.Fatalf("asked %v again within the gap", asked)
	}
}

func TestChecksRunFewAtATimeAndNeverPileUp(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	c := gh.client(nil, clock)
	paths := make([]string, checksAtOnce+checksWaiting+40)
	for i := range paths {
		paths[i] = fmt.Sprintf("/repos/o/r/branches/%d", i)
		gh.set(paths[i], page{body: `{"v":"one"}`})
		c.text(t.Context(), paths[i])
	}
	clock.add(time.Hour)
	gh.take()
	gh.hold()
	for _, path := range paths {
		c.text(WithStale(t.Context()), path)
	}
	c.behind.mu.Lock()
	waiting := len(c.behind.waiting)
	c.behind.mu.Unlock()
	if waiting > checksWaiting {
		t.Fatalf("%d checks wait", waiting)
	}
	gh.release()
	for range waiting {
		c.next(t)
	}
	gh.mu.Lock()
	defer gh.mu.Unlock()
	if gh.most > checksAtOnce {
		t.Fatalf("%d checks at once, want at most %d", gh.most, checksAtOnce)
	}
	if len(gh.asked) >= len(paths) {
		t.Fatalf("%d checks were asked, want the ones over the limit left out", len(gh.asked))
	}
}

func TestTheChecksEndWithTheServer(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	c := gh.client(nil, clock)
	paths := []string{"/repos/o/r/a", "/repos/o/r/b", "/repos/o/r/c", "/repos/o/r/d", "/repos/o/r/e", "/repos/o/r/f"}
	for _, path := range paths {
		gh.set(path, page{body: `{"v":"one"}`})
		c.text(t.Context(), path)
	}
	life, end := context.WithCancel(t.Context())
	c.Bind(life)
	clock.add(time.Hour)
	gh.take()
	gh.hold()
	for _, path := range paths {
		c.text(WithStale(t.Context()), path)
	}
	gh.serving(t, checksAtOnce)
	end()
	for range checksAtOnce {
		if got := c.next(t); got.found != trail.Failed {
			t.Fatalf("told %+v after the end", got)
		}
	}
	if got := c.text(WithStale(t.Context()), paths[0]); got != "one" {
		t.Fatalf("read = %q", got)
	}
	gh.release()
	if asked := gh.take(); len(asked) > checksAtOnce {
		t.Fatalf("asked %v after the server ended", asked)
	}
}

func TestNothingIsCheckedBehindWhileTheBudgetIsPaused(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"one"}`})
	c := gh.client(nil, clock)
	c.text(t.Context(), branches)
	gh.take()
	g := NewGovernor(10, clock.now)
	c.SetGovernor(g)
	for range 101 {
		g.Observe(1000, 800, clock.now().Add(3*time.Hour), true)
	}
	clock.add(time.Hour)
	if got := c.text(WithStale(t.Context()), branches); got != "one" {
		t.Fatalf("read = %q", got)
	}
	time.Sleep(20 * time.Millisecond)
	if asked := gh.take(); len(asked) != 0 {
		t.Fatalf("asked %v with a paused budget", asked)
	}
}

func TestARefusalIsRememberedPerAddressUntilAPersonRefreshes(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusNotFound, http.StatusForbidden, http.StatusGone} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
			const path, other = "/repos/o/r/branches/main/protection/required_status_checks", "/repos/o/r/branches/dev/protection/required_status_checks"
			gh.set(path, page{status: status})
			gh.set(other, page{body: `{"v":"dev"}`})
			refused := &APIError{Status: status, Message: http.StatusText(status)}
			c := gh.client(cache, clock)
			for _, mode := range []context.Context{t.Context(), WithStale(t.Context()), WithHeld(t.Context())} {
				if got := c.text(mode, path); got != refused.Error() {
					t.Fatalf("read = %q", got)
				}
			}
			if asked := gh.take(); len(asked) != 1 {
				t.Fatalf("asked %d times, want the refusal remembered", len(asked))
			}
			if got := c.text(t.Context(), other); got != "dev" {
				t.Fatalf("another address = %q", got)
			}
			gh.take()

			again := gh.client(cache, clock)
			if got := again.text(WithStale(t.Context()), path); got != refused.Error() || len(gh.take()) != 0 {
				t.Fatalf("read after a restart = %q", got)
			}
			gh.set(path, page{body: `{"v":"open"}`})
			if got := again.text(WithAsk(t.Context()), path); got != "open" {
				t.Fatalf("read after a refresh = %q", got)
			}
		})
	}
}

func TestAnOldRefusalIsAnsweredAtOnceAndCheckedBehind(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	const path = "/repos/o/r/pulls/9"
	gh.set(path, page{status: http.StatusNotFound})
	c := gh.client(nil, clock)
	c.text(t.Context(), path)
	gh.set(path, page{body: `{"v":"opened"}`})
	gh.take()
	clock.add(refusedCheckGap - time.Second)
	c.text(WithStale(t.Context()), path)
	time.Sleep(20 * time.Millisecond)
	if asked := gh.take(); len(asked) != 0 {
		t.Fatalf("a refusal of nine minutes was asked again: %v", asked)
	}
	clock.add(time.Second)
	if got := c.text(WithStale(t.Context()), path); got != "github: HTTP 404: Not Found" {
		t.Fatalf("read = %q, want the refusal at once", got)
	}
	if got := c.next(t); got.found != trail.Changed {
		t.Fatalf("told %+v", got)
	}
	if got := c.text(WithHeld(t.Context()), path); got != "opened" {
		t.Fatalf("read after the check = %q", got)
	}
}

func TestAPollerAsksAgainOnceARefusalIsOld(t *testing.T) {
	t.Parallel()
	for status, lasts := range map[int]time.Duration{http.StatusNotFound: missingFor, http.StatusForbidden: forbiddenFor} {
		gh, clock := newTellingGitHub(t), newTestClock()
		gh.set(branches, page{status: status})
		c := gh.client(nil, clock)
		c.text(t.Context(), branches)
		clock.add(lasts - time.Second)
		c.text(t.Context(), branches)
		if asked := gh.take(); len(asked) != 1 {
			t.Errorf("%d asked %d times within %v", status, len(asked), lasts)
		}
		clock.add(time.Second)
		c.text(t.Context(), branches)
		if asked := gh.take(); len(asked) != 1 {
			t.Errorf("%d asked %d times after %v", status, len(asked), lasts)
		}
	}
}

func TestARefusalBelongsToTheCredentialThatGotIt(t *testing.T) {
	t.Parallel()
	gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
	gh.set(branches, page{status: http.StatusNotFound})
	gh.client(cache, clock).text(t.Context(), branches)
	gh.set(branches, page{body: `{"v":"seen"}`})
	other := NewClient("another", gh.URL)
	other.now = clock.now
	other.SetCache(cache)
	if got := (heldClient{Client: other}).text(WithStale(t.Context()), branches); got != "seen" {
		t.Fatalf("read with another token = %q", got)
	}
	for key, e := range cache.m {
		if strings.Contains(key, "tok") || strings.Contains(string(e.Body), `"tok"`) {
			t.Fatalf("the store names the token: %s %s", key, e.Body)
		}
	}
}

func TestADeletedRunStaysReadable(t *testing.T) {
	t.Parallel()
	gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
	const path = "/repos/o/r/actions/runs/7"
	gh.set(path, page{body: `{"v":"finished"}`})
	c := gh.client(cache, clock)
	c.text(t.Context(), path)
	gh.set(path, page{status: http.StatusNotFound})
	clock.add(time.Hour)
	c.text(WithStale(t.Context()), path)
	if got := c.next(t); got.found != trail.Same {
		t.Fatalf("told %+v, want nothing new for the page", got)
	}
	c = gh.client(cache, clock)
	gh.take()
	for range 3 {
		if got := c.text(WithStale(t.Context()), path); got != "finished" {
			t.Fatalf("read of a deleted run = %q", got)
		}
	}
	if asked := gh.take(); len(asked) != 0 {
		t.Fatalf("asked %v about a deleted run", asked)
	}
	if got := c.text(WithAsk(t.Context()), path); got != "github: HTTP 404: Not Found" {
		t.Fatalf("a refresh of a deleted run = %q", got)
	}
	if got := c.text(WithStale(t.Context()), path); got != "finished" {
		t.Fatalf("read after the refresh = %q", got)
	}
}

func TestARefusalReplacesWhatWasHeldOfAnythingElse(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	const path = "/repos/o/r/branches/main/protection/required_status_checks"
	gh.set(path, page{body: `{"v":"required"}`})
	c := gh.client(nil, clock)
	c.text(t.Context(), path)
	gh.set(path, page{status: http.StatusNotFound})
	clock.add(time.Hour)
	c.text(WithStale(t.Context()), path)
	if got := c.next(t); got.found != trail.Changed {
		t.Fatalf("told %+v", got)
	}
	if got := c.text(WithHeld(t.Context()), path); got != "github: HTTP 404: Not Found" {
		t.Fatalf("read = %q, want the protection gone", got)
	}
}

func TestTheAnnotationsOfAJobAreFinalTwoMinutesAfterItsEnd(t *testing.T) {
	t.Parallel()
	gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
	const path = "/repos/o/r/check-runs/5/annotations"
	gh.set(path, page{body: `{"v":"late"}`})
	job := func(mode func(context.Context) context.Context) context.Context {
		return ended(mode(t.Context()), clockStart())
	}
	c := gh.client(cache, clock)
	clock.add(annotationsSettle - time.Second)
	c.text(job(WithStale), path)
	clock.add(time.Minute)
	gh.take()
	c.text(job(WithStale), path)
	if got := c.next(t); got.found != trail.Same {
		t.Fatalf("told %+v", got)
	}
	gh.take()
	for _, use := range []heldClient{c, gh.client(cache, clock)} {
		clock.add(24 * time.Hour)
		for _, mode := range []func(context.Context) context.Context{WithStale, WithHeld, Waiting} {
			if got := use.text(job(mode), path); got != "late" {
				t.Fatalf("read = %q", got)
			}
		}
	}
	time.Sleep(20 * time.Millisecond)
	if asked := gh.take(); len(asked) != 0 {
		t.Fatalf("asked %v again for annotations that cannot change", asked)
	}
	c.text(job(WithAsk), path)
	if asked := gh.take(); len(asked) != 1 {
		t.Fatalf("a refresh asked %d times", len(asked))
	}
}

func TestTheAnnotationsOfAJobThatGoesOnAreAskedForRarely(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	const path = "/repos/o/r/check-runs/5/annotations"
	gh.set(path, page{body: `{"v":"first"}`})
	c := gh.client(nil, clock)
	c.text(t.Context(), path)
	gh.take()
	asks := func(ctx context.Context) bool {
		t.Helper()
		if c.text(ctx, path); !c.pending() && len(gh.take()) == 0 {
			return false
		}
		c.next(t)
		gh.take()
		return true
	}
	for minute := range 9 {
		if clock.add(time.Minute); asks(WithStale(t.Context())) {
			t.Fatalf("asked again after %d minutes", minute+1)
		}
	}
	if clock.add(time.Minute); !asks(WithStale(t.Context())) {
		t.Error("not asked again after ten minutes")
	}
	if clock.add(checkGap); asks(WithStale(t.Context())) {
		t.Error("asked twice within ten minutes")
	}
	over := clock.now()
	if !asks(ended(WithStale(t.Context()), over)) {
		t.Error("not asked again when the job had ended")
	}
	if clock.add(annotationsSettle - time.Second); asks(ended(WithStale(t.Context()), over)) {
		t.Error("asked again while some can still come")
	}
	if clock.add(time.Second); !asks(ended(WithStale(t.Context()), over)) {
		t.Error("not asked once more two minutes after the end")
	}
	if clock.add(time.Hour); asks(ended(WithStale(t.Context()), over)) {
		t.Error("asked again for annotations that cannot change")
	}
}

func clockStart() time.Time { return newTestClock().now() }

func TestAnArtifactListIsFinalUntilANewAttemptOrAnExpiry(t *testing.T) {
	t.Parallel()
	const path = "/repos/o/r/actions/runs/7/artifacts"
	expires := clockStart().Add(48 * time.Hour)
	body := `{"v":"list","total_count":2,"artifacts":[{"id":1,"expired":true,"expires_at":"2026-12-01T00:00:00Z"},{"id":2,"expires_at":"` + expires.Format(time.RFC3339) + `"}]}`
	for _, tc := range []struct {
		name  string
		ended time.Duration
		wait  time.Duration
		asks  int
	}{
		{"read ten minutes after the end", -artifactsSettle, time.Hour, 0},
		{"read sooner, when one can still arrive", -artifactsSettle + time.Second, time.Hour, 1},
		{"an attempt that ended later", time.Hour, 2 * time.Hour, 1},
		{"the nearest expiry passed", -artifactsSettle, 48 * time.Hour, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gh, clock := newTellingGitHub(t), newTestClock()
			gh.set(path, page{body: body})
			c := gh.client(nil, clock)
			c.text(t.Context(), path)
			gh.take()
			clock.add(tc.wait)
			if got := c.text(ended(WithStale(t.Context()), clockStart().Add(tc.ended)), path); got != "list" {
				t.Fatalf("read = %q", got)
			}
			if tc.asks > 0 {
				c.next(t)
			} else {
				time.Sleep(20 * time.Millisecond)
			}
			if asked := gh.take(); len(asked) != tc.asks {
				t.Fatalf("asked %d times, want %d", len(asked), tc.asks)
			}
		})
	}
}

func TestTheChecksOfACommitAndTheNewestAttemptOfARunAreAlwaysCheckedBehind(t *testing.T) {
	t.Parallel()
	for _, path := range []string{
		"/repos/o/r/commits/0123456789012345678901234567890123456789/check-suites",
		"/repos/o/r/commits/0123456789012345678901234567890123456789/check-runs",
		"/repos/o/r/actions/runs/7",
		"/repos/o/r/pulls/3",
	} {
		gh, clock := newTellingGitHub(t), newTestClock()
		gh.set(path, page{body: `{"v":"one","state":"closed","status":"completed","conclusion":"success","run_attempt":1}`})
		c := gh.client(nil, clock)
		c.text(t.Context(), path)
		gh.set(path, page{body: `{"v":"two","state":"open","status":"queued","run_attempt":2}`})
		clock.add(30 * 24 * time.Hour)
		if got := c.text(ended(WithStale(t.Context()), clockStart()), path); got != "one" {
			t.Fatalf("%s read = %q", path, got)
		}
		if got := c.next(t); got.found != trail.Changed {
			t.Errorf("%s told %+v, want the change", path, got)
		}
	}
}

func TestWhatAWebhookOutdatedIsReadAgainEvenByAReadThatAsksNothing(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"one"}`})
	c := gh.client(nil, clock)
	c.text(t.Context(), branches)
	gh.set(branches, page{body: `{"v":"two"}`})
	c.Outdated("O/R")
	if got := c.text(WithHeld(t.Context()), branches); got != "two" {
		t.Fatalf("read = %q", got)
	}
	if got := c.next(t); got.found != trail.Changed {
		t.Fatalf("told %+v", got)
	}
	clock.add(time.Millisecond)
	gh.set(branches, page{body: `{"v":"three"}`})
	c.Outdated("o/r")
	if got := c.text(WithStale(t.Context()), branches); got != "two" {
		t.Fatalf("read = %q", got)
	}
	if got := c.next(t); got.found != trail.Changed {
		t.Fatalf("told %+v, want the check in spite of the gap", got)
	}
}

func TestAStrictClientNeitherAnswersFromWhatIsHeldNorRemembersRefusals(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"allowed"}`})
	c := gh.client(nil, clock)
	c.Strict()
	c.text(WithStale(t.Context()), branches)
	gh.set(branches, page{status: http.StatusNotFound})
	if got := c.text(WithStale(t.Context()), branches); got != "github: HTTP 404: Not Found" {
		t.Fatalf("read = %q after the permission was taken away", got)
	}
	gh.set(branches, page{body: `{"v":"allowed"}`})
	if got := c.text(WithHeld(t.Context()), branches); got != "allowed" {
		t.Fatalf("read = %q after the permission came back", got)
	}
}

func TestTheReadersThatShareAReadTellAChangeOnce(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"one"}`})
	c := gh.client(nil, clock)
	c.text(t.Context(), branches)
	gh.set(branches, page{body: `{"v":"two"}`})
	gh.take()
	gh.hold()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { c.text(WithAsk(t.Context()), branches) })
	}
	gh.serving(t, 1)
	gh.release()
	wg.Wait()
	changes := 0
	for len(c.told) > 0 {
		if (<-c.told).found == trail.Changed {
			changes++
		}
	}
	if changes != 1 {
		t.Fatalf("the change was told %d times", changes)
	}
}

func TestAKeptValueIsAnsweredAtOnceAndAskedForBehind(t *testing.T) {
	t.Parallel()
	clock, cache := newTestClock(), &memCache{}
	gh := newTellingGitHub(t)
	var asks atomic.Int32
	value, fail := []string{"one"}, error(nil)
	k := kept[[]string]{key: "list|o/r", repo: "o/r", every: time.Minute, young: true, ask: func(context.Context) ([]string, error) {
		asks.Add(1)
		return value, fail
	}}
	c := gh.client(cache, clock)
	read := func(ctx context.Context) string {
		v, err := keep(ctx, c.Client, k)
		return fmt.Sprint(v, err)
	}
	if got := read(WithStale(t.Context())); got != "[one] <nil>" {
		t.Fatalf("first read = %s", got)
	}
	value = []string{"two"}
	for _, mode := range []context.Context{t.Context(), WithStale(t.Context()), WithHeld(t.Context())} {
		if got := read(mode); got != "[one] <nil>" || asks.Load() != 1 {
			t.Fatalf("read within the time = %s after %d asks", got, asks.Load())
		}
	}
	k.young = false
	if got := read(t.Context()); got != "[two] <nil>" || asks.Load() != 2 {
		t.Fatalf("a poller of what it wants new got %s after %d asks", got, asks.Load())
	}
	value = []string{"one"}
	if got := read(t.Context()); got != "[one] <nil>" {
		t.Fatalf("read = %s", got)
	}
	for len(c.told) > 0 {
		<-c.told
	}
	asks.Store(1)
	value = []string{"two"}
	c = gh.client(cache, clock)
	clock.add(time.Hour)
	if got := read(WithHeld(t.Context())); got != "[one] <nil>" || asks.Load() != 1 {
		t.Fatalf("held read = %s after %d asks", got, asks.Load())
	}
	if got := read(WithStale(t.Context())); got != "[one] <nil>" {
		t.Fatalf("read after an hour = %s", got)
	}
	if got, want := c.next(t), (told{"o/r", "kept|list|o/r", trail.Changed}); got != want {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	if got := read(WithHeld(t.Context())); got != "[two] <nil>" {
		t.Fatalf("read after the check = %s", got)
	}

	value = []string{"three"}
	if got := read(WithAsk(t.Context())); got != "[three] <nil>" {
		t.Fatalf("read of a refresh = %s", got)
	}
	c.next(t)
	fail = errors.New("no answer")
	clock.add(time.Hour)
	if got := read(WithStale(t.Context())); got != "[three] <nil>" {
		t.Fatalf("read while GitHub fails = %s", got)
	}
	if got := c.next(t); got.found != trail.Failed {
		t.Fatalf("told %+v", got)
	}
	if got := read(t.Context()); got != "[] no answer" {
		t.Fatalf("a poller got %s, want the failure", got)
	}
}

func TestAKeptValueThatDoesNotHoldIsWaitedFor(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	c := newTellingGitHub(t).client(nil, clock)
	value := "refused"
	k := kept[string]{key: "status", every: time.Minute, ask: func(context.Context) (string, error) { return value, nil }, holds: func(v string) bool { return v == "connected" }}
	read := func(ctx context.Context) string { v, _ := keep(ctx, c.Client, k); return v }
	read(WithStale(t.Context()))
	value = "connected"
	if got := read(WithStale(t.Context())); got != "refused" {
		t.Fatalf("read within the time = %s", got)
	}
	clock.add(time.Hour)
	if got := read(WithStale(t.Context())); got != "connected" {
		t.Fatalf("read = %s, want the answer that was waited for", got)
	}
}

func TestTheAskBehindAKeptValueWaitsForGitHubAndRecordsNothing(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"one"}`})
	c := gh.client(nil, clock)
	board := trail.New(clock.now)
	ctx, open := board.Open(WithStale(t.Context()), "", "/a")
	defer open.Close()
	k := kept[string]{key: "v", repo: "o/r", every: time.Minute, ask: func(ctx context.Context) (string, error) {
		trail.Used(ctx, "inner", clock.now().Add(-time.Hour))
		return c.text(ctx, branches), nil
	}}
	if v, err := keep(ctx, c.Client, k); v != "one" || err != nil {
		t.Fatalf("first read = %s, %v", v, err)
	}
	if at, checks := trail.Age(ctx); !at.Equal(clock.now()) || checks != 0 {
		t.Fatalf("age = %v, %d checks, want only the kept value recorded", at, checks)
	}
	gh.set(branches, page{body: `{"v":"two"}`})
	clock.add(time.Hour)
	if v, _ := keep(ctx, c.Client, k); v != "one" {
		t.Fatalf("second read = %s", v)
	}
	for c.next(t).piece != keptPrefix+k.key {
	}
	if v, _ := keep(WithHeld(ctx), c.Client, k); v != "two" {
		t.Fatalf("read after the check = %s, want what GitHub says now", v)
	}
}

func TestAnAnswerIsToldOfTheChecksBehindIt(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	c := NewClient("tok", gh.URL)
	c.now = clock.now
	board := trail.New(clock.now)
	c.OnChecked(board.Checked)
	gh.set("/repos/o/r/actions/runs", page{body: `{"v":"one"}`})
	read := func(mode func(context.Context) context.Context) (time.Time, int) {
		ctx, open := board.Open(mode(t.Context()), "", "/api/x")
		defer open.Close()
		var out struct{ V string }
		if err := c.GetJSON(ctx, "/repos/o/r/actions/runs?per_page=1", &out); err != nil {
			t.Fatal(err)
		}
		return trail.Age(ctx)
	}
	start := clock.now()
	read(WithStale)
	sub := board.Subscribe("")
	defer sub.Close()
	clock.add(time.Hour)
	gh.set("/repos/o/r/actions/runs", page{body: `{"v":"two"}`})
	if at, checks := read(WithStale); !at.Equal(start) || checks != 1 {
		t.Fatalf("age = %v, %d checks, want an hour and one check", at, checks)
	}
	select {
	case <-sub.Ready():
	case <-time.After(10 * time.Second):
		t.Fatal("the reader was not told")
	}
	if got := sub.Take(); len(got) != 1 || !got[0].Changed || !got[0].At.Equal(clock.now()) {
		t.Fatalf("told %+v", got)
	}
	if at, checks := read(WithHeld); !at.Equal(clock.now()) || checks != 0 {
		t.Fatalf("age = %v, %d checks after the check", at, checks)
	}
}
