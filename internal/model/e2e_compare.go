package model

import (
	"context"
	"time"
)

// Why one tool of a comparison has no base.
const (
	E2ENoBaseRun      = "no_run"
	E2ENoBaseReport   = "no_report"
	E2ENoBaseUnread   = "unread"
	E2ENoBaseUnlisted = "not_listed"
	E2ENoBaseFormat   = "other_format"
)

// What else may hide tests of a run besides the reasons of its coverage notes: it is not over, a job or the tool was stopped, or the tool hit an
// error outside the tests. The last two need a run that did not succeed: a project of the base has no test here, or the whole tool no report.
const (
	E2EGapRunning = "still_running"
	E2EGapStopped = "stopped"
	E2EGapErrors  = "global_errors"
	E2EGapProject = "missing_project"
	E2EGapReport  = "no_report"
)

// E2EComparedTest is one test of a comparison: Outcome is empty when only the base has it, BaseOutcome when the base has no result of it.
// Added means that the base lacks it for certain, and Error is the text of its failure group, untrusted, empty when the caller may not read errors.
type E2EComparedTest struct {
	ID             string     `json:"id"`
	Spec           string     `json:"spec"`
	Project        string     `json:"project"`
	TitlePath      []string   `json:"title_path"`
	Outcome        E2EOutcome `json:"outcome,omitempty"`
	BaseOutcome    E2EOutcome `json:"base_outcome,omitempty"`
	DurationMS     *int64     `json:"duration_ms"`
	BaseDurationMS *int64     `json:"base_duration_ms"`
	Failure        string     `json:"failure,omitempty"`
	Broken         bool       `json:"broken,omitempty"`
	FlakyReasons   []string   `json:"flaky_reasons,omitempty"`
	Added          bool       `json:"added,omitempty"`
	SpecChanged    bool       `json:"spec_changed,omitempty"`
	FromAttempt    int        `json:"from_attempt,omitempty"`
	Error          string     `json:"error,omitempty"`

	Quarantine *QuarantineEntry `json:"quarantine,omitempty"`
}

// E2EDelta is one list of a comparison: Count is all of it and Tests its first rows.
// Partial means that there may be more, because a report lacks tests. A list that nobody can know is nil, never empty.
type E2EDelta struct {
	Count   int               `json:"count"`
	Partial bool              `json:"partial,omitempty"`
	Tests   []E2EComparedTest `json:"tests"`
}

// E2EFailedDelta splits the failed tests by their Failure state; Unknown failed here and has no earlier result. New and Known are nil when no failed
// test could be judged. Fixed failed in the base and passed here. Quarantined has the failed tests in quarantine, which are in no other list; nil without one.
type E2EFailedDelta struct {
	New         *E2EDelta `json:"new"`
	Known       *E2EDelta `json:"known"`
	Unknown     *E2EDelta `json:"unknown"`
	Fixed       *E2EDelta `json:"fixed"`
	Quarantined *E2EDelta `json:"quarantined,omitempty"`
}

// E2EFlakyDelta splits the flaky tests by what they did in the base; Unknown has no result there that can tell, as for a test that was added.
// Gone was flaky in the base and passed here at the first try, which proves nothing about the next run. Quarantined is as in E2EFailedDelta.
type E2EFlakyDelta struct {
	New         *E2EDelta `json:"new"`
	Known       *E2EDelta `json:"known"`
	Unknown     *E2EDelta `json:"unknown"`
	Gone        *E2EDelta `json:"gone"`
	Quarantined *E2EDelta `json:"quarantined,omitempty"`
}

// E2EBase is the run a comparison was made with; Gaps names what may hide tests of it.
type E2EBase struct {
	RunID      int64     `json:"run_id"`
	RunAttempt int       `json:"run_attempt"`
	RunNumber  int       `json:"run_number,omitempty"`
	SHA        string    `json:"sha"`
	At         time.Time `json:"at"`
	DurationMS *int64    `json:"duration_ms"`
	Totals     E2ETotals `json:"totals"`
	Gaps       []string  `json:"gaps"`
}

// E2EToolComparison compares the tests of one tool. Base is nil when there is nothing to compare with: NoBase says why, and Looked how many
// earlier runs were looked at. Gaps names what may hide tests of this run; with no_report there are no totals and no lists to read.
type E2EToolComparison struct {
	Framework  string         `json:"framework"`
	Base       *E2EBase       `json:"base"`
	NoBase     string         `json:"no_base,omitempty"`
	Looked     int            `json:"looked,omitempty"`
	Gaps       []string       `json:"gaps"`
	DurationMS *int64         `json:"duration_ms"`
	Totals     E2ETotals      `json:"totals"`
	Failed     E2EFailedDelta `json:"failed"`
	Flaky      E2EFlakyDelta  `json:"flaky"`
	Added      *E2EDelta      `json:"added"`
	Removed    *E2EDelta      `json:"removed"`
	Changed    *E2EDelta      `json:"changed"`
}

// Lists returns every list of the comparison that is known.
func (c E2EToolComparison) Lists() []*E2EDelta {
	var out []*E2EDelta
	for _, l := range []*E2EDelta{
		c.Failed.New, c.Failed.Known, c.Failed.Unknown, c.Failed.Fixed, c.Failed.Quarantined,
		c.Flaky.New, c.Flaky.Known, c.Flaky.Unknown, c.Flaky.Gone, c.Flaky.Quarantined, c.Added, c.Removed, c.Changed,
	} {
		if l != nil {
			out = append(out, l)
		}
	}
	return out
}

// E2EComparison is the answer of GET /api/run/e2e/compare: one entry per tool, empty when the run has no browser test report.
// Running says that the run is not over, BaseBranch is empty when nobody knows it and PullRequest is 0 for a run of none.
type E2EComparison struct {
	Repo          string              `json:"repo"`
	RunID         int64               `json:"run_id"`
	RunAttempt    int                 `json:"run_attempt"`
	RunNumber     int                 `json:"run_number,omitempty"`
	Workflow      string              `json:"workflow"`
	Running       bool                `json:"running"`
	BaseBranch    string              `json:"base_branch"`
	PullRequest   int                 `json:"pull_request,omitempty"`
	Runs          []E2EToolComparison `json:"runs"`
	Coverage      []CoverageNote      `json:"coverage"`
	CanReadDetail bool                `json:"can_read_detail"`
}

// E2EPullReport is the answer of GET /api/pr/e2e: a comparison for each run of the head commit that has browser tests, or whose workflow had them
// before. Reading counts the runs known to have such tests that are still being read, Looking the others, and NotRead the runs nobody looked into.
type E2EPullReport struct {
	Repo    string          `json:"repo"`
	Number  int             `json:"number"`
	SHA     string          `json:"sha"`
	Runs    []E2EComparison `json:"runs"`
	Reading int             `json:"reading"`
	Looking int             `json:"looking"`
	NotRead int             `json:"not_read"`
}

// NeverRan reports whether a run with this conclusion ended before a job of it did any work.
func NeverRan(c Conclusion) bool {
	return c == ConclusionSkipped || c == "action_required" || c == "startup_failure" || c == "stale"
}

// RunPull is the pull request a run was made for and the branch it goes into.
type RunPull struct {
	Number int
	Base   string
}

// E2EBaseSource finds what a run is compared with. PullOfRun is false for a run of no pull request, RunsBefore lists the completed runs of the
// same workflow on branch that started before run, newest first, RunsOf the runs of a commit, and whole is false when the files were cut.
type E2EBaseSource interface {
	DefaultBranch(ctx context.Context, repo string) (string, error)
	PullOfRun(ctx context.Context, run Run) (RunPull, bool, error)
	RunsBefore(ctx context.Context, run Run, branch string) ([]Run, error)
	RunsOf(ctx context.Context, repo, sha string) ([]Run, error)
	ChangedFiles(ctx context.Context, repo string, pull int) (paths []string, whole bool, err error)
}
