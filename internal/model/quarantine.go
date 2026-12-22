package model

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	// MaxQuarantineReason caps the reason somebody gives when quarantining a test.
	MaxQuarantineReason = 500
	// MaxQuarantineTerm is the longest a quarantine with an end may last.
	MaxQuarantineTerm = 366 * 24 * time.Hour
)

// ErrQuarantineFull reports a repository that has as many quarantined tests as a store keeps.
var ErrQuarantineFull = errors.New("the quarantine of the repository is full")

// QuarantineEntry is one test somebody set aside: its failures are shown and count for nothing until Until, or for good without it.
// Stack is a StackOf id, which tells a runner how to write the name; Expired is set in answers only.
type QuarantineEntry struct {
	Repo    string     `json:"repo"`
	Suite   string     `json:"suite"`
	Name    string     `json:"name"`
	File    string     `json:"file,omitempty"`
	Stack   string     `json:"stack,omitempty"`
	Reason  string     `json:"reason,omitempty"`
	Actor   string     `json:"actor"`
	At      time.Time  `json:"at"`
	Until   *time.Time `json:"until,omitempty"`
	Expired bool       `json:"expired,omitempty"`
}

// Key identifies the test inside its repository.
func (q QuarantineEntry) Key() string { return q.Suite + "\x00" + q.Name }

// Active reports whether the quarantine still holds at now.
func (q QuarantineEntry) Active(now time.Time) bool { return q.Until == nil || now.Before(*q.Until) }

// Holds reports whether the test of an answer is in quarantine now; false for a nil entry and an expired one.
func (q *QuarantineEntry) Holds() bool { return q != nil && !q.Expired }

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
	return TestKey("", test) == TestKey(q.Suite, q.Name)
}

// ActiveQuarantine returns the entries that still hold at now, in their order.
func ActiveQuarantine(entries []QuarantineEntry, now time.Time) []QuarantineEntry {
	out := make([]QuarantineEntry, 0, len(entries))
	for _, e := range entries {
		if e.Active(now) {
			out = append(out, e)
		}
	}
	return out
}

// QuarantineStore keeps the quarantined tests per repository; every adapter of the store provides it.
// PutQuarantine replaces the entry of a test that is there already, except its At, and returns false then, or ErrQuarantineFull when there is no room.
// DeleteQuarantine returns false when there was none.
type QuarantineStore interface {
	ListQuarantine(ctx context.Context, repo string) ([]QuarantineEntry, error)
	PutQuarantine(ctx context.Context, e QuarantineEntry) (bool, error)
	DeleteQuarantine(ctx context.Context, repo, suite, name string) (bool, error)
}

// Quarantine finds the quarantined tests of one repository by the names that any report format gives them. The zero value has none.
type Quarantine struct {
	entries map[string]*QuarantineEntry
}

// NewQuarantine indexes the entries, with Expired set on the ones that ended before now; an entry that still holds comes before an expired one.
func NewQuarantine(entries []QuarantineEntry, now time.Time) Quarantine {
	q := Quarantine{entries: make(map[string]*QuarantineEntry, len(entries))}
	for i := range entries {
		e := entries[i]
		e.Expired = !e.Active(now)
		keys := []string{TestKey(e.Suite, e.Name)}
		if e.File != "" {
			keys = append(keys, TestKey(e.File, e.Name), TestKey(e.File, e.Suite, e.Name))
		}
		for _, k := range keys {
			if have := q.entries[k]; have == nil || have.Expired && !e.Expired {
				q.entries[k] = &e
			}
		}
	}
	return q
}

// Find returns the entry that names the test or a test it is a part of, or nil. The name may join titles with " › " and subtests with "/".
func (q Quarantine) Find(suite, name string) *QuarantineEntry {
	if len(q.entries) == 0 {
		return nil
	}
	for {
		if e := q.entries[TestKey(suite, name)]; e != nil {
			return e
		}
		cut := max(strings.LastIndexByte(name, '/'), strings.LastIndex(name, " › "))
		if cut <= 0 {
			return nil
		}
		name = name[:cut]
	}
}

// Of returns the entry of one test of a report, or nil.
func (q Quarantine) Of(spec string, titles []string) *QuarantineEntry {
	if len(q.entries) == 0 {
		return nil
	}
	return q.Find(spec, strings.Join(titles, " › "))
}

// Mark sets the entry of every test that has one.
func (q Quarantine) Mark(tests []*E2ETest) {
	if len(q.entries) == 0 {
		return
	}
	for _, t := range tests {
		t.Quarantine = q.Of(t.Spec, t.TitlePath)
	}
}
