package github

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func readAhead(t *testing.T) context.Context {
	t.Helper()
	ctx, end := ahead.Bind(WithHeld(t.Context()))
	t.Cleanup(end)
	return ctx
}

func (c heldClient) undisturbed(t *testing.T, gh *tellingGitHub, what string) {
	t.Helper()
	if asked := gh.take(); len(asked) != 0 || c.pending() || len(c.told) != 0 {
		t.Errorf("%s: GitHub was asked for %v, a check waits: %v, %d were told", what, asked, c.pending(), len(c.told))
	}
}

func TestAReadAheadIsAnsweredByWhatIsHeldOrEnds(t *testing.T) {
	t.Parallel()
	gh, clock, cache := newTellingGitHub(t), newTestClock(), &memCache{}
	gathered(t, gh)
	gh.set(branches, page{body: `{"v":"one"}`})
	every := func(c heldClient) map[string]func(ctx context.Context) (any, error) {
		all := reads(t, c.Client)
		all["one answer"] = func(ctx context.Context) (any, error) {
			var out struct{ V string }
			err := c.GetJSON(ctx, branches, &out)
			return out, err
		}
		return all
	}
	c := gh.client(cache, clock)
	for name, read := range every(c) {
		ctx := readAhead(t)
		if _, err := read(ctx); err != nil && !errors.Is(err, ahead.ErrNotHeld) || !ahead.Missed(ctx) {
			t.Errorf("%s: with nothing held it is missed: %v, with %v", name, ahead.Missed(ctx), err)
		}
	}
	c.undisturbed(t, gh, "with nothing held")
	if len(cache.m) != 0 {
		t.Errorf("reading ahead kept %d answers", len(cache.m))
	}

	first := map[string]string{}
	for name, read := range every(c) {
		v, err := read(WithStale(t.Context()))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		first[name] = asJSON(t, v)
	}
	gh.take()
	clock.add(3 * time.Hour)
	c = gh.client(cache, clock)
	for name, read := range every(c) {
		ctx := readAhead(t)
		if v, err := read(ctx); err != nil || ahead.Missed(ctx) || asJSON(t, v) != first[name] {
			t.Errorf("%s: read ahead after a restart = %s, %v, missed %v; want %s", name, asJSON(t, v), err, ahead.Missed(ctx), first[name])
		}
	}
	c.undisturbed(t, gh, "with everything held")

	c.Outdated("o/r")
	for name, read := range every(c) {
		if ctx := readAhead(t); name != "connection" {
			if _, err := read(ctx); err != nil && !errors.Is(err, ahead.ErrNotHeld) || !ahead.Missed(ctx) {
				t.Errorf("%s: after an event said that it changed it is missed: %v, with %v", name, ahead.Missed(ctx), err)
			}
		}
	}
	c.undisturbed(t, gh, "after an event")
}

func TestAReadAheadLeavesTheQuestionOfAnotherReaderAlone(t *testing.T) {
	t.Parallel()
	gh := newTellingGitHub(t)
	gh.set(branches, page{body: `{"v":"one"}`})
	c := gh.client(nil, newTestClock())
	gh.hold()
	got := make(chan string)
	go func() { got <- c.text(WithStale(t.Context()), branches) }()
	gh.serving(t, 1)
	ctx := readAhead(t)
	if text := c.text(ctx, branches); text != ahead.ErrNotHeld.Error() || !ahead.Missed(ctx) {
		t.Errorf("while another reader waits, reading ahead gives %q", text)
	}
	gh.release()
	if text := <-got; text != "one" {
		t.Errorf("the other reader got %q", text)
	}
	if asked := gh.take(); len(asked) != 1 {
		t.Errorf("GitHub was asked %v", asked)
	}
}

func TestAReadAheadDownloadsNoLogAndNoArchive(t *testing.T) {
	t.Parallel()
	run := finishedRun("build", "lint")
	a := newArchivedLogs(t, run, map[string]string{"0_build.txt": wholeLogOf("build"), "1_lint.txt": wholeLogOf("lint")})
	read := func() (string, error) {
		ctx := model.WithLogsWanted(ended(readAhead(t), jobsEnded), model.LogsWanted{Run: run, Jobs: []int64{1, 2}})
		l, err := a.d.JobLog(ctx, "o/r", 1, true)
		return l.Text, err
	}
	if text, err := read(); text != "" || !errors.Is(err, ahead.ErrNotHeld) {
		t.Errorf("a log that nobody read = %q, %v", text, err)
	}
	if asked := a.take(); len(asked) != 0 {
		t.Errorf("reading ahead asked for %v", asked)
	}
	a.read(t.Context(), run, 1, 2)
	a.take()
	a.restart()
	if text, err := read(); err != nil || !strings.Contains(text, "said by build") {
		t.Errorf("a log that is held = %q, %v", text, err)
	}
	if asked := a.take(); len(asked) != 0 {
		t.Errorf("reading ahead asked for %v", asked)
	}
}

func TestAReadAheadWaitsForNoTurn(t *testing.T) {
	t.Parallel()
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	ctx := readAhead(t)
	if err := (&turn{slots: slots}).take(ctx); !errors.Is(err, ahead.ErrNotHeld) || !ahead.Missed(ctx) {
		t.Errorf("while all turns are taken: %v", err)
	}
	<-slots
	ctx = readAhead(t)
	if err := (&turn{slots: slots}).take(ctx); err != nil || ahead.Missed(ctx) || len(slots) != 1 {
		t.Errorf("with a turn free: %v, %d taken", err, len(slots))
	}
}
