package memo

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestAnswerAsksOnceAndGoesOnWithoutItsCaller(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a, asked := NewAnswer[int](time.Minute, time.Hour, time.Now), 0
		slow := func(context.Context) (int, error) { asked++; time.Sleep(time.Second); return 7, nil }
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()
		if _, err := a.Get(ctx, "k", slow); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("a caller that gives up got %v", err)
		}
		if v, err := a.Get(t.Context(), "k", slow); v != 7 || err != nil || asked != 1 {
			t.Errorf("second caller: %d, %v after %d questions, want 7 after 1", v, err, asked)
		}
		time.Sleep(2 * time.Minute)
		if _, _ = a.Get(t.Context(), "k", slow); asked != 2 {
			t.Errorf("an old value was kept: %d questions", asked)
		}
	})
}

func TestAnswerDoesNotKeepAnError(t *testing.T) {
	t.Parallel()
	a, n := NewAnswer[int](time.Minute, time.Hour, time.Now), 0
	ask := func(context.Context) (int, error) {
		if n++; n == 1 {
			return 0, errors.New("down")
		}
		return n, nil
	}
	if _, err := a.Get(t.Context(), "k", ask); err == nil {
		t.Fatal("the error of the question got lost")
	}
	if v, err := a.Get(t.Context(), "k", ask); v != 2 || err != nil {
		t.Errorf("after an error: %d, %v", v, err)
	}
}

func TestWeightedKeepsTheNewestWithinItsBudget(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	w := NewWeighted(10, 3, func(v int) int { return v }, func() time.Time { return now })
	kept := func() (out []string) {
		for _, k := range []string{"a", "b", "c", "d", "big"} {
			if _, ok := w.Get(k); ok {
				out = append(out, k)
			}
		}
		return out
	}
	for _, step := range []struct {
		key  string
		v    int
		want []string
	}{
		{"a", 4, []string{"a"}},
		{"b", 4, []string{"a", "b"}},
		{"c", 4, []string{"b", "c"}},
		{"b", 1, []string{"b", "c"}},
		{"d", 1, []string{"b", "c", "d"}},
		{"a", 1, []string{"a", "b", "d"}},
		{"big", 99, []string{"big"}},
	} {
		w.Put(step.key, step.v, time.Minute)
		if got := kept(); !slices.Equal(got, step.want) {
			t.Errorf("after %s: kept %v, want %v", step.key, got, step.want)
		}
	}
	now = now.Add(time.Minute)
	if got := kept(); got != nil {
		t.Errorf("kept %v past their time", got)
	}
}
