package model

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

func check(name string, s Status, c Conclusion, required bool) Check {
	return Check{Name: name, Status: s, Conclusion: c, Required: required}
}

func TestRollupCounts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		checks []Check
		want   CheckRollup
	}{
		{"none", nil, CheckRollup{State: RollupNeutral, RequiredFailing: []string{}}},
		{"all green", []Check{
			check("a", StatusCompleted, ConclusionSuccess, false), check("b", StatusCompleted, ConclusionSuccess, true),
		}, CheckRollup{Total: 2, Success: 2, State: RollupSuccess, RequiredFailing: []string{}}},
		{"failure wins over running", []Check{
			check("a", StatusCompleted, ConclusionFailure, true), check("b", StatusInProgress, "", false),
			check("c", StatusCompleted, ConclusionSuccess, false),
		}, CheckRollup{Total: 3, Success: 1, Failure: 1, Running: 1, State: RollupFailure, RequiredFailing: []string{"a"}}},
		{"running wins over queued", []Check{
			check("a", StatusInProgress, "", false), check("b", StatusQueued, "", false), check("c", StatusWaiting, "", false),
		}, CheckRollup{Total: 3, Running: 1, Queued: 2, State: RollupRunning, RequiredFailing: []string{}}},
		{"queued is pending", []Check{check("a", StatusQueued, "", false), check("b", StatusCompleted, ConclusionSuccess, false)},
			CheckRollup{Total: 2, Success: 1, Queued: 1, State: RollupPending, RequiredFailing: []string{}}},
		{"skipped and cancelled only is neutral", []Check{
			check("a", StatusCompleted, ConclusionSkipped, false), check("b", StatusCompleted, ConclusionNeutral, false),
			check("c", StatusCompleted, ConclusionCancelled, false),
		}, CheckRollup{Total: 3, Skipped: 2, Cancelled: 1, State: RollupNeutral, RequiredFailing: []string{}}},
		{"timeout and action required fail, required sorted", []Check{
			check("z", StatusCompleted, ConclusionTimedOut, true), check("m", StatusCompleted, "action_required", true),
			check("opt", StatusCompleted, ConclusionFailure, false), check("c", StatusCompleted, ConclusionCancelled, true),
		}, CheckRollup{Total: 4, Failure: 3, Cancelled: 1, State: RollupFailure, RequiredFailing: []string{"c", "m", "z"}}},
		{"success with skipped is success", []Check{
			check("a", StatusCompleted, ConclusionSuccess, false), check("b", StatusCompleted, ConclusionSkipped, false),
		}, CheckRollup{Total: 2, Success: 1, Skipped: 1, State: RollupSuccess, RequiredFailing: []string{}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Rollup(tc.checks); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}

func TestTheRequiredCheckThatBrokeFirstIsNamedFirst(t *testing.T) {
	t.Parallel()
	at := func(minute int) *time.Time { return new(time.Date(2026, 12, 18, 15, minute, 0, 0, time.UTC)) }
	red := func(name string, ended *time.Time) Check {
		c := check(name, StatusCompleted, ConclusionFailure, true)
		c.CompletedAt = ended
		return c
	}
	got := Rollup([]Check{red("All checks", at(54)), red("Unknown", nil), red("Browser tests", at(53)), red("API tests", at(54))}).RequiredFailing
	if want := []string{"Browser tests", "API tests", "All checks", "Unknown"}; !slices.Equal(got, want) {
		t.Fatalf("failing = %q, want %q", got, want)
	}
}

func TestMarkRequired(t *testing.T) {
	t.Parallel()
	cs := []Check{{Name: "a"}, {Name: "b"}, {Name: "c", Required: true}}
	MarkRequired(cs, []string{"b"})
	if cs[0].Required || !cs[1].Required || cs[2].Required {
		t.Fatalf("flags = %+v", cs)
	}
}
