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
