package model

import (
	"cmp"
	"context"
	"io"
	"maps"
	"slices"
	"strings"
	"time"
)

// The tools whose reports have attempts, steps or media of a browser; the ones of other stacks are in stack.go.
const (
	E2EPlaywright = "playwright"
	E2ECypress    = "cypress"
)

// The report formats a result is read from; E2ESourceJUnit always has limited detail.
const (
	E2ESourcePlaywrightBlob = "playwright-blob"
	E2ESourcePlaywrightJSON = "playwright-json"
	E2ESourceCypress        = "cypress-results"
	E2ESourceVTC            = "vtc-results"
	E2ESourceGoJSON         = "go-test-json"
	E2ESourceTRX            = "trx"
	E2ESourceJest           = "jest-json"
	E2ESourceLibtest        = "libtest-json"
	E2ESourceTAP            = "tap"
	E2ESourceExtension      = "extension"
	E2ESourceJUnit          = "junit"
)

// E2EOutcome is the final result of one test after its retries, as the tool itself judged it.
type E2EOutcome string

// The outcomes of a test; a test that was expected to fail and did is passed, and one that was planned but never executed is not_run.
const (
	E2EPassed  E2EOutcome = "passed"
	E2EFailed  E2EOutcome = "failed"
	E2EFlaky   E2EOutcome = "flaky"
	E2ESkipped E2EOutcome = "skipped"
	E2ENotRun  E2EOutcome = "not_run"
)

// How a failure compares with the newest earlier result of the same test on the base branch, which is the one its pull request goes into or
// else the default branch. A result of the same workflow comes before one of another workflow, and unknown means there is none.
const (
	E2EFailureNew     = "new"
	E2EFailureKnown   = "known"
	E2EFailureUnknown = "unknown"
)

// The two separate signs of a flaky test: it failed and then passed inside one run, or it failed and passed in different runs of one commit.
const (
	E2EFlakyRetry  = "retry_in_run"
	E2EFlakyCommit = "mixed_on_commit"
)

// The statuses of one attempt of a test.
const (
	E2EAttemptPassed      = "passed"
	E2EAttemptFailed      = "failed"
	E2EAttemptTimedOut    = "timed_out"
	E2EAttemptInterrupted = "interrupted"
	E2EAttemptSkipped     = "skipped"
)

// The facts a report format may not carry; E2ERun.Unavailable lists the missing ones so nothing is shown as zero.
const (
	E2ELacksAttempts         = "attempts"
	E2ELacksAttemptErrors    = "attempt_errors"
	E2ELacksAttemptDurations = "attempt_durations"
	E2ELacksSteps            = "steps"
	E2ELacksStepTimes        = "step_times"
	E2ELacksWorkers          = "workers"
	E2ELacksStartTimes       = "start_times"
	E2ELacksProjects         = "projects"
	E2ELacksMedia            = "media"
	E2ELacksShards           = "shards"
	E2ELacksRunStatus        = "run_status"
	E2ELacksNotRun           = "not_run"
)

// The reasons a coverage note carries, shared by the end-to-end and the JUnit readers.
const (
	SkipTooLarge         = "too_large"
	SkipTooManyEntries   = "too_many_entries"
	SkipTooManyArtifacts = "too_many_artifacts"
	SkipExpired          = "expired"
	SkipUnknownFormat    = "unknown_format"
	SkipFailed           = "failed"
	SkipMissingShard     = "missing_shard"
	SkipTruncated        = "truncated"
	SkipDuplicateTest    = "duplicate_test"
	SkipJUnitOnly        = "junit_only"
	SkipOtherAttempt     = "other_attempt"
	SkipRanAgain         = "ran_again"
	SkipMaybeRanAgain    = "maybe_ran_again"
	SkipUnknownVersion   = "unknown_version"
	SkipOnlyFailures     = "only_failures"
	SkipOtherNames       = "other_names"
	SkipNeverStarted     = "never_started"
)

// CoverageNote is one thing a report scan left out and why; Artifact and Names are untrusted text, Count is how many items the note stands for.
// Framework is empty when the note is about the whole run; Names and Patterns come with SkipOtherNames only.
type CoverageNote struct {
	Reason    string   `json:"reason"`
	Artifact  string   `json:"artifact,omitempty"`
	Framework string   `json:"framework,omitempty"`
	Shard     int      `json:"shard,omitempty"`
	Count     int      `json:"count,omitempty"`
	Names     []string `json:"names,omitempty"`
	Patterns  []string `json:"patterns,omitempty"`
}

// E2ETotals counts tests by outcome; Flaky and NotRun are nil when the report cannot tell, never zero.
type E2ETotals struct {
	Tests   int  `json:"tests"`
	Passed  int  `json:"passed"`
	Failed  int  `json:"failed"`
	Flaky   *int `json:"flaky"`
	Skipped int  `json:"skipped"`
	NotRun  *int `json:"not_run"`
}

// E2EProject is one browser or project of a run; Browser is set only when the report names it.
type E2EProject struct {
	Name       string    `json:"name"`
	Browser    string    `json:"browser,omitempty"`
	DurationMS int64     `json:"duration_ms"`
	Totals     E2ETotals `json:"totals"`
}

// E2EShards says which shards reported; Missing shards ran or were planned but left no report. When a matrix runs every shard on several
// machines, a number is in both lists if only some of them reported it.
type E2EShards struct {
	Total    int   `json:"total"`
	Reported []int `json:"reported"`
	Missing  []int `json:"missing"`
}

// E2ECarried counts what an earlier attempt of the run left in the report: the Shards without a newer report, and all Specs and Tests.
// A part of a report with FromAttempt is from that attempt, and this one has no newer result for it; a part without it ran in this one.
type E2ECarried struct {
	FromAttempt int   `json:"from_attempt"`
	Shards      []int `json:"shards"`
	Specs       int   `json:"specs"`
	Tests       int   `json:"tests"`
}

// E2ESpec is one spec file under one project; DurationMS sums its tests, or is the longest of Runs, set by a tool that times specs only.
// StartedAt is nil when the report has no times; NotRunReason is why no machine started the spec, which then has no result.
type E2ESpec struct {
	Path       string       `json:"path"`
	Project    string       `json:"project"`
	Shards     []int        `json:"shards,omitempty"`
	StartedAt  *time.Time   `json:"started_at"`
	DurationMS int64        `json:"duration_ms"`
	Totals     E2ETotals    `json:"totals"`
	Runs       []E2ESpecRun `json:"runs,omitempty"`

	FromAttempt  int    `json:"from_attempt,omitempty"`
	NotRunReason string `json:"not_run_reason,omitempty"`
}

// E2ESpecRun is one spec on one machine; Machine is named as in E2EAttempt.
type E2ESpecRun struct {
	Machine    string    `json:"machine,omitempty"`
	Shard      int       `json:"shard,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	DurationMS int64     `json:"duration_ms"`
	Failed     bool      `json:"failed,omitempty"`

	FromAttempt int `json:"from_attempt,omitempty"`
}

// E2ERan is what this attempt of the run did for a test that some machines kept from an earlier one; the test itself has the worst of both.
type E2ERan struct {
	Outcome    E2EOutcome `json:"outcome"`
	DurationMS *int64     `json:"duration_ms"`
	Retries    *int       `json:"retries"`
}

// E2ETest is one test of one project in one run attempt. DurationMS and Retries are nil when the report cannot tell, Duplicate marks a test
// that several shards ran, Failure is new, known or unknown, and Broken says its last two or more base-branch runs failed after a pass.
type E2ETest struct {
	ID         string     `json:"id"`
	Spec       string     `json:"spec"`
	Project    string     `json:"project"`
	TitlePath  []string   `json:"title_path"`
	Line       int        `json:"line,omitempty"`
	Tags       []string   `json:"tags,omitempty"`
	Outcome    E2EOutcome `json:"outcome"`
	Expected   string     `json:"expected,omitempty"`
	DurationMS *int64     `json:"duration_ms"`
	Retries    *int       `json:"retries"`
	Shards     []int      `json:"shards,omitempty"`
	MediaCount int        `json:"media_count"`
	Pictures   int        `json:"pictures"`
	Duplicate  bool       `json:"duplicate,omitempty"`

	FlakyReasons []string `json:"flaky_reasons,omitempty"`
	Failure      string   `json:"failure,omitempty"`
	Broken       bool     `json:"broken,omitempty"`

	FromAttempt int     `json:"from_attempt,omitempty"`
	Ran         *E2ERan `json:"ran,omitempty"`

	Quarantine *QuarantineEntry `json:"quarantine,omitempty"`
}

// Own returns what this attempt of the run did for the test; false when the test only kept its result from an earlier attempt.
func (t *E2ETest) Own() (E2ERan, bool) {
	switch {
	case t.FromAttempt > 0:
		return E2ERan{}, false
	case t.Ran != nil:
		return *t.Ran, true
	}
	return E2ERan{Outcome: t.Outcome, DurationMS: t.DurationMS, Retries: t.Retries}, true
}

// E2EError is one failure message; every field is untrusted text already stripped of control codes and capped.
type E2EError struct {
	Message string `json:"message"`
	Stack   string `json:"stack,omitempty"`
	Snippet string `json:"snippet,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
}

// E2EStep is one step of an attempt in reading order; Depth is its nesting and OffsetMS is nil when the report has no step times.
type E2EStep struct {
	Title      string `json:"title"`
	Category   string `json:"category,omitempty"`
	Depth      int    `json:"depth"`
	OffsetMS   *int64 `json:"offset_ms"`
	DurationMS int64  `json:"duration_ms"`
	Failed     bool   `json:"failed,omitempty"`
	Error      string `json:"error,omitempty"`
}

// The kinds of media and the roles an image can play in an attempt.
const (
	E2EMediaImage  = "image"
	E2EMediaVideo  = "video"
	E2EMediaTrace  = "trace"
	E2EMediaReplay = "replay"
	E2EMediaOther  = "other"

	E2ERoleExpected = "expected"
	E2ERoleActual   = "actual"
	E2ERoleDiff     = "diff"
)

// Reasons a media item is listed but cannot be served.
const (
	E2EMediaExpired   = "expired"
	E2EMediaMissing   = "missing"
	E2EMediaAmbiguous = "ambiguous"
	E2EMediaTooLarge  = "too_large"
	E2EMediaDisabled  = "disabled"
	E2EMediaEmbedded  = "embedded"
)

// E2EMedia describes one attachment; it never carries where the bytes live. Images with one Group are a visual comparison, a Composite one may hold all of it.
// Inline says the server may answer with a viewable type, anything else is a download; Replay that it opens the item step by step.
type E2EMedia struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Name        string     `json:"name"`
	Group       string     `json:"group,omitempty"`
	Role        string     `json:"role,omitempty"`
	Composite   bool       `json:"composite,omitempty"`
	ContentType string     `json:"content_type,omitempty"`
	SizeBytes   int64      `json:"size_bytes,omitempty"`
	Inline      bool       `json:"inline"`
	Available   bool       `json:"available"`
	Replay      bool       `json:"replay,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`

	Loc E2EMediaLoc `json:"-"`
}

// E2EMediaLoc is where the bytes of a media item live, kept on the server only; Inner is an entry of the zip stored at Entry.
type E2EMediaLoc struct {
	ArtifactID   int64  `json:"artifact_id"`
	ArtifactSize int64  `json:"artifact_size"`
	Entry        string `json:"entry"`
	Inner        string `json:"inner,omitempty"`
}

// E2EAttempt is one execution of a test; Retry counts from zero and is not the run attempt, Repeat is the index of a deliberate repetition.
// Nil numbers are facts the report does not have; Machine is the untrusted name of the artifact, or of the part of it, that held the report.
type E2EAttempt struct {
	Retry      int        `json:"retry"`
	Status     string     `json:"status"`
	StartedAt  *time.Time `json:"started_at"`
	DurationMS *int64     `json:"duration_ms"`
	Worker     *int       `json:"worker"`
	Parallel   *int       `json:"parallel"`
	Shard      int        `json:"shard,omitempty"`
	Machine    string     `json:"machine,omitempty"`
	Repeat     int        `json:"repeat,omitempty"`
	JobID      int64      `json:"job_id,omitempty"`
	Errors     []E2EError `json:"errors"`
	Steps      []E2EStep  `json:"steps"`
	StepsCut   int        `json:"steps_cut,omitempty"`

	Fingerprint string `json:"fingerprint,omitempty"`
	FromAttempt int    `json:"from_attempt,omitempty"`

	Media []E2EMedia `json:"media"`
}

// E2ETestDetail is the answer of GET /api/run/e2e/test: one test with its attempts; SpecMedia belongs to the whole spec, such as a Cypress video.
type E2ETestDetail struct {
	Framework   string       `json:"framework"`
	Source      string       `json:"source"`
	Unavailable []string     `json:"unavailable"`
	Test        E2ETest      `json:"test"`
	Attempts    []E2EAttempt `json:"attempts"`
	SpecMedia   []E2EMedia   `json:"spec_media"`
}

// E2EFailureGroup is one cause shared by failed attempts: ID hashes the normalised first error under rule version Rule; Count is failed attempts, DurationMS their time, nil without times, Tests the affected test ids.
// Message is the text of the failure of the first test and Others, by test id, the texts that differ from it; both are untrusted and empty when the caller may not read errors.
type E2EFailureGroup struct {
	ID      string            `json:"id"`
	Rule    int               `json:"rule"`
	Message string            `json:"message,omitempty"`
	Others  map[string]string `json:"others,omitempty"`
	Count   int               `json:"count"`
	Tests   []string          `json:"tests"`

	DurationMS *int64 `json:"duration_ms"`
}

// E2ERun is the merged report of one tool in one run attempt: the whole suite, of which StartedAt, DurationMS and Ran tell only what this attempt ran.
// Limited says the source cannot show attempts, steps or media; Status is passed, failed, timed_out or interrupted, empty when the tool reported none.
// TestsCut and SpecsCut count what an answer left out of the two lists, which Totals has. Readers is the digest of the extensions' test readers it was read with.
type E2ERun struct {
	Framework   string       `json:"framework"`
	Version     string       `json:"version,omitempty"`
	Source      string       `json:"source"`
	Status      string       `json:"status,omitempty"`
	Limited     bool         `json:"limited"`
	Unavailable []string     `json:"unavailable"`
	StartedAt   *time.Time   `json:"started_at"`
	DurationMS  *int64       `json:"duration_ms"`
	Totals      E2ETotals    `json:"totals"`
	Projects    []E2EProject `json:"projects"`
	Shards      *E2EShards   `json:"shards"`
	Specs       []E2ESpec    `json:"specs"`
	Tests       []E2ETest    `json:"tests"`
	Errors      int          `json:"global_errors,omitempty"`

	FailureGroups []E2EFailureGroup `json:"failure_groups"`

	Ran     *E2ETotals   `json:"ran,omitempty"`
	Carried []E2ECarried `json:"carried,omitempty"`

	TestsCut int `json:"tests_cut,omitempty"`
	SpecsCut int `json:"specs_cut,omitempty"`

	Readers string `json:"readers,omitempty"`
}

// E2ERunTest is one test of a run with the tool that ran it.
type E2ERunTest struct {
	Framework string `json:"framework"`
	E2ETest
}

// E2ERunTests is the answer of GET /api/run/e2e/tests: a page of the tests that the filter takes, from the place From, and how many it takes in all.
type E2ERunTests struct {
	Tests []E2ERunTest `json:"tests"`
	Total int          `json:"total"`
	From  int          `json:"from"`
}

// E2ERunReport is the answer of GET /api/run/e2e: one entry per tool, empty when the run has no browser test report.
// CanReadDetail says the caller may open errors, steps and media; Machines is there while the run goes, empty until one reported, and nil once it ended.
// BaseBranch is what the failed tests were compared with, empty without one or without earlier results on it. Jira is where the configuration
// lets a person open an issue beside GitHub.
type E2ERunReport struct {
	Repo          string         `json:"repo"`
	RunID         int64          `json:"run_id"`
	RunAttempt    int            `json:"run_attempt"`
	Runs          []E2ERun       `json:"runs"`
	Coverage      []CoverageNote `json:"coverage"`
	Machines      []E2EMachine   `json:"machines,omitzero"`
	BaseBranch    string         `json:"base_branch,omitempty"`
	CanReadDetail bool           `json:"can_read_detail"`
	Jira          *JiraProject   `json:"jira,omitempty"`
}

// E2ESpan is one bar of the timeline: a whole spec when the report times specs only, else an attempt of a test.
// Attempt is its place, from 0, among the attempts of that test.
type E2ESpan struct {
	Test       string `json:"test,omitempty"`
	Spec       string `json:"spec"`
	Project    string `json:"project"`
	Title      string `json:"title"`
	Attempt    int    `json:"attempt"`
	Retry      int    `json:"retry"`
	Status     string `json:"status"`
	OffsetMS   int64  `json:"offset_ms"`
	DurationMS int64  `json:"duration_ms"`
}

// E2ELane is one worker of one machine, which is named as in E2EAttempt; JobID is set only when the artifact itself names the job.
// FromAttempt is the earlier attempt of the run that did the work, zero for this one; its spans count from the start of that attempt.
type E2ELane struct {
	ID        string    `json:"id"`
	Framework string    `json:"framework"`
	Label     string    `json:"label"`
	Shard     int       `json:"shard,omitempty"`
	Machine   string    `json:"machine,omitempty"`
	Parallel  *int      `json:"parallel"`
	JobID     int64     `json:"job_id,omitempty"`
	BusyMS    int64     `json:"busy_ms"`
	Spans     []E2ESpan `json:"spans"`

	FromAttempt int `json:"from_attempt,omitempty"`
}

// E2EEarlierAttempt is when the lanes kept from one earlier attempt of the run started, and how long they took.
type E2EEarlierAttempt struct {
	FromAttempt int       `json:"from_attempt"`
	StartedAt   time.Time `json:"started_at"`
	DurationMS  int64     `json:"duration_ms"`
}

// E2ETimeline is the answer of GET /api/run/e2e/timeline; Unit is test or spec, and Unavailable is true when no report carries start times.
// StartedAt and DurationMS are of what this attempt of the run ran, and Earlier has those of each attempt it kept results of.
type E2ETimeline struct {
	StartedAt     *time.Time `json:"started_at"`
	DurationMS    int64      `json:"duration_ms"`
	Unit          string     `json:"unit"`
	Unavailable   bool       `json:"unavailable"`
	Lanes         []E2ELane  `json:"lanes"`
	MissingShards []int      `json:"missing_shards"`
	Truncated     int        `json:"truncated,omitempty"`

	Machines []E2EMachines `json:"machines"`

	Earlier []E2EEarlierAttempt `json:"earlier,omitempty"`
}

// The most project names and tags that a list page has of one run.
const (
	MaxListedProjects = 100
	MaxListedTags     = 100
)

// E2ERunSummary is one tool's result in one run attempt, with at most MaxListedProjects names in Projects. Totals counts the tests the attempt ran,
// Carried those it only kept, and Specs the files of the report; Partial says tests are missing from it: a lost shard, files never started, failures only.
// OS has the systems of the jobs of the whole run, for a report does not say on which of them a test ran.
type E2ERunSummary struct {
	Repo       string     `json:"repo"`
	RunID      int64      `json:"run_id"`
	RunAttempt int        `json:"run_attempt"`
	RunNumber  int        `json:"run_number,omitempty"`
	Workflow   string     `json:"workflow"`
	Branch     string     `json:"branch"`
	SHA        string     `json:"sha"`
	RefClass   string     `json:"ref_class,omitempty"`
	At         time.Time  `json:"at"`
	Framework  string     `json:"framework"`
	Version    string     `json:"version,omitempty"`
	Source     string     `json:"source"`
	Limited    bool       `json:"limited"`
	DurationMS *int64     `json:"duration_ms"`
	Projects   []string   `json:"projects"`
	Shards     *E2EShards `json:"shards"`
	Totals     E2ETotals  `json:"totals"`
	Specs      int        `json:"specs"`
	Partial    bool       `json:"partial,omitempty"`
	Carried    int        `json:"carried,omitempty"`
	Actor      string     `json:"actor,omitempty"`
	OS         []string   `json:"os,omitempty"`
	Tags       []string   `json:"tags,omitempty"`
}

// OnlyKept reports whether the attempt ran none of the tests of the tool, so that it has no result of its own.
func (s E2ERunSummary) OnlyKept() bool { return s.Carried > 0 && s.Totals.Tests == 0 }

// E2ECoverage says what a list was computed over; Truncated means older runs of the window were left out and are not in Runs.
type E2ECoverage struct {
	Repos         int  `json:"repos"`
	Runs          int  `json:"runs"`
	RunsLimited   int  `json:"runs_limited"`
	RunsMissing   int  `json:"runs_missing_shards"`
	Truncated     bool `json:"truncated"`
	RunsPerRepo   int  `json:"runs_per_repo"`
	StoredHistory bool `json:"stored_history"`
}

// E2ETrendPoint totals the runs of one UTC day, or of one hour from At, nil where nothing could be measured; Totals adds the tests of every run, and what only some reports tell of those.
// Tests and Specs are the median size of a run attempt with all its tools, nil when every run of the day was partial.
type E2ETrendPoint struct {
	Day        string    `json:"day"`
	At         time.Time `json:"at"`
	Runs       int       `json:"runs"`
	FailedRuns int       `json:"failed_runs"`
	PassRate   *float64  `json:"pass_rate"`
	FlakyRate  *float64  `json:"flaky_rate"`
	P50MS      *int64    `json:"p50_ms"`
	P95MS      *int64    `json:"p95_ms"`
	Tests      *int      `json:"tests"`
	Specs      *int      `json:"specs"`
	Totals     E2ETotals `json:"totals"`
}

// E2EFacets has what the runs of a window can be filtered by, each list sorted and never nil.
type E2EFacets struct {
	Frameworks []string `json:"frameworks"`
	Workflows  []string `json:"workflows"`
	Branches   []string `json:"branches"`
	Projects   []string `json:"projects"`
	Tags       []string `json:"tags"`
	OS         []string `json:"os"`
	Actors     []string `json:"actors"`
}

// E2EFleet is the answer of GET /api/e2e: the runs newest first, their totals and the daily trend.
// PassRate is the share of runs without a failed test, FlakyRate the share of runs with a flaky one among those that can tell.
type E2EFleet struct {
	Runs      []E2ERunSummary `json:"runs"`
	RunCount  int             `json:"run_count"`
	PassRate  *float64        `json:"pass_rate"`
	FlakyRate *float64        `json:"flaky_rate"`
	P50MS     *int64          `json:"p50_ms"`
	P95MS     *int64          `json:"p95_ms"`
	Totals    E2ETotals       `json:"totals"`
	Trend     []E2ETrendPoint `json:"trend"`
	Facets    E2EFacets       `json:"facets"`
	Coverage  E2ECoverage     `json:"coverage"`
	Next      string          `json:"next,omitempty"`
}

// E2ESpecStat ranks one spec file over the window; rates are shares of its runs and FlakyRate is nil when no run could tell.
type E2ESpecStat struct {
	Repo        string     `json:"repo"`
	Framework   string     `json:"framework"`
	Path        string     `json:"path"`
	Projects    []string   `json:"projects"`
	Tests       int        `json:"tests"`
	Runs        int        `json:"runs"`
	Failed      int        `json:"failed"`
	Flaky       *int       `json:"flaky"`
	FailureRate float64    `json:"failure_rate"`
	FlakyRate   *float64   `json:"flaky_rate"`
	P50MS       *int64     `json:"p50_ms"`
	P95MS       *int64     `json:"p95_ms"`
	LastOutcome E2EOutcome `json:"last_outcome"`
	LastAt      time.Time  `json:"last_at"`
}

// E2ESpecs is the answer of GET /api/e2e/specs.
type E2ESpecs struct {
	Specs    []E2ESpecStat `json:"specs"`
	Total    int           `json:"total"`
	Coverage E2ECoverage   `json:"coverage"`
	Next     string        `json:"next,omitempty"`
}

// The three bands of a flaky test, by the share of its runs in which it had one of the two signs.
const (
	E2EFlakyOften     = "often"
	E2EFlakySometimes = "sometimes"
	E2EFlakyRarely    = "rarely"
)

// E2ESeverity counts the flaky tests of a window in each band.
type E2ESeverity struct {
	Often     int `json:"often"`
	Sometimes int `json:"sometimes"`
	Rarely    int `json:"rarely"`
}

// E2ETestStat ranks one test of one project over the window; skipped and not executed runs count in Runs only.
// Flaky counts runs where a retry passed, MixedCommits commits where separate runs both failed and passed; Severity is empty for a test with neither.
type E2ETestStat struct {
	Repo        string     `json:"repo"`
	Framework   string     `json:"framework"`
	ID          string     `json:"id"`
	Spec        string     `json:"spec"`
	Project     string     `json:"project"`
	TitlePath   []string   `json:"title_path"`
	Runs        int        `json:"runs"`
	Failed      int        `json:"failed"`
	Flaky       *int       `json:"flaky"`
	Skipped     int        `json:"skipped"`
	FailureRate float64    `json:"failure_rate"`
	FlakyRate   *float64   `json:"flaky_rate"`
	P50MS       *int64     `json:"p50_ms"`
	P95MS       *int64     `json:"p95_ms"`
	LastOutcome E2EOutcome `json:"last_outcome"`
	LastAt      time.Time  `json:"last_at"`
	LastRunID   int64      `json:"last_run_id"`
	LastAttempt int        `json:"last_run_attempt"`
	Quarantined bool       `json:"quarantined,omitempty"`

	MixedCommits int    `json:"mixed_commits"`
	Severity     string `json:"severity,omitempty"`
	Broken       bool   `json:"broken,omitempty"`

	Quarantine *QuarantineEntry `json:"quarantine,omitempty"`
}

// E2EFailing says of the tests that failed how many failed in their newest result too, and how many are set aside; one of these counts only there.
type E2EFailing struct {
	Still       int `json:"still"`
	Quarantined int `json:"quarantined"`
}

// E2ETests is the answer of GET /api/e2e/tests; Severity counts the flaky tests before a filter by band and is there with the order flaky only, Failing with the order failing.
type E2ETests struct {
	Tests    []E2ETestStat `json:"tests"`
	Total    int           `json:"total"`
	Sort     string        `json:"sort"`
	Severity *E2ESeverity  `json:"severity,omitempty"`
	Failing  *E2EFailing   `json:"failing,omitempty"`
	Coverage E2ECoverage   `json:"coverage"`
	Next     string        `json:"next,omitempty"`
}

// E2EResult is one past result of one test.
type E2EResult struct {
	RunID      int64      `json:"run_id"`
	RunAttempt int        `json:"run_attempt"`
	RunNumber  int        `json:"run_number,omitempty"`
	Workflow   string     `json:"workflow"`
	Branch     string     `json:"branch"`
	SHA        string     `json:"sha"`
	At         time.Time  `json:"at"`
	Outcome    E2EOutcome `json:"outcome"`
	DurationMS *int64     `json:"duration_ms"`
	Retries    *int       `json:"retries"`
}

// E2EHistory is the answer of GET /api/e2e/history: the results of one test newest first, and the same test under every project.
// FirstFailing is the oldest result of the failing streak the newest results are in, nil when the newest one did not fail.
type E2EHistory struct {
	Repo         string        `json:"repo"`
	Test         E2ETestStat   `json:"test"`
	Results      []E2EResult   `json:"results"`
	FirstFailing *E2EResult    `json:"first_failing"`
	Projects     []E2ETestStat `json:"projects"`
	Truncated    bool          `json:"truncated"`
}

// E2ETestRecord is one test with everything the store keeps of it. A test that passed or was skipped at once may have no Attempts, see Tries.
type E2ETestRecord struct {
	Test     E2ETest
	Attempts []E2EAttempt
}

// Tries returns the attempts of the test, with the only one of a test that passed or was skipped at once made from its result.
func (r E2ETestRecord) Tries() []E2EAttempt {
	if len(r.Attempts) > 0 || (r.Test.Outcome != E2EPassed && r.Test.Outcome != E2ESkipped) {
		return r.Attempts
	}
	a := E2EAttempt{Status: string(r.Test.Outcome), DurationMS: r.Test.DurationMS, FromAttempt: r.Test.FromAttempt}
	a.Errors, a.Steps, a.Media = []E2EError{}, []E2EStep{}, []E2EMedia{}
	return []E2EAttempt{a}
}

// E2ERunRecord is the report of one tool with its test details; SpecMedia is keyed by project, a zero byte and spec path.
type E2ERunRecord struct {
	Run       E2ERun
	Tests     []E2ETestRecord
	SpecMedia map[string][]E2EMedia
}

// Detail returns one test as the API shows it.
func (r E2ERunRecord) Detail(t E2ETestRecord) E2ETestDetail {
	media := r.SpecMedia[t.Test.Project+"\x00"+t.Test.Spec]
	if media == nil {
		media = []E2EMedia{}
	}
	return E2ETestDetail{Framework: r.Run.Framework, Source: r.Run.Source, Unavailable: r.Run.Unavailable, Test: t.Test, Attempts: t.Tries(), SpecMedia: media}
}

// E2ERecord is everything read for one run attempt, with the run facts the history pages need.
// Artifacts counts what the run still has when it is read, whatever the names; no store keeps it.
type E2ERecord struct {
	Ref       RunRef
	RunNumber int
	Workflow  string
	Branch    string
	SHA       string
	RefClass  string
	Actor     string
	OS        []string
	At        time.Time
	Runs      []E2ERunRecord
	Coverage  []CoverageNote
	Artifacts int
}

// Details returns every test of the record with its attempts.
func (r E2ERecord) Details() []E2ETestDetail {
	var out []E2ETestDetail
	for _, run := range r.Runs {
		for _, t := range run.Tests {
			out = append(out, run.Detail(t))
		}
	}
	return out
}

// FindTest returns the test with the given id.
func (r E2ERecord) FindTest(id string) (E2ETestDetail, bool) {
	for _, run := range r.Runs {
		for _, t := range run.Tests {
			if t.Test.ID == id {
				return run.Detail(t), true
			}
		}
	}
	return E2ETestDetail{}, false
}

// FindMedia returns the media item with the given id, with its location.
func (r E2ERecord) FindMedia(id string) (E2EMedia, bool) {
	var out E2EMedia
	found := false
	r.EachMedia(func(m *E2EMedia) {
		if m.ID == id && !found {
			out, found = *m, true
		}
	})
	return out, found
}

// EachMedia visits every media item in a fixed order; the pointer is into the record.
func (r E2ERecord) EachMedia(visit func(*E2EMedia)) {
	for _, run := range r.Runs {
		for _, t := range run.Tests {
			for _, a := range t.Attempts {
				for i := range a.Media {
					visit(&a.Media[i])
				}
			}
		}
		for _, key := range slices.Sorted(maps.Keys(run.SpecMedia)) {
			for i := range run.SpecMedia[key] {
				visit(&run.SpecMedia[key][i])
			}
		}
	}
}

// Report returns the record as the run page shows it, without the details of each test.
func (r E2ERecord) Report() E2ERunReport {
	out := E2ERunReport{Repo: r.Ref.Repo, RunID: r.Ref.ID, RunAttempt: r.Ref.Attempt, Runs: []E2ERun{}, Coverage: r.Coverage}
	for _, run := range r.Runs {
		out.Runs = append(out.Runs, run.Run)
	}
	if out.Coverage == nil {
		out.Coverage = []CoverageNote{}
	}
	return out
}

// Summary returns the row of one tool on the list pages.
func (r E2ERecord) Summary(run E2ERun) E2ERunSummary {
	s := E2ERunSummary{
		Repo: r.Ref.Repo, RunID: r.Ref.ID, RunAttempt: r.Ref.Attempt, RunNumber: r.RunNumber, Workflow: r.Workflow, Branch: r.Branch, SHA: r.SHA,
		RefClass: r.RefClass, At: r.At, Framework: run.Framework, Version: run.Version, Source: run.Source, Limited: run.Limited,
		DurationMS: run.DurationMS, Projects: []string{}, Shards: run.Shards, Totals: run.Totals, Actor: r.Actor, OS: r.OS, Tags: tagsOf(run.Tests),
	}
	if run.Ran != nil {
		s.Totals, s.Carried = *run.Ran, run.Totals.Tests-run.Ran.Tests
	}
	for _, p := range run.Projects[:min(len(run.Projects), MaxListedProjects)] {
		s.Projects = append(s.Projects, p.Name)
	}
	files := map[string]bool{}
	for _, spec := range run.Specs {
		files[spec.Path] = true
		s.Partial = s.Partial || spec.NotRunReason != ""
	}
	s.Specs = len(files)
	s.Partial = s.Partial || run.Shards != nil && len(run.Shards.Missing) > 0 || slices.ContainsFunc(r.Coverage, func(n CoverageNote) bool {
		return n.Reason == SkipOnlyFailures && (n.Framework == "" || n.Framework == run.Framework)
	})
	return s
}

func tagsOf(tests []E2ETest) []string {
	count := map[string]int{}
	for _, t := range tests {
		for _, tag := range t.Tags {
			count[tag]++
		}
	}
	tags := slices.SortedFunc(maps.Keys(count), func(a, b string) int { return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a, b)) })
	tags = tags[:min(len(tags), MaxListedTags)]
	slices.Sort(tags)
	return tags
}

// Result returns one test as a point of its history.
func (r E2ERecord) Result(t E2ETest) E2EResult {
	return E2EResult{
		RunID: r.Ref.ID, RunAttempt: r.Ref.Attempt, RunNumber: r.RunNumber, Workflow: r.Workflow, Branch: r.Branch, SHA: r.SHA, At: r.At,
		Outcome: t.Outcome, DurationMS: t.DurationMS, Retries: t.Retries,
	}
}

// E2ETestName is what tells one test from another, with its tags; ID is computed from all but them, and everything else is untrusted text.
type E2ETestName struct {
	ID        string   `json:"id"`
	Spec      string   `json:"spec"`
	Project   string   `json:"project"`
	TitlePath []string `json:"title_path"`
	Tags      []string `json:"tags,omitempty"`
}

// E2ETestFact is one stored test result joined with its run, the row every ranking is computed from; the facts of one test share Test.
type E2ETestFact struct {
	Framework string
	RefClass  string
	Test      *E2ETestName
	Result    E2EResult
	// KeptFailure says that a machine which did not run the test again failed it earlier, so a pass in Result does not contradict that failure.
	KeptFailure bool
}

// E2EWindow selects stored runs of one repository, newest first; zero times and empty strings or lists do not filter.
// Runs caps the run attempts, Tests keeps only these test ids in E2EFacts, and Whole gives there the result of the whole suite, also what an attempt kept.
// Framework keeps one tool; Project and Tag keep the runs of a tool that have it, and in E2EFacts only the tests with it.
type E2EWindow struct {
	Since     time.Time
	Until     time.Time
	Workflow  string
	RefClass  string
	Branch    string
	SHA       string
	Actor     string
	OS        string
	Framework string
	Project   string
	Tag       string
	Tests     []string
	Runs      int
	Whole     bool
}

// OfRun reports whether the window has the run attempt of the row, whatever its tool is.
func (w E2EWindow) OfRun(r E2ERunSummary) bool {
	return (w.Since.IsZero() || !r.At.Before(w.Since)) && (w.Until.IsZero() || r.At.Before(w.Until)) &&
		(w.Workflow == "" || strings.EqualFold(w.Workflow, r.Workflow)) && (w.RefClass == "" || w.RefClass == r.RefClass) &&
		(w.Branch == "" || w.Branch == r.Branch) && (w.SHA == "" || w.SHA == r.SHA) &&
		(w.Actor == "" || strings.EqualFold(w.Actor, r.Actor)) && (w.OS == "" || slices.Contains(r.OS, w.OS))
}

// OfTool reports whether the window has the tool of the row, with the project and the tag it asks for.
func (w E2EWindow) OfTool(r E2ERunSummary) bool {
	return (w.Framework == "" || w.Framework == r.Framework) && (w.Project == "" || slices.Contains(r.Projects, w.Project)) && (w.Tag == "" || slices.Contains(r.Tags, w.Tag))
}

// OfTest reports whether the window has a test with this project and these tags.
func (w E2EWindow) OfTest(project string, tags []string) bool {
	return (w.Project == "" || w.Project == project) && (w.Tag == "" || slices.Contains(tags, w.Tag))
}

// E2EStore keeps end-to-end results; PutE2E replaces everything stored for the run attempt, so a repeated read is idempotent.
// The flag of E2ERuns and E2EFacts says that older runs of the window were left out.
type E2EStore interface {
	PutE2E(ctx context.Context, rec E2ERecord) error
	E2ERun(ctx context.Context, ref RunRef) (E2ERunReport, bool, error)
	E2ETest(ctx context.Context, ref RunRef, testID string) (E2ETestDetail, bool, error)
	E2EAttempts(ctx context.Context, ref RunRef) ([]E2ETestDetail, error)
	E2EMedia(ctx context.Context, ref RunRef, mediaID string) (E2EMedia, bool, error)
	E2ERuns(ctx context.Context, repo string, w E2EWindow) ([]E2ERunSummary, bool, error)
	E2EFailures(ctx context.Context, repo string, w E2EWindow) ([]E2ERunFailures, bool, error)
	E2EFacts(ctx context.Context, repo string, w E2EWindow) ([]E2ETestFact, bool, error)
	PruneE2E(ctx context.Context, before time.Time) (int, error)
}

// ArtifactFile is an artifact opened for random reads; Close frees what backs it.
type ArtifactFile interface {
	io.ReaderAt
	io.Closer
	Size() int64
}

// E2ESource reads the end-to-end reports of a run attempt from its artifacts and opens an artifact for ranged reads.
type E2ESource interface {
	E2EReport(ctx context.Context, run Run, globs []string) (E2ERecord, error)
	OpenArtifact(ctx context.Context, repo string, artifactID, size int64) (ArtifactFile, error)
}
