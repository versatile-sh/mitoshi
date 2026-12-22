package model

import (
	"encoding/json"
	"os"
	"testing"
)

func TestThePagesKnowEveryStack(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/features/e2e/stacks.json")
	if err != nil {
		t.Fatal(err)
	}
	var web map[string]struct {
		Name, Unit, Units string
		Browser           bool
	}
	if err := json.Unmarshal(raw, &web); err != nil {
		t.Fatal(err)
	}
	for _, s := range Stacks() {
		if w, ok := web[s.ID]; !ok || w.Name != s.Name || w.Unit != s.Unit || w.Units != s.Units || w.Browser != s.Browser {
			t.Errorf("web/src/features/e2e/stacks.json has %+v for %q, want %+v", w, s.ID, s)
		}
	}
	if len(web) != len(Stacks()) {
		t.Errorf("web/src/features/e2e/stacks.json has %d tools, want %d", len(web), len(Stacks()))
	}
}
