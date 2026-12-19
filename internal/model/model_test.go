package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSampleStepIsOptionalOnTheWire(t *testing.T) {
	t.Parallel()
	var old Sample
	if err := json.Unmarshal([]byte(`{"job_id":1,"seq":2,"cpu_pct":3}`), &old); err != nil || old.Step != "" {
		t.Fatalf("old payload: step=%q err=%v", old.Step, err)
	}
	b, err := json.Marshal(old)
	if err != nil || strings.Contains(string(b), `"step"`) {
		t.Fatalf("empty step must be omitted: %s %v", b, err)
	}
	var marked Sample
	if err := json.Unmarshal([]byte(`{"job_id":1,"step":"Build"}`), &marked); err != nil || marked.Step != "Build" {
		t.Fatalf("marked payload: step=%q err=%v", marked.Step, err)
	}
}

func TestSeverityRankOrdersInfoToCritical(t *testing.T) {
	t.Parallel()
	order := []string{SeverityInfo, SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical}
	for i := 1; i < len(order); i++ {
		if SeverityRank(order[i]) <= SeverityRank(order[i-1]) {
			t.Fatalf("%s must outrank %s", order[i], order[i-1])
		}
	}
	if SeverityRank("") != 0 || SeverityRank("nope") != 0 {
		t.Fatal("unknown severity must rank 0")
	}
}

func TestJobKeyFoldsMatrixAndShardExpansions(t *testing.T) {
	t.Parallel()
	cases := []struct {
		job  Job
		want string
	}{
		{Job{Name: "build"}, "build"},
		{Job{Name: "build (ubuntu, 18)"}, "build"},
		{Job{Name: "test (linux, 3)", Group: "test (linux)", Index: 3}, "test"},
		{Job{Name: "deploy / publish"}, "deploy / publish"},
		{Job{Name: " (odd)"}, "(odd)"},
		{Job{}, ""},
	}
	for _, c := range cases {
		if got := JobKey(c.job); got != c.want {
			t.Errorf("JobKey(%+v) = %q, want %q", c.job, got, c.want)
		}
	}
}
