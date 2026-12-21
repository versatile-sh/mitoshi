package model

import (
	"context"
	"strings"
	"time"
)

// MaxQuarantineReason caps the reason an admin gives when quarantining a test.
const MaxQuarantineReason = 500

// QuarantineEntry is one test an admin set aside: its failures are reported apart and never count as regressions.
type QuarantineEntry struct {
	Repo   string    `json:"repo"`
	Suite  string    `json:"suite"`
	Name   string    `json:"name"`
	File   string    `json:"file,omitempty"`
	Reason string    `json:"reason,omitempty"`
	Actor  string    `json:"actor"`
	At     time.Time `json:"at"`
}

// Key identifies the test inside its repository.
func (q QuarantineEntry) Key() string { return q.Suite + "\x00" + q.Name }

// Matches reports whether a failure that names test (a log line or a JUnit name) is the quarantined test.
func (q QuarantineEntry) Matches(test string) bool {
	if test == "" || q.Name == "" {
		return false
	}
	if test == q.Name || strings.HasPrefix(test, q.Name+"/") {
		return true
	}
	if q.Suite == "" {
		return false
	}
	for _, sep := range []string{".", "/", "::", " "} {
		if test == q.Suite+sep+q.Name {
			return true
		}
	}
	return false
}

// QuarantineStore keeps the quarantined tests per repository; every adapter of the store provides it.
// PutQuarantine returns false when the test was already quarantined and keeps the first entry; DeleteQuarantine returns false when nothing was quarantined.
type QuarantineStore interface {
	ListQuarantine(ctx context.Context, repo string) ([]QuarantineEntry, error)
	PutQuarantine(ctx context.Context, e QuarantineEntry) (bool, error)
	DeleteQuarantine(ctx context.Context, repo, suite, name string) (bool, error)
}

// FlakyTest ranks one test that failed and passed on the same commit.
// Flips counts the commits that flipped out of SHAs commits observed, FlipRate is their ratio and LastFlip the time of the newest flip.
type FlakyTest struct {
	Repo        string           `json:"repo"`
	Workflow    string           `json:"workflow"`
	Suite       string           `json:"suite"`
	Project     string           `json:"project,omitempty"`
	Name        string           `json:"name"`
	File        string           `json:"file,omitempty"`
	Runs        int              `json:"runs"`
	SHAs        int              `json:"shas"`
	Flips       int              `json:"flips"`
	FlipRate    float64          `json:"flip_rate"`
	LastSeen    time.Time        `json:"last_seen"`
	LastFlip    time.Time        `json:"last_flip"`
	Quarantined bool             `json:"quarantined"`
	Quarantine  *QuarantineEntry `json:"quarantine,omitempty"`
}

// FlakyReport is the answer of GET /api/flaky: the flakiest tests, then the quarantined ones with their latest numbers.
type FlakyReport struct {
	Tests       []FlakyTest   `json:"tests"`
	Quarantined []FlakyTest   `json:"quarantined"`
	Coverage    TestsCoverage `json:"coverage"`
}

// FlakyObservation is one run's outcome of one test; Flip marks a run whose commit both failed and passed.
type FlakyObservation struct {
	RunID    int64      `json:"run_id"`
	Attempt  int        `json:"attempt"`
	Project  string     `json:"project,omitempty"`
	SHA      string     `json:"sha,omitempty"`
	Workflow string     `json:"workflow"`
	Branch   string     `json:"branch,omitempty"`
	At       time.Time  `json:"at"`
	Status   TestStatus `json:"status"`
	Flip     bool       `json:"flip"`
}

// FlakyHistory is the answer of GET /api/flaky/history: every observation of one test, newest first.
type FlakyHistory struct {
	Repo         string             `json:"repo"`
	Suite        string             `json:"suite"`
	Project      string             `json:"project,omitempty"`
	Name         string             `json:"name"`
	Observations []FlakyObservation `json:"observations"`
	Quarantine   *QuarantineEntry   `json:"quarantine,omitempty"`
	Coverage     TestsCoverage      `json:"coverage"`
}
