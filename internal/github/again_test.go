package github

import (
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestOnlyTheJobsThatRanInAnAttemptAreItsOwn(t *testing.T) {
	t.Parallel()
	src := NewSource(NewClient("t", githubtest.Again(t).URL))
	for attempt, c := range map[int]struct {
		ran     int
		seconds float64
	}{1: {26, 846}, 2: {2, 41}} {
		run, err := src.GetRun(t.Context(), githubtest.AgainRepo, githubtest.AgainID, attempt)
		if err != nil {
			t.Fatal(err)
		}
		ran, seconds := run.Ran(), 0.0
		for _, j := range ran {
			seconds += model.Span(j.StartedAt, j.CompletedAt, time.Time{})
		}
		if len(run.Jobs) != 26 || len(ran) != c.ran || seconds != c.seconds {
			t.Errorf("attempt %d: %d of %d jobs ran for %v s, want %d for %v s", attempt, len(ran), len(run.Jobs), seconds, c.ran, c.seconds)
		}
		if attempt == 2 && (ran[0].Name != "rerun-shard (1)" || ran[1].Name != "rerun-check") {
			t.Errorf("attempt 2 ran %q and %q", ran[0].Name, ran[1].Name)
		}
	}
}

func TestAJobThatRanInTwoAttemptsCountsTwiceAndEveryOtherOnce(t *testing.T) {
	t.Parallel()
	src := NewSource(NewClient("t", githubtest.Again(t).URL))
	run, err := src.GetRun(t.Context(), githubtest.AgainRepo, githubtest.AgainID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if alone := run.Executions(); len(alone) != 26 {
		t.Errorf("without the first attempt %d executions are known, want 26", len(alone))
	}
	run.Earlier = model.AttemptsBefore(t.Context(), src, run.RunRef)
	times := map[string]int{}
	for _, j := range run.Executions() {
		times[j.Name]++
	}
	for name, n := range times {
		if again := slices.Contains([]string{"rerun-shard (1)", "rerun-check"}, name); again != (n == 2) || n > 2 {
			t.Errorf("%s is there %d times", name, n)
		}
	}
	if len(times) != 26 {
		t.Errorf("%d jobs are known, want 26", len(times))
	}
}
