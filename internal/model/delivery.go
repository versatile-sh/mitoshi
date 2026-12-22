package model

import (
	"context"
	"time"
)

// MergedPull is a merged pull request as delivery reads it. Files are the first paths it changed and FileCount how many there are.
type MergedPull struct {
	Number        int
	Title         string
	Author        string
	URL           string
	Base          string
	Head          string
	MergeSHA      string
	CreatedAt     time.Time
	MergedAt      time.Time
	FirstCommitAt *time.Time
	Files         []string
	FileCount     int
}

// DeployState is one status a deployment went through.
type DeployState struct {
	State string
	At    time.Time
}

// Deployment is one deployment as the repository host records it, with its statuses oldest first.
type Deployment struct {
	ID          int64
	Environment string
	SHA         string
	Ref         string
	URL         string
	CreatedAt   time.Time
	States      []DeployState
}

// DeliveryFacts is what a repository merged and deployed, newest first. PullsFrom and DeploymentsFrom say how far back each list reaches, zero when it is whole;
// DeploymentsUnread is set when the token may not read the deployments.
type DeliveryFacts struct {
	DefaultBranch     string
	Pulls             []MergedPull
	PullsFrom         time.Time
	Deployments       []Deployment
	DeploymentsFrom   time.Time
	DeploymentsUnread bool
}

// DeliverySource reads what a repository merged and deployed since a time; a Source may implement it.
type DeliverySource interface {
	DeliveryFacts(ctx context.Context, repo string, since time.Time) (DeliveryFacts, error)
}

// RunHistory is the runs of a repository since a time, newest first. Total counts them all, and From is how far back the listed ones reach, zero when none is missing.
type RunHistory struct {
	Runs  []Run
	Total int
	From  time.Time
}

// RunHistorySource lists the runs of a repository created since a time, up to a limit, and counts those of one UTC day; a Source may implement it.
type RunHistorySource interface {
	RunsSince(ctx context.Context, repo string, since time.Time, limit int) (RunHistory, error)
	RunsOn(ctx context.Context, repo string, day time.Time) (int, error)
}
