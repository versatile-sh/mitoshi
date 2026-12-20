package config

import "testing"

func TestGitHubBudgetPercentIsReadAndBounded(t *testing.T) {
	t.Parallel()
	c, err := Parse("mitoshi.yaml", []byte("github:\n  budget_percent: 35\n"), nil)
	if err != nil || c.GitHub.BudgetPercent != 35 {
		t.Fatalf("budget = %d err = %v", c.GitHub.BudgetPercent, err)
	}
	c, err = Parse("mitoshi.yaml", []byte("repos: []\n"), nil)
	if err != nil || c.GitHub.BudgetPercent != 0 {
		t.Fatalf("default budget = %d err = %v", c.GitHub.BudgetPercent, err)
	}
	for name, src := range map[string]string{
		"zero":    "github:\n  budget_percent: 0\n",
		"over":    "github:\n  budget_percent: 101\n",
		"unknown": "github:\n  share: 20\n",
	} {
		if _, err := Parse("mitoshi.yaml", []byte(src), nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestGitHubActionsWriteIsOffByDefaultAndStrict(t *testing.T) {
	t.Parallel()
	c, err := Parse("mitoshi.yaml", []byte("repos: []\n"), nil)
	if err != nil || c.GitHub.Actions.Write {
		t.Fatalf("default write = %v err = %v", c.GitHub.Actions.Write, err)
	}
	if c.GitHub.Actions.Approve {
		t.Fatalf("approve is on by default")
	}
	c, err = Parse("mitoshi.yaml", []byte("github:\n  actions:\n    write: true\n    approve: true\n  budget_percent: 30\n"), nil)
	if err != nil || !c.GitHub.Actions.Write || !c.GitHub.Actions.Approve || c.GitHub.BudgetPercent != 30 {
		t.Fatalf("write = %v budget = %d err = %v", c.GitHub.Actions.Write, c.GitHub.BudgetPercent, err)
	}
	for name, src := range map[string]string{
		"not a bool": "github:\n  actions:\n    write: maybe\n",
		"unknown":    "github:\n  actions:\n    merge: true\n",
	} {
		if _, err := Parse("mitoshi.yaml", []byte(src), nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
