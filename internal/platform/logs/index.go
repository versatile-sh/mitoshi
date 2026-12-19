package logs

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
)

// Record points a job to its stored log.
type Record struct {
	Ref          model.RunRef
	JobID        int64
	BlobKey      string
	Size         int64
	SkippedLines int
	Truncated    bool
	Indexed      bool
	StoredAt     time.Time
}

// Put is everything one transaction writes for a job log: the blob reference, the job record and the lines to index.
type Put struct {
	Ref          model.RunRef
	Workflow     string
	JobID        int64
	Job          string
	Blob         blob.Ref
	SkippedLines int
	Truncated    bool
	Lines        []Line
	Indexed      bool
}

// JobKey names one job of a run in a repository.
type JobKey struct {
	Repo    string
	RunID   int64
	Attempt int
	JobID   int64
}

// Filter keeps a value when it matches one of Include (every value when Include is empty) and none of Exclude.
type Filter struct {
	Include []string
	Exclude []string
}

// Query selects indexed lines inside one tenant. Text goes through websearch_to_tsquery; Repo, Workflow, Job and Step match as lower-cased substrings, Level and Run exactly.
type Query struct {
	Tenant   string
	Repos    []string
	RunIDs   []int64
	Since    time.Time
	Until    time.Time
	Text     string
	Repo     Filter
	Workflow Filter
	Job      Filter
	Step     Filter
	Level    Filter
	Run      Filter
	Limit    int
}

// Index is the Postgres side of the job log store; every call stays inside one tenant.
type Index interface {
	PutJobLog(ctx context.Context, p Put) (bool, error)
	JobLog(ctx context.Context, ref model.RunRef, jobID int64) (Record, bool, error)
	IndexedJobs(ctx context.Context, tenant string, repos []string, runIDs []int64) (map[JobKey]bool, error)
	SearchLogs(ctx context.Context, q Query, fn func(model.LogLine) bool) error
}
