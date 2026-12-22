package config

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/delivery"
)

func TestTheFileNamesABudgetAndADeploy(t *testing.T) {
	t.Parallel()
	c, err := Parse("mitoshi.yaml", []byte(`cost:
  budget:
    monthly_usd: 120.5
    repos:
      acme/shop: 30
delivery:
  acme/shop: "workflow:Deploy to production"
  acme/api: environment:production
`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Budget("") != 120_500_000 || c.Budget("acme/shop") != 30_000_000 || c.Budget("acme/api") != 0 {
		t.Errorf("budget = %+v", c.MonthlyBudget)
	}
	if d, ok := c.DeliveryFor("acme/shop"); !ok || d != (delivery.Definition{Kind: delivery.ByWorkflow, Name: "Deploy to production"}) {
		t.Errorf("deploy = %+v, %v", d, ok)
	}
	if _, ok := c.DeliveryFor("acme/web"); ok {
		t.Error("a repository the file does not name has a deploy")
	}
	var none *Config
	if _, ok := none.DeliveryFor("acme/shop"); ok || none.Budget("") != 0 {
		t.Error("no file names something")
	}
}

func TestABudgetOrADeployThatMakesNoSenseIsRefusedWithItsLine(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"cost:\n  budget:\n    monthly_usd: -1\n":           "cost.budget.monthly_usd must be between 0 and",
		"cost:\n  budget:\n    monthly_usd: lots\n":         "must be a number",
		"cost:\n  budget:\n    weekly: 3\n":                 "weekly",
		"cost:\n  budget:\n    repos:\n      shop: 3\n":     "must be one repository",
		"delivery:\n  acme/shop: Deploy\n":                  "must be environment:NAME, workflow:NAME or branch:NAME",
		"delivery:\n  shop: workflow:Deploy\n":              "must be one repository",
		"delivery:\n  acme/shop: [\"workflow:Deploy\"]\n":   "must be text",
		"delivery:\n  acme/shop: \"environment:   \"\n":     "must be environment:NAME, workflow:NAME or branch:NAME",
		"cost:\n  budget:\n    repos:\n      a/b: 10000001": "must be between 0 and 10000000",
	} {
		if _, err := Parse("mitoshi.yaml", []byte(text), nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}

func TestTheSchemaKnowsTheBudgetAndTheDeploy(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../docs/config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if _, ok := schema.Properties["delivery"]; !ok || schema.Properties["cost"].Properties["budget"] == nil {
		t.Error("the schema lacks cost.budget or delivery")
	}
}
