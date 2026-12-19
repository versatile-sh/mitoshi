package model

import (
	"strings"
	"sync"
)

// Ref classes of a run: where its code came from.
const (
	RefDefault = "default"
	RefPR      = "pr"
	RefOther   = "other"
)

var assumedDefaults = map[string]bool{"main": true, "master": true, "trunk": true}

// RefClass says whether a run built the default branch, a pull request or anything else.
// Pull request and merge queue events are pr, scheduled runs are default, and with no known default branch main, master and trunk count.
func RefClass(event, branch, defaultBranch string) string {
	switch event {
	case "pull_request", "pull_request_target", "pull_request_review", "pull_request_review_comment", "merge_group":
		return RefPR
	case "schedule":
		return RefDefault
	}
	if defaultBranch != "" {
		if branch == defaultBranch {
			return RefDefault
		}
		return RefOther
	}
	if assumedDefaults[strings.ToLower(branch)] {
		return RefDefault
	}
	return RefOther
}

// RefClassOf classifies run against the default branch of its repository; defaultBranch may be empty.
func RefClassOf(run Run, defaultBranch string) string {
	return RefClass(run.Event, run.Branch, defaultBranch)
}

// ValidRefClass reports whether s is one of the three ref classes.
func ValidRefClass(s string) bool { return s == RefDefault || s == RefPR || s == RefOther }

// BranchBook remembers the default branch of each repository; the zero value is ready and safe for concurrent use.
type BranchBook struct {
	mu sync.RWMutex
	m  map[string]string
}

// Set records the default branch of repo; an empty branch is ignored.
func (b *BranchBook) Set(repo, branch string) {
	if b == nil || repo == "" || branch == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil {
		b.m = map[string]string{}
	}
	b.m[repo] = branch
}

// Get returns the default branch of repo, empty when it is not known yet.
func (b *BranchBook) Get(repo string) string {
	if b == nil {
		return ""
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.m[repo]
}
