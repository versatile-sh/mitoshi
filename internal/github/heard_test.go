package github

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const recorded = "../../e2e/webhook-replay/testdata/github"

func (c heldClient) drain() []string {
	var out []string
	for {
		select {
		case got := <-c.told:
			out = append(out, got.piece)
		default:
			slices.Sort(out)
			return out
		}
	}
}

func hookOf(t *testing.T, event, body string) Hook {
	t.Helper()
	h, ok := ParseHook(event, []byte(body), clockStart())
	if !ok {
		t.Fatalf("the %s delivery was not read: %s", event, body)
	}
	return h
}

func recordedHook(t *testing.T, name string) Hook {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(recorded, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	event, _, _ := strings.Cut(name, ".")
	return hookOf(t, event, string(body))
}

func TestARecordedDeliveryTellsExactlyThePiecesItIsAbout(t *testing.T) {
	t.Parallel()
	const (
		repo     = "versatile-sh/mitoshi"
		pulls    = "kept|pulls|" + repo
		contexts = "kept|pull-contexts|" + repo
		pull     = "/repos/" + repo + "/pulls/378"
		about    = "kept|pull-context|" + repo + "#378"
		open     = "kept|open-pulls|" + repo
		counts   = "kept|pull-counts|" + repo
		checks   = "/repos/" + repo + "/commits/a5589f9052db7aa16d903746547aeaae6c311521/check-runs?per_page=100"
		going    = "/repos/" + repo + "/actions/runs/50679942971"
		ended    = "/repos/" + repo + "/actions/runs/50679739929"
		uploads  = ended + "/artifacts?per_page=100"
	)
	for name, want := range map[string][]string{
		"workflow_run.requested":   {pulls, going, going + "/attempts/1"},
		"workflow_run.in_progress": {pulls, going, going + "/attempts/1"},
		"workflow_run.completed":   {checks, endsPrefix + checks, contexts, pulls, ended, ended + "/attempts/1", uploads},
		"workflow_job.queued":      nil,
		"workflow_job.in_progress": nil,
		"workflow_job.completed":   {pulls, uploads},
		"check_run.created":        nil,
		"check_run.completed":      nil,
		"pull_request.opened":      {pull, about, open, counts, pulls},
		"pull_request.synchronize": {pull, about, pulls},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gh := newTellingGitHub(t)
			c := gh.client(nil, newTestClock())
			c.Heard(recordedHook(t, name))
			slices.Sort(want)
			if got := c.drain(); !slices.Equal(got, want) {
				t.Errorf("told %q\nwant %q", got, want)
			}
			if asked := gh.take(); len(asked) != 0 {
				t.Errorf("the delivery itself asked GitHub: %v", asked)
			}
		})
	}
}

const (
	checksOfHead = "/repos/o/r/commits/abc1234/check-runs"
	pullSeven    = "/repos/o/r/pulls/7"
)

func TestADeliveryThatSaysLittleOrLies(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		event, body string
		want        []string
	}{
		"check of another app":   {"check_run", `{"repository":{"full_name":"o/r"},"check_run":{"id":5,"name":"scan","head_sha":"abc1234","app":{"slug":"other"}}}`, []string{checksOfHead + "?per_page=100", "kept|pulls|o/r"}},
		"another app is done":    {"check_run", `{"action":"completed","repository":{"full_name":"o/r"},"check_run":{"id":5,"name":"scan","head_sha":"abc1234","app":{"slug":"other"}}}`, []string{checksOfHead + "?per_page=100", endsPrefix + checksOfHead + "?per_page=100", "kept|pulls|o/r"}},
		"check without a commit": {"check_run", `{"repository":{"full_name":"o/r"},"check_run":{"id":5,"name":"scan","app":{"slug":"other"}}}`, nil},
		"commit that is a path":  {"check_run", `{"repository":{"full_name":"o/r"},"check_run":{"id":5,"name":"scan","head_sha":"../../x?a=b","app":{"slug":"other"}}}`, nil},
		"check of the sampler":   {"check_run", `{"repository":{"full_name":"o/r"},"check_run":{"id":5,"name":"mitoshi sampler · test","head_sha":"abc1234","app":{"slug":"github-actions"}}}`, nil},
		"review":                 {"pull_request_review", `{"action":"submitted","repository":{"full_name":"O/R"},"pull_request":{"number":7,"title":"half"}}`, []string{"kept|pull-context|o/r#7"}},
		"push":                   {"push", `{"repository":{"full_name":"o/r"},"ref":"refs/heads/main"}`, []string{"kept|pull-contexts|o/r"}},
		"pull request of none":   {"pull_request", `{"action":"opened","repository":{"full_name":"o/r"}}`, nil},
		"pull request of zero":   {"pull_request", `{"action":"opened","repository":{"full_name":"o/r"},"pull_request":{"number":0}}`, nil},
		"pull request of minus":  {"pull_request", `{"action":"opened","repository":{"full_name":"o/r"},"pull_request":{"number":-4}}`, nil},
		"pull request as a list": {"pull_request", `{"action":"opened","repository":{"full_name":"o/r"},"pull_request":[1,2]}`, nil},
		"repository as a path":   {"pull_request", `{"action":"opened","repository":{"full_name":"../../user"},"pull_request":{"number":7,"state":"open","head":{"sha":"abc1234"}}}`, nil},
		"another event":          {"star", `{"action":"created","repository":{"full_name":"o/r"}}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newTellingGitHub(t).client(nil, newTestClock())
			c.Heard(hookOf(t, tc.event, tc.body))
			slices.Sort(tc.want)
			if got := c.drain(); !slices.Equal(got, tc.want) {
				t.Errorf("told %q\nwant %q", got, tc.want)
			}
		})
	}
}

func pullBody(title, sha string, updated time.Time) string {
	raw, _ := json.Marshal(map[string]any{
		"number": 7, "title": title, "state": "open", "updated_at": updated, "head": map[string]any{"ref": "feat", "sha": sha}, "base": map[string]any{"ref": "main"},
	})
	return string(raw)
}

func pullHook(t *testing.T, action, body string) Hook {
	t.Helper()
	return hookOf(t, "pull_request", `{"action":"`+action+`","repository":{"full_name":"o/r"},"pull_request":`+body+`}`)
}

func (c heldClient) pull(ctx context.Context, t *testing.T) string {
	t.Helper()
	var pr wirePR
	if err := c.GetJSON(ctx, pullSeven, &pr); err != nil {
		t.Fatal(err)
	}
	return pr.Title + " " + pr.Head.SHA
}

func TestAPullRequestEventIsOnThePageWithoutARequest(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(pullSeven, page{body: pullBody("old", "aaaaaaa", clock.now())})
	c := gh.client(&memCache{}, clock)
	if got := c.pull(WithStale(t.Context()), t); got != "old aaaaaaa" {
		t.Fatalf("first read = %q", got)
	}
	gh.take()
	clock.add(time.Minute)
	gh.set(pullSeven, page{body: pullBody("new", "bbbbbbb", clock.now())})
	c.Heard(pullHook(t, "synchronize", pullBody("new", "bbbbbbb", clock.now())))
	if got := c.drain(); !slices.Contains(got, pullSeven) {
		t.Fatalf("told %q, want %s among them", got, pullSeven)
	}
	for mode, ctx := range map[string]context.Context{"held": WithHeld(t.Context()), "stale": WithStale(t.Context())} {
		if got := c.pull(ctx, t); got != "new bbbbbbb" {
			t.Errorf("%s read after the event = %q", mode, got)
		}
	}
	if asked := gh.take(); len(asked) != 0 {
		t.Fatalf("the event cost requests: %v", asked)
	}
	if got := c.pull(t.Context(), t); got != "new bbbbbbb" {
		t.Fatalf("read that asks GitHub = %q", got)
	}
}

func TestALateEventChangesNothing(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(pullSeven, page{body: pullBody("newest", "ccccccc", clock.now())})
	c := gh.client(nil, clock)
	c.pull(WithStale(t.Context()), t)
	gh.take()
	c.Heard(pullHook(t, "edited", pullBody("older", "bbbbbbb", clock.now().Add(-time.Minute))))
	if got := c.drain(); len(got) != 0 {
		t.Errorf("a late event told %q", got)
	}
	if got := c.pull(WithHeld(t.Context()), t); got != "newest ccccccc" {
		t.Errorf("read after a late event = %q", got)
	}
	if asked := gh.take(); len(asked) != 0 {
		t.Errorf("a late event cost requests: %v", asked)
	}
}

func TestWhatNobodyHoldsIsNotStoredByAnEvent(t *testing.T) {
	t.Parallel()
	gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
	gh.set(pullSeven, page{body: pullBody("asked", "aaaaaaa", clock.now())})
	c := gh.client(cache, clock)
	c.Heard(pullHook(t, "opened", pullBody("told", "bbbbbbb", clock.now())))
	if _, held := c.lookup(t.Context(), gh.URL+pullSeven); held {
		t.Error("the event of a pull request nobody read was stored")
	}
	if got := c.pull(WithHeld(t.Context()), t); got != "asked aaaaaaa" {
		t.Errorf("first read after the event = %q", got)
	}
}

func TestAnEventAsksAgainForItsPiecesOnly(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"one"}`})
	gh.set(checksOfHead, page{body: `{"v":"one"}`})
	c := gh.client(nil, clock)
	read := func() {
		c.text(WithHeld(t.Context()), branches)
		c.text(WithHeld(t.Context()), checksOfHead+"?per_page=100")
	}
	read()
	clock.add(time.Second)
	gh.take()
	read()
	if asked := gh.take(); len(asked) != 0 {
		t.Fatalf("held answers were asked for: %v", asked)
	}
	c.Heard(hookOf(t, "check_run", `{"repository":{"full_name":"O/r"},"check_run":{"id":5,"name":"scan","head_sha":"ABC1234","app":{"slug":"other"}}}`))
	clock.add(time.Second)
	read()
	read()
	if asked := gh.take(); !slices.Equal(asked, []string{checksOfHead}) {
		t.Fatalf("asked %v, want the checks of the commit once", asked)
	}
}

func TestAFollowingPageIsOutdatedWithTheFirst(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(checksOfHead, page{body: `{"v":"one"}`})
	c := gh.client(nil, clock)
	first, err := c.resolve(checksOfHead + "?per_page=100")
	if err != nil {
		t.Fatal(err)
	}
	second := checksOfHead + "?per_page=100&page=2"
	read := func() {
		ctx := context.WithValue(WithHeld(t.Context()), groupKey{}, first)
		c.text(ctx, second)
	}
	read()
	gh.take()
	clock.add(time.Second)
	read()
	c.heardChecks("o/r", "abc1234", false)
	clock.add(time.Second)
	read()
	if asked := gh.take(); len(asked) != 1 {
		t.Fatalf("asked %v, want the second page once, after the event", asked)
	}
}

func TestTheArtifactsOfARunAreListedAgainWhenOneOfItsJobsEnded(t *testing.T) {
	t.Parallel()
	const list = "/repos/o/r/actions/runs/100/artifacts"
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(list, page{body: `{"total_count":2,"artifacts":[{"id":1,"name":"one"}]}`})
	c := gh.client(nil, clock)
	src := &DiagSource{c: c.Client, now: clock.now}
	read := func() (asked int) {
		t.Helper()
		if _, _, err := src.listArtifacts(WithHeld(t.Context()), "/repos/o/r", 100); err != nil {
			t.Fatal(err)
		}
		if _, _, err := src.RunArtifacts(WithHeld(t.Context()), "o/r", 100); err != nil {
			t.Fatal(err)
		}
		clock.add(time.Second)
		return len(gh.take())
	}
	if first, again := read(), read(); first != 2 || again != 0 {
		t.Fatalf("both pages asked for %d times, then %d, want 2 and 0", first, again)
	}
	job := model.Job{ID: 11, Status: model.StatusInProgress}
	c.Heard(Hook{Event: "workflow_job", Repo: "o/r", Ref: model.RunRef{ID: 100, Attempt: 1}, Job: &job})
	if asked := read(); asked != 0 {
		t.Errorf("a job that started cost %d requests", asked)
	}
	job.Status = model.StatusCompleted
	c.Heard(Hook{Event: "workflow_job", Repo: "o/r", Ref: model.RunRef{ID: 100, Attempt: 1}, Job: &job})
	if ended, again := read(), read(); ended != 2 || again != 0 {
		t.Errorf("after the job ended both pages were asked for %d times, then %d, want 2 and 0", ended, again)
	}
}

func TestAnAnswerThatAnEventOvertookIsAskedForAgain(t *testing.T) {
	t.Parallel()
	for name, mode := range map[string]func(context.Context) context.Context{"a page that waits": WithHeld, "a check behind an answer": WithStale} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gh, clock := newTellingGitHub(t), newTestClock()
			path := checksOfHead + "?per_page=100"
			gh.set(checksOfHead, page{body: `{"v":"one"}`})
			c := gh.client(nil, clock)
			if name == "a check behind an answer" {
				c.text(mode(t.Context()), path)
				clock.add(time.Hour)
			}
			gh.hold()
			done := make(chan string)
			go func() { done <- c.text(mode(t.Context()), path) }()
			gh.serving(t, 1)
			clock.add(time.Second)
			c.heardChecks("o/r", "abc1234", false)
			c.drain()
			gh.release()
			<-done
			for got := (told{}); got.found != trail.Changed || got.piece != path; {
				got = c.next(t)
			}
			gh.take()
			gh.set(checksOfHead, page{body: `{"v":"two"}`})
			clock.add(time.Second)
			if got := c.text(WithHeld(t.Context()), path); got != "two" {
				t.Fatalf("read after the overtaken answer = %q", got)
			}
			if asked := gh.take(); len(asked) != 1 {
				t.Fatalf("asked %v, want once", asked)
			}
		})
	}
}

func TestManyEventsAreToldOnceInTheGap(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := NewClient("tok", "http://github.invalid")
		var at []time.Duration
		began := time.Now()
		c.OnChecked(func(_ context.Context, _, piece string, _ trail.Outcome) {
			if piece == "kept|pulls|o/r" {
				at = append(at, time.Since(began))
			}
		})
		done := model.Job{ID: 1, Status: model.StatusCompleted}
		for range 200 {
			c.Heard(Hook{Event: "workflow_job", Repo: "o/r", Job: &done})
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if want := []time.Duration{0, renewGap, 2 * renewGap}; !slices.Equal(at, want) {
			t.Fatalf("told at %v, want at %v", at, want)
		}
		if len(c.behind.renewed) != 0 {
			t.Fatalf("%d pieces are still waited for", len(c.behind.renewed))
		}
	})
}

func TestMarksOfEventsStayFew(t *testing.T) {
	t.Parallel()
	var b behind
	now := clockStart()
	for i := range 3 * maxMarks {
		b.mark("piece "+strconv.Itoa(i), now)
	}
	if len(b.pieces) > maxMarks {
		t.Fatalf("%d marks are kept, at most %d allowed", len(b.pieces), maxMarks)
	}
	b.mark("Piece", now)
	if !b.marked("piece", now.Add(-time.Second)) || b.marked("piece", now) || b.marked("other", time.Time{}) {
		t.Fatal("a mark is not found, or found for an answer that began with it")
	}
}
