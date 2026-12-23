package github

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"
)

func halfAMinuteWhenBusy(held []byte) time.Duration {
	if bytes.Contains(held, []byte("busy")) {
		return 30 * time.Second
	}
	return 2 * time.Minute
}

func TestALookAsksAgainOnlyForWhatIsOldEnough(t *testing.T) {
	t.Parallel()
	const secret = "/repos/o/secret"
	gh, clock := newTellingGitHub(t), newTestClock()
	gh.set(branches, page{body: `{"v":"quiet"}`})
	gh.set(secret, page{status: http.StatusForbidden})
	c := gh.client(&memCache{}, clock)
	renewing := func(ctx context.Context) context.Context { return RenewAfter(ctx, halfAMinuteWhenBusy) }
	c.text(t.Context(), branches)
	c.text(t.Context(), secret)
	gh.take()

	for _, step := range []struct {
		name  string
		after time.Duration
		ctx   context.Context
		now   string
		asks  int
	}{
		{"a look that marks nothing", 3 * time.Hour, WithLook(t.Context()), "quiet", 0},
		{"every other read ignores the age", 0, renewing(WithHeld(t.Context())), "quiet", 0},
		{"old enough", 0, renewing(WithLook(t.Context())), "quiet", 1},
		{"just asked", 119 * time.Second, renewing(WithLook(t.Context())), "quiet", 0},
		{"two minutes later", time.Second, renewing(WithLook(t.Context())), "busy", 1},
		{"busy, asked a while ago", 29 * time.Second, renewing(WithLook(t.Context())), "busy", 0},
		{"busy, half a minute later", time.Second, renewing(WithLook(t.Context())), "busy", 1},
	} {
		clock.add(step.after)
		gh.set(branches, page{body: `{"v":"` + step.now + `"}`})
		if got := c.text(step.ctx, branches); got != step.now {
			t.Errorf("%s: read %q, want %q", step.name, got, step.now)
		}
		if got := gh.take(); len(got) != step.asks {
			t.Fatalf("%s: asked %v, want %d requests", step.name, got, step.asks)
		}
	}
	if c.text(renewing(WithLook(t.Context())), secret); len(gh.take()) != 0 {
		t.Error("a look asked again for what GitHub refused")
	}
	c.Outdated("o/r")
	clock.add(time.Second)
	if c.text(WithLook(t.Context()), branches); len(gh.take()) != 1 {
		t.Error("a look answered with what an event had outdated")
	}
	if !HeldOnly(WithLook(t.Context())) || !HeldFirst(WithLook(t.Context())) || HeldOnly(WithStale(t.Context())) || HeldFirst(Waiting(WithLook(t.Context()))) {
		t.Error("the modes of a read are told wrongly")
	}
}

func TestTheAnnotationsReadWhileAJobRanAreAskedForOnceItEnded(t *testing.T) {
	t.Parallel()
	const notes = "/repos/o/r/check-runs/9/annotations"
	for name, mode := range map[string]func(context.Context) context.Context{"held": WithHeld, "look": WithLook} {
		gh, clock := newTellingGitHub(t), newTestClock()
		gh.set(notes, page{body: `[]`})
		c := gh.client(&memCache{}, clock)
		d := NewDiagSource(NewSource(c.Client), c.Client, nil)
		read := func(ctx context.Context) int {
			t.Helper()
			got, err := d.Annotations(ctx, "o/r", 9)
			if err != nil {
				t.Fatal(err)
			}
			return len(got)
		}
		read(mode(t.Context()))
		clock.add(time.Minute)
		read(mode(t.Context()))
		if got := gh.take(); len(got) != 1 {
			t.Fatalf("%s: a job that goes on: asked %v, want once", name, got)
		}
		end := clock.now()
		gh.set(notes, page{body: `[{"path":"a.go","annotation_level":"failure","message":"want 1 got 2"}]`})
		clock.add(time.Second)
		if got := read(ended(mode(t.Context()), end)); got != 1 || len(gh.take()) != 1 {
			t.Errorf("%s: a job that ended has %d annotations, want the new one", name, got)
		}
		clock.add(time.Minute)
		if got := read(ended(mode(t.Context()), end)); got != 1 || len(gh.take()) != 0 {
			t.Errorf("%s: what was read after the end was asked for again", name)
		}
	}
}
