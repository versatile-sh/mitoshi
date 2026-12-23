package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func reads(t *testing.T, c *Client) map[string]func(ctx context.Context) (any, error) {
	t.Helper()
	prs := NewPRSource(c).(*prSource)
	prs.now, prs.window = c.now, 0
	runs := &source{c: c, now: c.now}
	status := c.StatusFunc("test", 30*time.Second)
	return map[string]func(ctx context.Context) (any, error){
		"list of pull requests": func(ctx context.Context) (any, error) { return prs.PullRequests(ctx, "o/r", "open", 20) },
		"later page": func(ctx context.Context) (any, error) {
			return prs.PullRequestsPage(ctx, "o/r", "closed", 20, "cursor")
		},
		"open pull requests":   func(ctx context.Context) (any, error) { return prs.OpenPRCount(ctx, "o/r") },
		"counts":               func(ctx context.Context) (any, error) { return prs.PRCounts(ctx, "o/r") },
		"pull request context": func(ctx context.Context) (any, error) { return prs.PullRequestContext(ctx, "o/r", 7) },
		"required checks":      func(ctx context.Context) (any, error) { return prs.required(ctx, "o/r", "main"), nil },
		"runs of a day": func(ctx context.Context) (any, error) {
			return runs.CountRuns(ctx, "o/r", c.now().Add(-24*time.Hour).Truncate(countGap))
		},
		"connection": func(ctx context.Context) (any, error) { return status(ctx), nil },
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func gathered(t *testing.T, gh *tellingGitHub) {
	t.Helper()
	list := pageReply(t, 7, false, "")
	gh.set("/graphql", page{body: strings.Replace(list, `"data":{`, `"data":{"repository":{"pullRequests":{"totalCount":4},"open":{"totalCount":4},"closed":{"totalCount":9},"all":{"totalCount":13},"pullRequest":{"body":"why","state":"OPEN"}},`, 1)})
	gh.set("/repos/o/r/branches/main/protection/required_status_checks", page{body: `{"contexts":["build"]}`})
	gh.set("/repos/o/r/actions/runs", page{body: `{"total_count":5}`})
	gh.set("/rate_limit", page{body: `{"resources":{"core":{"limit":5000,"remaining":4000,"reset":1}}}`})
}

func TestWhatIsGatheredFromSeveralQuestionsIsAnsweredAtOnceAfterARestart(t *testing.T) {
	t.Parallel()
	for name := range reads(t, NewClient("tok", "")) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
			gathered(t, gh)
			first, err := reads(t, gh.client(cache, clock).Client)[name](WithStale(t.Context()))
			if err != nil {
				t.Fatal(err)
			}
			if asked := gh.take(); len(asked) == 0 {
				t.Fatal("the first read did not ask GitHub")
			}
			clock.add(3 * time.Hour)
			gh.hold()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			again, err := reads(t, gh.client(cache, clock).Client)[name](WithStale(ctx))
			if err != nil || asJSON(t, again) != asJSON(t, first) {
				t.Fatalf("read after a restart = %s, %v; want %s", asJSON(t, again), err, asJSON(t, first))
			}
			gh.serving(t, 1)
		})
	}
}

func TestWhatIsCutOffIsReadAgainAtTheNextQuestion(t *testing.T) {
	t.Parallel()
	for name := range reads(t, NewClient("tok", "")) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gh, clock := newTellingGitHub(t), newTestClock()
			gathered(t, gh)
			whole, err := reads(t, gh.client(&memCache{}, clock).Client)[name](WithStale(t.Context()))
			if err != nil {
				t.Fatal(err)
			}
			read := reads(t, gh.client(&memCache{}, clock).Client)[name]
			gh.hold()
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
			defer cancel()
			if cut, err := read(WithStale(ctx)); err == nil && asJSON(t, cut) == asJSON(t, whole) {
				t.Fatalf("a read that was cut off gave %s", asJSON(t, cut))
			}
			gh.release()
			if again, err := read(WithStale(t.Context())); err != nil || asJSON(t, again) != asJSON(t, whole) {
				t.Errorf("the next question got %s, %v; want %s", asJSON(t, again), err, asJSON(t, whole))
			}
		})
	}
}

func TestAnAnswerMadeWhileItsTimeRanOutIsNotKept(t *testing.T) {
	t.Parallel()
	c := newTellingGitHub(t).client(&memCache{}, newTestClock()).Client
	asked := 0
	read := func(ctx context.Context) (int, error) {
		return keep(ctx, c, kept[int]{key: "parts", repo: "o/r", every: time.Hour, ask: func(ctx context.Context) (int, error) {
			asked++
			if asked == 1 {
				<-ctx.Done()
			}
			return asked, nil
		}})
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if got, err := read(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("an answer that was cut off is %d, %v", got, err)
	}
	for range 2 {
		if got, err := read(WithStale(t.Context())); err != nil || got != 2 {
			t.Fatalf("the next question got %d, %v; want the whole answer", got, err)
		}
	}
}

func TestTheContextOfAClosedPullRequestIsReadOnceAnHourUntilItIsOpenedAgain(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gathered(t, gh)
	pull := func(state string, closed *time.Time) {
		pr := map[string]any{"number": 7, "state": state, "closed_at": closed, "head": map[string]any{"sha": "abc"}, "base": map[string]any{"ref": "main"}}
		gh.set("/repos/o/r/pulls/7", page{body: asJSON(t, pr)})
	}
	c := gh.client(nil, clock)
	prs := NewPRSource(c.Client).(*prSource)
	prs.now = clock.now
	asks := func() (n int) {
		if _, err := prs.pullRequest(WithAsk(t.Context()), "o/r", 7); err != nil {
			t.Fatal(err)
		}
		gh.take()
		if _, err := prs.PullRequestContext(Waiting(t.Context()), "o/r", 7); err != nil {
			t.Fatal(err)
		}
		for _, path := range gh.take() {
			if path == "/graphql" {
				n++
			}
		}
		return n
	}
	step := func(what string, after time.Duration, want int) {
		t.Helper()
		clock.add(after)
		if got := asks(); got != want {
			t.Errorf("%s: GitHub was asked %d times, want %d", what, got, want)
		}
	}
	pull("open", nil)
	step("first read", 0, 1)
	step("open, two minutes later", 2*time.Minute, 1)
	closed := clock.now().Add(time.Second)
	pull("closed", &closed)
	step("closed after the last read", 2*time.Minute, 1)
	step("closed, half an hour later", 30*time.Minute, 0)
	step("closed, more than an hour later", 31*time.Minute, 1)
	pull("open", nil)
	step("opened again", 2*time.Minute, 1)
}

func TestTheCommitsOfAClosedPullRequestAreCheckedOnceAnHourUntilItIsOpenedAgain(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	const runs = "/repos/o/r/actions/runs"
	set := func(state string, closed *time.Time, status string) {
		pr := map[string]any{"number": 7, "state": state, "closed_at": closed, "head": map[string]any{"ref": "feat", "sha": "abc", "repo": map[string]any{"full_name": "o/r"}}}
		gh.set("/repos/o/r/pulls/7", page{body: asJSON(t, pr)})
		run := map[string]any{"id": 1, "status": status, "head_sha": "abc", "head_repository": map[string]any{"full_name": "o/r"}, "head_commit": map[string]any{"message": "one"}}
		gh.set(runs, page{body: asJSON(t, map[string]any{"total_count": 1, "workflow_runs": []any{run}})})
	}
	c := gh.client(nil, clock)
	prs := NewPRSource(c.Client).(*prSource)
	open := func() (checked bool) {
		b, err := prs.PullRequestBranch(WithStale(t.Context()), "o/r", 7)
		if err != nil || len(b.Runs) != 1 || b.Subjects["abc"] != "one" {
			t.Fatalf("branch = %+v, %v", b, err)
		}
		for c.pending() {
			c.next(t)
		}
		for _, path := range gh.take() {
			checked = checked || path == runs
		}
		return checked
	}
	step := func(what string, after time.Duration, want bool) {
		t.Helper()
		clock.add(after)
		if got := open(); got != want {
			t.Errorf("%s: asked for the runs of the branch: %v, want %v", what, got, want)
		}
	}
	set("open", nil, "completed")
	step("first read", 0, true)
	step("open, a minute later", time.Minute, true)
	closed := clock.now().Add(time.Second)
	set("closed", &closed, "in_progress")
	step("closed meanwhile, which the page does not know yet", time.Minute, true)
	step("closed, with a run that goes on", time.Minute, true)
	set("closed", &closed, "completed")
	step("closed, the run ends", time.Minute, true)
	step("closed, all runs ended", 10*time.Minute, false)
	step("closed, more than an hour later", 51*time.Minute, true)
	set("open", nil, "completed")
	step("opened again, which the page does not know yet", time.Minute, false)
	step("opened again", time.Minute, true)
}

func TestWhatCameBeforeARunIsCheckedOnceAnHourOnceTheRunHasEnded(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	const sha = "0123456789abcdef0123456789abcdef01234567"
	const runs, pulls = "/repos/o/r/actions/workflows/ci.yml/runs", "/repos/o/r/commits/" + sha + "/pulls"
	gh.set(runs, page{body: `{"total_count":0,"workflow_runs":[]}`})
	gh.set(pulls, page{body: `[]`})
	gh.set("/repos/o/r/actions/runs/9/attempts/1", page{body: `{"id":9,"run_attempt":1}`})
	c := gh.client(nil, clock)
	d := &DiagSource{Source: &source{c: c.Client, now: clock.now}, c: c.Client, now: clock.now}
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 9, Attempt: 1}, WorkflowPath: ".github/workflows/ci.yml", Event: "push", Branch: "main", SHA: sha, CreatedAt: clock.now()}
	step := func(what string, after time.Duration, want ...string) {
		t.Helper()
		clock.add(after)
		if _, err := d.History(WithStale(t.Context()), run, 5); err != nil {
			t.Fatal(err)
		}
		if _, err := d.RunsBefore(WithStale(t.Context()), run, "main"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := d.PullOfRun(WithStale(t.Context()), run); err != nil {
			t.Fatal(err)
		}
		for c.pending() {
			c.next(t)
		}
		var got []string
		for _, path := range gh.take() {
			if path == runs || path == pulls {
				got = append(got, path)
			}
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("%s: asked %v, want %v", what, got, want)
		}
	}
	step("first read", 0, runs, runs, pulls)
	step("a minute later, the run goes on", time.Minute, runs, runs, pulls)
	ended := clock.now().Add(time.Second)
	run.Status, run.CompletedAt = model.StatusCompleted, &ended
	step("the run has ended", time.Minute, runs, runs, pulls)
	step("ten minutes later", 10*time.Minute)
	step("more than an hour later", 51*time.Minute, runs, runs, pulls)
}

func TestTheRunCountOfADayStaysWhileItsStartMoves(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gathered(t, gh)
	runs := &source{c: gh.client(nil, clock).Client, now: clock.now}
	count := func(ctx context.Context, span time.Duration) model.RunCount {
		n, err := runs.CountRuns(ctx, "o/r", clock.now().Add(-span).Truncate(countGap))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	want := model.RunCount{Total: 5, Failed: 10}
	if got := count(WithStale(t.Context()), 24*time.Hour); got != want {
		t.Fatalf("count = %+v, want %+v", got, want)
	}
	gh.take()
	for range 4 {
		clock.add(time.Minute)
		if got := count(WithStale(t.Context()), 24*time.Hour); got != want {
			t.Fatalf("count = %+v, want %+v", got, want)
		}
	}
	if asked := gh.take(); len(asked) != 0 {
		t.Fatalf("GitHub was asked %v within five minutes", asked)
	}
	count(WithStale(t.Context()), 7*24*time.Hour)
	if asked := gh.take(); len(asked) != 3 {
		t.Fatalf("another span asked %v, want its own three questions", asked)
	}
}

func TestAConnectionThatFailedIsAskedForAgainBeforeAPageIsAnswered(t *testing.T) {
	t.Parallel()
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set("/rate_limit", page{status: http.StatusUnauthorized})
	status := gh.client(nil, clock).StatusFunc("test", 30*time.Second)
	if st := status(WithStale(t.Context())); st.Connected || st.Problem != "bad_credentials" {
		t.Fatalf("status = %+v", st)
	}
	gathered(t, gh)
	if st := status(WithStale(t.Context())); st.Connected {
		t.Fatalf("status within the time = %+v, want the one that is held", st)
	}
	clock.add(time.Minute)
	if st := status(WithStale(t.Context())); !st.Connected || st.Rate == nil || st.Rate.Remaining != 4000 {
		t.Fatalf("status = %+v, want the new connection", st)
	}
}

func TestALogThatIsGoneIsRememberedOnceItCannotArriveAnyMore(t *testing.T) {
	t.Parallel()
	const log = "/repos/o/r/actions/jobs/9/logs"
	gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
	gh.set(log, page{status: http.StatusNotFound})
	end := clock.now()
	read := func(c heldClient, mode func(context.Context) context.Context) error {
		_, err := NewDiagSource(NewSource(c.Client), c.Client, nil).JobLog(ended(mode(t.Context()), end), "o/r", 9, true)
		return err
	}
	c := gh.client(cache, clock)
	for _, step := range []struct {
		name  string
		after time.Duration
		mode  func(context.Context) context.Context
		asks  int
	}{
		{"just ended", 0, WithStale, 1},
		{"may still arrive", logSettle - time.Second, WithStale, 1},
		{"cannot arrive any more", time.Second, WithStale, 1},
		{"remembered", time.Minute, WithStale, 0},
		{"remembered for a poller", time.Minute, Waiting, 0},
		{"a person refreshes", 0, WithAsk, 1},
		{"remembered again", time.Minute, WithStale, 0},
		{"an hour later", missingFor, WithStale, 1},
	} {
		clock.add(step.after)
		if err := read(c, step.mode); !errors.Is(err, model.ErrLogGone) {
			t.Fatalf("%s: err = %v", step.name, err)
		}
		if got := gh.take(); len(got) != step.asks {
			t.Fatalf("%s: asked %v, want %d requests", step.name, got, step.asks)
		}
	}
	if err := read(gh.client(cache, clock), WithStale); !errors.Is(err, model.ErrLogGone) || len(gh.take()) != 0 {
		t.Fatalf("after a restart: err = %v, want the remembered one", err)
	}

	gh.set(log, page{status: http.StatusForbidden})
	end = clock.now()
	other := gh.client(nil, clock)
	for _, asks := range []int{1, 0} {
		var api *APIError
		if err := read(other, WithStale); !errors.As(err, &api) || api.Status != http.StatusForbidden || len(gh.take()) != asks {
			t.Fatalf("no permission: err = %v, want 403 and %d requests", err, asks)
		}
	}
}

func TestAClientTakesOverWhatTheOneBeforeItHeldButNoRefusal(t *testing.T) {
	t.Parallel()
	const secret = "/repos/o/secret"
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"one"}`})
	gh.set(secret, page{status: http.StatusNotFound})
	old := gh.client(nil, clock)
	old.text(t.Context(), branches)
	old.text(t.Context(), secret)
	gh.take()
	clock.add(time.Minute)

	fresh := gh.client(nil, clock)
	fresh.Inherit(old.Client)
	gh.hold()
	if got := fresh.text(WithStale(t.Context()), branches); got != "one" {
		t.Fatalf("read = %s, want what the client before held", got)
	}
	gh.set(secret, page{body: `{"v":"seen"}`})
	gh.release()
	if got := fresh.text(WithStale(t.Context()), secret); got != "seen" {
		t.Fatalf("read = %s, want the answer to the new credential", got)
	}
}
