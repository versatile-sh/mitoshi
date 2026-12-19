package srvconfig

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func TestLoadedPolicyDoesNotMutateConfig(t *testing.T) {
	t.Parallel()
	c := Config{Policy: &rbac.Policy{Rules: []rbac.Rule{{ID: "r", Effect: "deny", Resource: rbac.ResourceMatch{Owners: []string{"ACME"}}}}}}
	if _, err := c.LoadedPolicy(); err != nil {
		t.Fatal(err)
	}
	if got := c.Policy.Rules[0].Resource.Owners[0]; got != "ACME" {
		t.Fatalf("config rule mutated to %q", got)
	}
}
