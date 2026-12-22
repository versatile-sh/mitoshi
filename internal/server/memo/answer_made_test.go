package memo

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func TestAnAnswerIsAskedForAgainOnceSomethingItWasMadeFromChanged(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	a, board := NewAnswer[int](time.Hour, time.Minute, clock), trail.New(clock)
	src := &madeOf{piece: "base runs", at: now.Add(-time.Hour)}
	get := func(ctx context.Context) int {
		ctx, open := board.Open(ctx, "", "run/interface")
		defer open.Close()
		v, err := a.Get(ctx, "k", src.read)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if first, again := get(t.Context()), get(t.Context()); first != 1 || again != 1 {
		t.Fatalf("answers = %d, %d", first, again)
	}
	sub := board.Subscribe("")
	defer sub.Close()
	board.Checked(t.Context(), "o/r", "base runs", trail.Changed)
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v", got)
	}
	if v := get(github.WithHeld(t.Context())); v != 2 {
		t.Errorf("after the change = %d, want a new answer", v)
	}
	if held, asked := get(t.Context()), get(github.WithAsk(t.Context())); held != 2 || asked != 3 {
		t.Errorf("held %d, asked by a person %d", held, asked)
	}
}

func TestEveryCallerThatWaitedForAnAnswerHearsOfItsChanges(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a, board, asked := NewAnswer[int](0, time.Hour, time.Now), trail.New(time.Now), 0
		slow := func(ctx context.Context) (int, error) {
			asked++
			time.Sleep(time.Second)
			trail.Used(ctx, "base runs", time.Now())
			return 7, nil
		}
		for _, path := range []string{"run/interface", "run/a11y"} {
			go func() {
				ctx, open := board.Open(t.Context(), "", path)
				defer open.Close()
				if v, err := a.Get(ctx, "k", slow); v != 7 || err != nil {
					t.Errorf("%s = %d, %v", path, v, err)
				}
			}()
		}
		time.Sleep(2 * time.Second)
		sub := board.Subscribe("")
		defer sub.Close()
		board.Checked(t.Context(), "o/r", "base runs", trail.Changed)
		if got := sub.Take(); asked != 1 || len(got) != 2 || !got[0].Changed || !got[1].Changed {
			t.Errorf("%d questions, told %+v", asked, got)
		}
	})
}
