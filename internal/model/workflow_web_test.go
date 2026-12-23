package model

import (
	"encoding/json"
	"os"
	"testing"
)

func TestARunHasTheSameWorkflowNameHereAsInTheDashboard(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/lib/workflow.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]string
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 10 {
		t.Fatalf("%d cases", len(cases))
	}
	for name, want := range cases {
		if got := WorkflowOf(name); got != want {
			t.Errorf("WorkflowOf(%q) = %q, the dashboard shows %q", name, got, want)
		}
		if update := UpdateOf(name); (update != "") != (want != name) {
			t.Errorf("UpdateOf(%q) = %q", name, update)
		}
	}
}

func TestUpdateOfSaysWhatDependabotChanges(t *testing.T) {
	for name, want := range map[string]string{
		"npm_and_yarn in /docs, /examples/jest - Update #18107":     "/docs, /examples/jest",
		"npm_and_yarn in /examples/shared for glob - Update #18107": "/examples/shared for glob",
		"npm_and_yarn in /a - Update #1 - Update #2":                "/a - Update #1",
		"ci": "",
	} {
		if got := UpdateOf(name); got != want {
			t.Errorf("UpdateOf(%q) = %q, want %q", name, got, want)
		}
	}
}
