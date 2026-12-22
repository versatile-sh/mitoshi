package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTrimResultsDropsTheOldestAndKeepsWhatMatters(t *testing.T) {
	t.Parallel()
	list := func() []TestResult {
		return []TestResult{
			{Pkg: "spec", Outcome: OutcomePass}, {Pkg: "spec", Name: "a", Outcome: OutcomePass}, {Pkg: "spec", Name: "b", Outcome: OutcomeFail},
			{Pkg: "spec", Name: "c", Outcome: OutcomeSkip}, {Pkg: "spec", Name: "d", Outcome: OutcomePass},
		}
	}
	tests := []struct {
		name    string
		limit   int
		suite   bool
		want    string
		dropped int
	}{
		{"all fit", 5, false, " a b c d", 0},
		{"the oldest pass goes first", 4, false, "a b c d", 1},
		{"a spec file of a suite stays", 4, true, " b c d", 1},
		{"only what stays longest is left", 2, true, " b", 3},
		{"then the oldest of those goes", 1, true, "b", 4},
		{"nothing", 0, true, "", 5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, dropped := TrimResults(list(), tc.limit, tc.suite)
			names := make([]string, 0, len(got))
			for _, r := range got {
				names = append(names, r.Name)
			}
			if s := strings.Join(names, " "); s != tc.want || dropped != tc.dropped {
				t.Fatalf("%q, %d dropped; want %q, %d", s, dropped, tc.want, tc.dropped)
			}
		})
	}
}

func TestAReportTellsARunThatGoesFromOneThatEnded(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		machines []E2EMachine
		want     bool
	}{
		"going, and no machine reported yet": {[]E2EMachine{}, true},
		"ended":                              {nil, false},
	} {
		body, err := json.Marshal(E2ERunReport{Machines: tc.machines})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(body), `"machines":[]`); got != tc.want || strings.Contains(string(body), "machines") != tc.want {
			t.Errorf("%s: %s", name, body)
		}
	}
}
