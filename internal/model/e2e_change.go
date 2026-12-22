package model

import (
	"context"
	"math"
	"time"
)

// E2ETx is what one step on the browser results of a repository can read and write.
type E2ETx interface {
	PutE2E(ctx context.Context, rec E2ERecord) error
	E2ERuns(ctx context.Context, repo string, w E2EWindow) ([]E2ERunSummary, bool, error)
	E2EFacts(ctx context.Context, repo string, w E2EWindow) ([]E2ETestFact, bool, error)
}

// E2EStepper runs do as one step: no other step on the browser results of repo starts before it ends. A write is the last thing do may ask for.
type E2EStepper interface {
	E2EStep(ctx context.Context, repo string, do func(ctx context.Context, tx E2ETx) error) error
}

// E2EChange compares the default branch of a repository before and after the results of one run, which started at At, were added to its history.
// Working holds the tests that did not fail in the run or do not count; Before and After are the flaky share at each run, newest first.
type E2EChange struct {
	At      time.Time
	Broke   []E2EBroken
	Working map[string]bool
	Before  []E2EFlakyShare
	After   []E2EFlakyShare
}

// E2EBroken is a test that became broken; Since is the first of the failures it has not recovered from.
type E2EBroken struct {
	Framework string
	Test      E2ETest
	Since     E2EResult
}

// E2EFlakyShare counts the runs with a flaky test among the newest Runs that can tell.
type E2EFlakyShare struct {
	Flaky int
	Runs  int
}

// Above reports whether more than percent of the runs had a flaky test.
func (s E2EFlakyShare) Above(percent int) bool { return s.Flaky*100 > percent*s.Runs }

// Percent is the share with one decimal.
func (s E2EFlakyShare) Percent() float64 {
	return math.Round(1000*float64(s.Flaky)/float64(max(1, s.Runs))) / 10
}
