package e2ereport

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestWhatAnExtensionReadIsTheReportOfATool(t *testing.T) {
	t.Parallel()
	source := model.SourceExtension + "robot"
	a := &Artifact{ID: 1, Name: "robot-results"}
	a.Extend("output.xml", []model.TestCase{
		{Name: "Pays › with a card", Suite: "Checkout", File: "/home/runner/work/shop/shop/tests/checkout.robot", DurationS: 1.5, Status: model.TestFailed, Source: source, Message: "\x1b[31mExpected 3\x1b[0m but got 4\n    at checkout.robot:12"},
		{Name: "Adds a product", Suite: "Cart", DurationS: 0.25, Status: model.TestPassed, Source: source},
		{Name: "Removes a product", Suite: "Cart", Status: model.TestSkipped, Source: source},
		{Name: "Keeps the cart", Suite: "Cart", Status: model.TestPassed, Flaky: true, Source: source},
		{Name: "Clears the cart", Suite: "Cart", Project: "staging", Status: model.TestError, Source: source},
	})
	a.Extend("again.xml", []model.TestCase{{Name: "Adds a product", Suite: "Cart", DurationS: 0.25, Status: model.TestPassed, Source: source}})
	a.Extend("empty.xml", nil)
	runs, notes := Build("o/r#1#1", []*Artifact{a})
	if len(runs) != 1 || runs[0].Run.Framework != "robot" || runs[0].Run.Source != model.E2ESourceExtension || len(a.Reports) != 2 {
		t.Fatalf("%d reports, runs %+v, notes %+v", len(a.Reports), runs, notes)
	}
	if n := runs[0].Run.Totals; n.Tests != 5 || n.Passed != 1 || n.Failed != 2 || n.Skipped != 1 || n.Flaky == nil || *n.Flaky != 1 {
		t.Errorf("totals = %+v", n)
	}
	byName := map[string]model.E2ETestRecord{}
	for _, r := range runs[0].Tests {
		byName[strings.Join(r.Test.TitlePath, " / ")] = r
	}
	paid := byName["Checkout / Pays / with a card"]
	if paid.Test.Spec != "tests/checkout.robot" || paid.Test.DurationMS == nil || *paid.Test.DurationMS != 1500 || len(paid.Attempts) != 1 || len(paid.Attempts[0].Errors) != 1 {
		t.Fatalf("the failed test: %+v of %v", paid, slices.Collect(maps.Keys(byName)))
	}
	if e := paid.Attempts[0].Errors[0]; e.Message != "Expected 3 but got 4" || !strings.Contains(e.Stack, "checkout.robot:12") {
		t.Errorf("error = %+v", e)
	}
	if r := byName["Keeps the cart"]; r.Test.Outcome != model.E2EFlaky || len(r.Attempts) != 2 || r.Test.Spec != "Cart" {
		t.Errorf("the flaky test: %+v", r)
	}
	if r := byName["Clears the cart"]; r.Test.Outcome != model.E2EFailed || r.Test.Project != "staging" {
		t.Errorf("the test that stopped: %+v", r)
	}
}
