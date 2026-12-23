package core

import (
	"context"
	"regexp"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/retrieval"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// AIOptions carries the operator `ai` block, the per-tenant settings store and, when the assistant is on, its providers and conversation store.
type AIOptions struct {
	Operator  policy.Operator
	Store     policy.Store
	Providers *provider.Set
	Chats     conv.Store
	Retrieval *retrieval.Searcher
}

// Assistant reports whether the AI assistant is enabled and has its providers and chat store.
func (a AIOptions) Assistant() bool {
	return a.Operator.Enabled && a.Providers != nil && a.Chats != nil
}

// MaxClaimLen caps the length of identity claims accepted from a provider.
const MaxClaimLen = 256

// EnvName matches a valid environment variable name.
var EnvName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// Hub is what the server needs from the live poller; *live.Poller satisfies it.
type Hub interface {
	Runs(repo string) []model.RunSummary
	View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error)
	Subscribe(repo string, id int64) (<-chan model.Event, func())
	Ingest(ref model.RunRef, samples []model.Sample) error
	Touch(repo string, id int64)
}

// Lister is the optional part of a Hub that gives the runs for the answer under ctx, and may ask GitHub behind that answer for newer ones.
type Lister interface {
	List(ctx context.Context, repo string) []model.RunSummary
}

// FirstReader is the optional part of a Hub that lists a repository for the first time when somebody asks for its runs: AwaitRuns waits for that, for all repos beside each other and as long as the answer under ctx may.
// Unread says why the runs of one are still not known, as RepoCard.Unread does, and when to ask again, the zero time where that would end the same.
type FirstReader interface {
	AwaitRuns(ctx context.Context, repos []string)
	Unread(repo string) (why string, again time.Time)
}

// Lender is the optional part of a Hub that lends the runs it holds: List without a copy, for a reader over many repositories that changes nothing in them.
// With full the list is as long as it may get, so that older runs may be missing.
type Lender interface {
	Lend(ctx context.Context, repo string) (rows []model.RunSummary, full bool)
}

// Coverer is the optional part of a Hub that says whether its list of a repository holds every run created since a time, so nobody has to ask how many there were.
type Coverer interface {
	Covers(repo string, since time.Time) bool
}

// RunRefresher is the optional part of a Hub that reads one run again because a person asked.
type RunRefresher interface {
	RefreshRun(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error)
}

// Pacer is the optional part of a Hub that says in how long a page that shows one run should ask for it again.
type Pacer interface {
	NextLook(repo string, id int64, attempt int) time.Duration
}

// PullWatcher is the optional part of a Hub that paces the looks of a page at one pull request and takes in the runs they read.
type PullWatcher interface {
	LookAtPull(ctx context.Context, repo string, number int, ask func(ctx context.Context) (model.PRLook, error)) (time.Duration, error)
}

// ListWatcher is the optional part of a Hub that lists the runs of a repository again while a page shows them, one of shown lists; GoesOn says whether one of them goes on.
type ListWatcher interface {
	GoesOn(repo string) bool
	LookAtList(repo string, shown int) time.Duration
}

// Glancer is the optional part of a Hub that looks at one run for those who follow it, asking GitHub only when what is known is older than fresh.
type Glancer interface {
	Glance(ctx context.Context, repo string, id int64, held model.Glimpse, fresh time.Duration) (model.Glimpse, error)
}

// TestHub is the optional part of a Hub that keeps the live per-test state pushed by samplers; *live.Poller satisfies it.
type TestHub interface {
	IngestTests(ref model.RunRef, b model.TestBatch) error
	RunTests(ref model.RunRef) []model.JobTests
}

// Modes of the server.
const (
	// ModeLocal runs the server for one local user without team authentication.
	ModeLocal = "local"
	// ModeServer runs the server for a team with authenticated users.
	ModeServer = "server"
)

// Discard is a writer that drops everything.
type Discard struct{}

// Write discards p and reports it as fully written.
func (Discard) Write(p []byte) (int, error) { return len(p), nil }

// StateTimeout bounds one shared-state call.
const StateTimeout = 5 * time.Second

// RepoReader reads the GitHub API with one user token; *github.Client satisfies it.
type RepoReader interface {
	GetJSON(ctx context.Context, path string, v any) error
}
