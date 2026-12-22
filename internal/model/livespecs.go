package model

import (
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/textx"
)

// Limits of the live state of a browser suite, shared by the sampler and the server so that a message never grows past them.
const (
	MaxSuiteTrouble = 100
	MaxSuiteEnded   = 500
	MaxSuiteCount   = 100000
	MaxSuiteShards  = 1000
)

// SuiteSpec is the runner of a browser suite that is neither E2EPlaywright nor E2ECypress.
const SuiteSpec = "spec"

// CountsSpecs reports whether a runner counts spec files in Done, Total and Failed, and not tests.
func CountsSpecs(runner string) bool {
	return runner == E2ECypress || runner == E2EPlaywright || runner == SuiteSpec
}

// SuiteState is what a browser suite adds to the counters of its job; docs/CONTRACT.md explains each field.
// Every message carries all of it, so a lost one heals with the next; Running and Finished are for a relay that sends no TestBatch.
type SuiteState struct {
	Shard       int         `json:"shard,omitempty"`
	Shards      int         `json:"shards,omitempty"`
	Together    bool        `json:"together,omitempty"`
	Ended       bool        `json:"ended,omitempty"`
	Status      string      `json:"status,omitempty"`
	NotRun      int         `json:"not_run,omitempty"`
	Carried     int         `json:"carried,omitempty"`
	Specs       int         `json:"specs"`
	SpecsOnly   int         `json:"specs_only,omitempty"`
	Tests       E2ETotals   `json:"tests"`
	Trouble     []SuiteTest `json:"trouble,omitempty"`
	TroubleMore int         `json:"trouble_more,omitempty"`

	Running  []LiveTest   `json:"running,omitempty"`
	Finished []TestResult `json:"finished,omitempty"`
}

// SuiteTest is a failed or flaky test of a suite that may still run; At is when its result was written, FromAttempt the earlier attempt that ran it.
// Without a Title it is a spec file that failed as a whole: it left no test, or none of its tests is the reason.
type SuiteTest struct {
	Spec        string     `json:"spec"`
	Project     string     `json:"project,omitempty"`
	Title       []string   `json:"title,omitempty"`
	Outcome     E2EOutcome `json:"outcome"`
	DurationMS  *int64     `json:"duration_ms,omitempty"`
	Retries     *int       `json:"retries,omitempty"`
	FromAttempt int        `json:"from_attempt,omitempty"`
	At          time.Time  `json:"at"`
}

// SuiteTestName is a test of a suite as the lists of plain results show it: its project in brackets, then its titles.
func SuiteTestName(project string, titles []string) string {
	name := strings.Join(titles, " › ")
	if project != "" {
		name = "[" + project + "] " + name
	}
	return textx.Clip(name, MaxTestNameLen)
}

// E2EMachine is one machine whose report arrived while its run still goes, named as in E2EAttempt.
// Jobs sent the same results live, Unsent is what no job sent, Trouble has its newest failed and flaky tests, and FromAttempt is the earlier attempt all of it is from.
type E2EMachine struct {
	Framework   string          `json:"framework"`
	Machine     string          `json:"machine"`
	Shard       int             `json:"shard,omitempty"`
	Projects    []string        `json:"projects"`
	Specs       int             `json:"specs"`
	Totals      E2ETotals       `json:"totals"`
	Jobs        []E2EMachineJob `json:"jobs"`
	Unsent      *E2EUnsent      `json:"unsent,omitempty"`
	Trouble     []E2EMoment     `json:"trouble"`
	FromAttempt int             `json:"from_attempt,omitempty"`
}

// E2EMachineJob is the part of a machine's report that one job also sent live.
type E2EMachineJob struct {
	JobID  int64     `json:"job_id"`
	Specs  int       `json:"specs"`
	Totals E2ETotals `json:"totals"`
}

// MaxUnsentSpecs bounds the specs an E2EUnsent lists.
const MaxUnsentSpecs = 200

// E2EUnsent is the part of a report that no job sent live: Specs and Totals count all of it, and List has its newest specs.
type E2EUnsent struct {
	Specs  int             `json:"specs"`
	Totals E2ETotals       `json:"totals"`
	List   []E2EUnsentSpec `json:"list"`
}

// E2EUnsentSpec is a spec file only a report tells of; DurationMS and At are nil when the report has no times, and FromAttempt is the earlier attempt that ran it.
type E2EUnsentSpec struct {
	Spec        string     `json:"spec"`
	Outcome     E2EOutcome `json:"outcome"`
	DurationMS  *int64     `json:"duration_ms"`
	At          *time.Time `json:"at"`
	FromAttempt int        `json:"from_attempt,omitempty"`
}

// E2EMoment is when a test of a report ended; At is nil when the report has no times.
type E2EMoment struct {
	Test string     `json:"test"`
	At   *time.Time `json:"at"`
}
