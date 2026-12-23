package model

import (
	"context"
	"slices"
	"time"
)

// Outcomes of a finished test in a TestResult.
const (
	OutcomePass = "pass"
	OutcomeFail = "fail"
	OutcomeSkip = "skip"
)

// Limits shared by the sampler, the server and the web so that a payload never grows past them.
const (
	MaxLiveRunning    = 200
	MaxBatchResults   = 500
	MaxResultOutput   = 40
	MaxOutputLine     = 400
	MaxBatchOutput    = 64 << 10
	MaxJobResultsSent = 50000
	MaxJobResultsKept = 20000
	MaxLiveFinished   = 2000
	MaxTestNameLen    = 512
	SlowResultKeptS   = 1.0
)

// LiveTest is one test function running now; ElapsedS is its running time at the batch instant and stops growing while Paused.
type LiveTest struct {
	Pkg      string  `json:"pkg"`
	Name     string  `json:"name"`
	ElapsedS float64 `json:"elapsed_s"`
	Paused   bool    `json:"paused,omitempty"`
}

// TestResult is one finished test; Name is empty for a package or build result. Seq orders the results of one job and makes a resend idempotent.
// Output holds the last lines of a failure only, already redacted; FromAttempt is the earlier attempt that ran a spec file, whose time is then left out.
type TestResult struct {
	Seq         int64     `json:"seq"`
	Pkg         string    `json:"pkg"`
	Name        string    `json:"name,omitempty"`
	Outcome     string    `json:"outcome"`
	DurationS   float64   `json:"duration_s"`
	At          time.Time `json:"at,omitempty"`
	Output      []string  `json:"output,omitempty"`
	FromAttempt int       `json:"from_attempt,omitempty"`
}

// Key identifies the test inside a repository's history.
func (r TestResult) Key() string { return r.Pkg + "\x00" + r.Name }

// TrimResults cuts rs in place to limit and returns how many results it left out. The oldest go first,
// and what goes last is a failure or, in a browser suite, the result of a whole spec file.
func TrimResults(rs []TestResult, limit int, suite bool) ([]TestResult, int) {
	over := len(rs) - limit
	if over <= 0 {
		return rs, 0
	}
	left := over
	kept := rs[:0]
	for _, r := range rs {
		if left > 0 && r.Outcome != OutcomeFail && (!suite || r.Name != "") {
			left--
			continue
		}
		kept = append(kept, r)
	}
	clear(rs[len(kept):])
	return slices.Delete(kept, 0, left), over
}

// TestBatch is what a sampler sends for one job every couple of seconds: the full set of running tests, the tests that finished since the previous batch and the counters.
// Dropped counts finished results left out to stay inside the caps, RunningMore running tests beyond MaxLiveRunning; with a Suite, Running and the counters are spec files.
type TestBatch struct {
	JobID       int64        `json:"job_id"`
	Seq         int64        `json:"seq"`
	T           time.Time    `json:"t"`
	Runner      string       `json:"runner"`
	Done        int          `json:"done"`
	Total       int          `json:"total"`
	Failed      int          `json:"failed"`
	Running     []LiveTest   `json:"running"`
	RunningMore int          `json:"running_more,omitempty"`
	Finished    []TestResult `json:"finished,omitempty"`
	Dropped     int          `json:"dropped,omitempty"`
	Suite       *SuiteState  `json:"suite,omitempty"`
}

// JobTests is the live per-test state of one job as the server holds it; SilentS is how long ago, by its clock, the last message came.
type JobTests struct {
	JobID       int64        `json:"job_id"`
	Seq         int64        `json:"seq"`
	T           time.Time    `json:"t"`
	Runner      string       `json:"runner"`
	Done        int          `json:"done"`
	Total       int          `json:"total"`
	Failed      int          `json:"failed"`
	Running     []LiveTest   `json:"running"`
	RunningMore int          `json:"running_more,omitempty"`
	Finished    []TestResult `json:"finished"`
	Dropped     int          `json:"dropped,omitempty"`
	Suite       *SuiteState  `json:"suite,omitempty"`
	SilentS     float64      `json:"silent_s,omitempty"`
}

// RunLiveTests is the answer of GET /api/run/tests: the live or stored per-test state of every job of one run attempt.
type RunLiveTests struct {
	RunAttempt int        `json:"run_attempt"`
	Jobs       []JobTests `json:"jobs"`
}

// EventRunTests is the live stream event whose data is a TestBatch of one job.
const EventRunTests = "run.tests"

// TestHistoryRow is one stored test result of a repository with the run it belongs to; it carries no output.
type TestHistoryRow struct {
	RunID     int64     `json:"run_id"`
	Attempt   int       `json:"attempt"`
	JobID     int64     `json:"job_id"`
	Pkg       string    `json:"pkg"`
	Name      string    `json:"name,omitempty"`
	Outcome   string    `json:"outcome"`
	DurationS float64   `json:"duration_s"`
	At        time.Time `json:"at"`
}

// TestResultStore keeps the per-test results a sampler pushed; every adapter of the store provides it.
// PutTestResults is idempotent on (run, job, Seq); TestHistory returns the rows of the latest runs of a repository, newest first, and RunNames what the stored ones among some of its runs are called.
type TestResultStore interface {
	PutTestResults(ctx context.Context, ref RunRef, jobID int64, rs []TestResult) error
	RunTestResults(ctx context.Context, ref RunRef) (map[int64][]TestResult, error)
	TestHistory(ctx context.Context, repo string, runs int) ([]TestHistoryRow, error)
	RunNames(ctx context.Context, repo string, refs []RunRef) (map[RunRef]RunName, error)
}
