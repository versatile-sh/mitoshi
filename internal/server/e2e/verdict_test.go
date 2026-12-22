package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func ends(run model.Run, workflow, branch, event string) model.Run {
	run.Workflow, run.Branch, run.Event = workflow, branch, event
	return run
}

func again(run model.Run, attempt int, after time.Duration) model.Run {
	start, end := run.StartedAt.Add(after), run.CompletedAt.Add(after)
	run.Attempt, run.StartedAt, run.CompletedAt = attempt, &start, &end
	return run
}

func TestTheNewestRunOfABranchIsNeverAPullRequest(t *testing.T) {
	t.Parallel()
	for _, dsn := range []string{"memory", "file://" + t.TempDir()} {
		sv := newServer(t, dsn)
		one := map[string]model.E2EOutcome{"a": model.E2EPassed}
		sv.finish(runOf(1), one)
		sv.finish(ends(runOf(2), "nightly", "main", "schedule"), one)
		sv.finish(ends(runOf(3), "e2e", "main", "push"), one)
		sv.finish(ends(runOf(4), "e2e", "release", "push"), one)
		sv.finish(ends(runOf(5), "nightly", "main", "schedule"), one)
		sv.finish(ends(runOf(6), "e2e", "main", "pull_request"), one)
		sv.finish(ends(runOf(7), "e2e", "release", "pull_request_target"), one)
		sv.finish(again(runOf(1), 2, 20*time.Hour), one)
		for _, c := range []struct {
			workflow, branch string
			want             int64
		}{
			{"", "", 5}, {"e2e", "", 3}, {"E2E", "", 3}, {"nightly", "", 5}, {"lint", "", 0},
			{"", "main", 5}, {"e2e", "main", 3}, {"", "release", 4}, {"nightly", "release", 0},
			{"", "Release", 0}, {"", "relea", 0}, {"", "%", 0}, {"%", "", 0}, {"e2e' OR '1'='1", "", 0},
		} {
			row, found, err := sv.s.Newest(context.Background(), "o/r", c.workflow, c.branch)
			if err != nil || row.RunID != c.want || found != (c.want > 0) {
				t.Errorf("%s: workflow %q, branch %q: run %d, %v, %v, want %d", sv.dsn, c.workflow, c.branch, row.RunID, found, err, c.want)
			}
		}
		if _, found, err := sv.s.Newest(context.Background(), "o/other", "", ""); err != nil || found {
			t.Errorf("another repository: %v, %v", found, err)
		}
	}
}

func TestAVerdictReadsEveryAttemptOfTheRun(t *testing.T) {
	t.Parallel()
	sv := newServer(t, "memory")
	verdict := func() e2estats.Verdict {
		t.Helper()
		row, found, err := sv.s.Newest(context.Background(), "o/r", "", "")
		if err != nil || !found {
			t.Fatalf("%v, %v", found, err)
		}
		v, err := sv.s.Verdict(context.Background(), row)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	sv.finish(runOf(1), map[string]model.E2EOutcome{"a": model.E2EPassed, "b": model.E2EFailed, "c": model.E2EFailed})
	if v := verdict(); v != (e2estats.Verdict{Failed: 2}) {
		t.Errorf("the first attempt: %+v", v)
	}
	sv.finish(again(runOf(1), 2, time.Hour), map[string]model.E2EOutcome{"b": model.E2EPassed})
	if v := verdict(); v != (e2estats.Verdict{Failed: 1}) {
		t.Errorf("one of two failed tests ran again: %+v", v)
	}
	sv.finish(again(runOf(1), 3, 2*time.Hour), map[string]model.E2EOutcome{"c": model.E2EPassed})
	if v := verdict(); v != (e2estats.Verdict{Passed: true}) {
		t.Errorf("the other one ran again: %+v", v)
	}
}

func TestAServiceWithoutAStoreKnowsNoRun(t *testing.T) {
	t.Parallel()
	if _, found, err := New(Config{}).Newest(context.Background(), "o/r", "", ""); found || err != nil {
		t.Errorf("%v, %v", found, err)
	}
}
