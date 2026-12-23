package model

import (
	"encoding/json"
	"os"
	"testing"
)

func TestARunHasTheSameNamesHereAsInTheDashboard(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/lib/workflow.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]*string
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 10 {
		t.Fatalf("%d cases", len(cases))
	}
	for name, update := range cases {
		workflow, words := name, ""
		if update != nil {
			workflow, words = "Dependabot", *update
		}
		if got := WorkflowOf(name); got != workflow {
			t.Errorf("WorkflowOf(%q) = %q, the dashboard shows %q", name, got, workflow)
		}
		if got := UpdateOf(name); got != words {
			t.Errorf("UpdateOf(%q) = %q, the dashboard shows %q", name, got, words)
		}
	}
}
