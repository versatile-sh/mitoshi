package model

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// Pull request states.
const (
	PRStateOpen   = "open"
	PRStateClosed = "closed"
	PRStateMerged = "merged"
)

// ReviewNone is the review decision of a pull request that no rule asks a review of.
const ReviewNone = "NONE"

// Check rollup states.
const (
	RollupSuccess = "success"
	RollupFailure = "failure"
	RollupRunning = "running"
	RollupPending = "pending"
	RollupNeutral = "neutral"
	RollupUnknown = "unknown"
)

// CheckRollup counts the check runs of one commit and summarizes them in State.
type CheckRollup struct {
	Total           int      `json:"total"`
	Success         int      `json:"success"`
	Failure         int      `json:"failure"`
	Running         int      `json:"running"`
	Queued          int      `json:"queued"`
	Skipped         int      `json:"skipped"`
	Cancelled       int      `json:"cancelled"`
	State           string   `json:"state"`
	RequiredFailing []string `json:"required_failing"`
}

// PRSummary is one pull request with the rollup of the checks on its head commit. ReviewDecision and Mergeable are the
// words of GitHub, empty when it was not asked for them.
type PRSummary struct {
	Repo           string      `json:"repo"`
	Number         int         `json:"number"`
	Title          string      `json:"title"`
	Author         string      `json:"author"`
	Branch         string      `json:"branch"`
	Base           string      `json:"base"`
	State          string      `json:"state"`
	Draft          bool        `json:"draft"`
	URL            string      `json:"url"`
	CreatedAt      *time.Time  `json:"created_at,omitempty"`
	UpdatedAt      time.Time   `json:"updated_at"`
	HeadSHA        string      `json:"head_sha"`
	Checks         CheckRollup `json:"checks"`
	ReviewDecision string      `json:"review_decision,omitempty"`
	Mergeable      string      `json:"mergeable,omitempty"`
}

// Check is one check run; the jobs of Actions runs are check runs.
type Check struct {
	ID               int64      `json:"id"`
	Name             string     `json:"name"`
	App              string     `json:"app"`
	Status           Status     `json:"status"`
	Conclusion       Conclusion `json:"conclusion,omitempty"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	DurationS        float64    `json:"duration_s"`
	URL              string     `json:"url"`
	RunID            int64      `json:"run_id,omitempty"`
	JobID            int64      `json:"job_id,omitempty"`
	Required         bool       `json:"required"`
	AnnotationsCount int        `json:"annotations_count"`
}

// PRDetail is the body of GET /api/pr.
type PRDetail struct {
	PR     PRSummary    `json:"pr"`
	Runs   []RunSummary `json:"runs"`
	Checks []Check      `json:"checks"`
	Freshness
}

// TrendPoint is one completed run of a workflow with the durations of its jobs and steps.
type TrendPoint struct {
	RunID      int64              `json:"run_id"`
	CreatedAt  time.Time          `json:"created_at"`
	DurationS  float64            `json:"duration_s"`
	Conclusion Conclusion         `json:"conclusion"`
	Jobs       map[string]float64 `json:"jobs"`
	Steps      map[string]float64 `json:"steps"`
}

// SparkPoint is one run of a repository sparkline.
type SparkPoint struct {
	RunID      int64      `json:"run_id"`
	DurationS  float64    `json:"duration_s"`
	Conclusion Conclusion `json:"conclusion"`
}

// Repository health values of a RepoCard.
const (
	HealthOK      = "ok"
	HealthWarn    = "warn"
	HealthFailing = "failing"
	HealthUnknown = "unknown"
)

// RepoCard is one repository on the overview. SuccessRate7d is of the Settled7d runs that passed or failed in the last seven days.
type RepoCard struct {
	Repo          string       `json:"repo"`
	Provider      string       `json:"provider"`
	DefaultBranch string       `json:"default_branch"`
	Health        string       `json:"health"`
	Running       int          `json:"running"`
	Queued        int          `json:"queued"`
	Failed24h     int          `json:"failed_24h"`
	Runs          int          `json:"runs"`
	FailedRuns    int          `json:"failed_runs"`
	SuccessRate7d *float64     `json:"success_rate_7d"`
	Settled7d     int          `json:"settled_7d"`
	P50DurationS  *float64     `json:"p50_duration_s"`
	P50TrendPct   *float64     `json:"p50_trend_pct"`
	OpenPRs       int          `json:"open_prs"`
	LastRun       *RunSummary  `json:"last_run,omitempty"`
	Sparkline     []SparkPoint `json:"sparkline"`
	Unread        string       `json:"unread,omitempty"`

	Reason  *HealthReason `json:"reason,omitempty"`
	History *RepoHistory  `json:"history,omitempty"`
}

// The values of RepoCard.Unread: why a card with no run says nothing about its repository.
const (
	UnreadPending = "pending"
	UnreadPaused  = "paused"
	UnreadRefused = "refused"
)

// OverviewSummary aggregates the completed runs in the overview window across the visible repositories.
type OverviewSummary struct {
	QueueP50S *float64 `json:"queue_p50_s"`
	Runs      int      `json:"runs"`
	CostUSD   *float64 `json:"cost_usd"`
	CostRuns  int      `json:"cost_runs"`
}

// Overview is the body of GET /api/overview; Pending counts the repository cards still being completed in the background.
type Overview struct {
	Repos   []RepoCard      `json:"repos"`
	Summary OverviewSummary `json:"summary"`
	At      time.Time       `json:"at"`
	Pending int             `json:"pending,omitempty"`
	Window  *HistoryWindow  `json:"window,omitempty"`
}

// PRSource reads pull requests and their checks; every method is read-only.
type PRSource interface {
	PullRequests(ctx context.Context, repo, state string, limit int) ([]PRSummary, error)
	PullRequest(ctx context.Context, repo string, number int) (PRSummary, error)
	Checks(ctx context.Context, repo, sha, base string) ([]Check, error)
	OpenPRCount(ctx context.Context, repo string) (int, error)
	DefaultBranch(ctx context.Context, repo string) (string, error)
}

// PRDetailSource reads one pull request together with its checks in one pass.
type PRDetailSource interface {
	PullRequestDetail(ctx context.Context, repo string, number int) (PRSummary, []Check, error)
}

// PRLook is what one look at an open pull request found: whether anything changed since the look before, whether a check or a run of its latest commit
// goes on, and these runs when they changed.
type PRLook struct {
	Changed bool
	GoesOn  bool
	Runs    []Run
}

// PRLooker asks again only for what can have changed of a pull request that a page shows.
type PRLooker interface {
	LookAtPull(ctx context.Context, repo string, number int) (PRLook, error)
}

// PRPage is one page of pull requests, newest updated first; Next is the opaque cursor of the following page when HasMore.
type PRPage struct {
	PRs     []PRSummary `json:"prs"`
	HasMore bool        `json:"has_more"`
	Next    string      `json:"next,omitempty"`
	Freshness
}

// PRCounts is the number of open, closed (closed plus merged) and all pull requests of a repository.
type PRCounts struct {
	Open   int `json:"open"`
	Closed int `json:"closed"`
	All    int `json:"all"`
	Freshness
}

// PRPageSource reads one page of a repository's pull requests; an empty cursor reads the first page.
type PRPageSource interface {
	PullRequestsPage(ctx context.Context, repo, state string, limit int, cursor string) (PRPage, error)
}

// PRCountSource reads the real totals of a repository's pull requests in one upstream request.
type PRCountSource interface {
	PRCounts(ctx context.Context, repo string) (PRCounts, error)
}

// PRBatchResult is the pull requests of one repository from a batched read, or the error that repository hit.
type PRBatchResult struct {
	PRs     []PRSummary
	Next    string
	HasMore bool
	Err     error
}

// PRBatchSource reads the pull requests of many repositories in one upstream round trip.
type PRBatchSource interface {
	PullRequestsBatch(ctx context.Context, repos []string, state string, limit int) map[string]PRBatchResult
}

// CheckState classifies one check as success, failure, running, queued, skipped or cancelled.
func CheckState(c Check) string {
	switch c.Status {
	case StatusCompleted:
	case StatusInProgress:
		return "running"
	default:
		return "queued"
	}
	switch c.Conclusion {
	case ConclusionSuccess:
		return "success"
	case ConclusionFailure, ConclusionTimedOut, "action_required", "startup_failure":
		return "failure"
	case ConclusionCancelled:
		return "cancelled"
	}
	return "skipped"
}

// MarkRequired sets Required on every check whose name is in names.
func MarkRequired(checks []Check, names []string) {
	for i := range checks {
		checks[i].Required = slices.Contains(names, checks[i].Name)
	}
}

func endedFirst(a, b Check) int {
	switch {
	case a.CompletedAt != nil && b.CompletedAt != nil:
		return cmp.Or(a.CompletedAt.Compare(*b.CompletedAt), cmp.Compare(a.Name, b.Name))
	case a.CompletedAt != nil:
		return -1
	case b.CompletedAt != nil:
		return 1
	}
	return cmp.Compare(a.Name, b.Name)
}

// Rollup counts checks and derives the state: failure, running, pending, success, else neutral.
// The required ones that failed stand in the order they ended, so a check that only waited for another one comes after it.
func Rollup(checks []Check) CheckRollup {
	r := CheckRollup{Total: len(checks), RequiredFailing: []string{}}
	var red []Check
	for _, c := range checks {
		switch CheckState(c) {
		case "success":
			r.Success++
		case "failure":
			r.Failure++
			if c.Required {
				red = append(red, c)
			}
		case "running":
			r.Running++
		case "queued":
			r.Queued++
		case "cancelled":
			r.Cancelled++
			if c.Required {
				red = append(red, c)
			}
		default:
			r.Skipped++
		}
	}
	slices.SortStableFunc(red, endedFirst)
	for _, c := range red {
		r.RequiredFailing = append(r.RequiredFailing, c.Name)
	}
	switch {
	case r.Failure > 0:
		r.State = RollupFailure
	case r.Running > 0:
		r.State = RollupRunning
	case r.Queued > 0:
		r.State = RollupPending
	case r.Success > 0:
		r.State = RollupSuccess
	default:
		r.State = RollupNeutral
	}
	return r
}
