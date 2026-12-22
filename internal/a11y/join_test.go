package a11y

import (
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func button(name string) Node { return Node{Selector: ".x", Role: "button", Name: name} }

func TestJoinCountsAProblemOnceHoweverManyTestsMeetIt(t *testing.T) {
	t.Parallel()
	one, two := &model.UITest{ID: "1"}, &model.UITest{ID: "2"}
	contrast := func(nodes ...Node) Finding {
		return Finding{Rule: "color-contrast", Severity: model.A11ySerious, WCAG: []string{"1.4.3"}, Nodes: nodes}
	}
	label := Finding{Rule: "label", Severity: model.A11yCritical, Nodes: []Node{{Selector: "input"}}}
	scan, cut := Join([]Check{
		{Tool: "axe", View: "/cart", Test: one, Found: []Finding{contrast(button("Pay"), button("Pay"), button("Back"))}},
		{Tool: "axe", View: "/cart", Test: two, Found: []Finding{contrast(button("Pay")), label}},
		{Tool: "axe", View: "/help", Test: two},
		{Tool: "pa11y", View: "/down", Broken: true},
	})
	if cut != 0 || len(scan.Problems) != 3 || len(scan.Rules) != 2 || scan.Rules[0].ID != "label" {
		t.Fatalf("%d problems of %+v, %d left out", len(scan.Problems), scan.Rules, cut)
	}
	pay := scan.Problems[slices.IndexFunc(scan.Problems, func(p model.A11yProblem) bool { return p.Name == "Pay" })]
	if pay.Count != 2 || !slices.Equal(pay.Tests, []int{0, 1}) || scan.Rules[pay.Rule].ID != "color-contrast" {
		t.Errorf("the problem two tests met: %+v", pay)
	}
	if want := []model.WCAGCriterion{{Number: "1.4.3", Name: "Contrast (Minimum)", Level: "AA"}}; !slices.Equal(scan.Rules[1].WCAG, want) {
		t.Errorf("criteria %+v, want %+v", scan.Rules[1].WCAG, want)
	}
	want := []model.A11yCheck{{View: "/cart", Tool: "axe", Checks: 2}, {View: "/down", Tool: "pa11y", Checks: 1, Failed: 1}, {View: "/help", Tool: "axe", Checks: 1}}
	if !slices.Equal(scan.Checks, want) {
		t.Errorf("checks %+v, want %+v", scan.Checks, want)
	}
}

func TestJoinPrefersWhatTheToolIsSureAbout(t *testing.T) {
	t.Parallel()
	doubt := Finding{Rule: "color-contrast", Severity: model.A11ySerious, Review: true, Nodes: []Node{{Selector: ".x", Role: "link", Name: "Help", Message: "It may be too faint"}}}
	sure := Finding{Rule: "color-contrast", Severity: model.A11ySerious, Nodes: []Node{{Selector: ".y", Role: "link", Name: "Help", Message: "It is too faint"}}}
	for _, order := range [][]Finding{{doubt, sure}, {sure, doubt}} {
		scan, _ := Join([]Check{{Tool: "axe", View: "/", Found: order[:1]}, {Tool: "axe", View: "/", Found: order[1:]}})
		if p := scan.Problems[0]; len(scan.Problems) != 1 || p.Review || p.Message != "It is too faint" || p.Selector != ".y" {
			t.Errorf("problems = %+v", scan.Problems)
		}
	}
}

func TestJoinWithNoCheckIsNoAnswer(t *testing.T) {
	t.Parallel()
	if scan, cut := Join(nil); scan != nil || cut != 0 {
		t.Errorf("no check gave %+v and %d", scan, cut)
	}
}

func TestCompareTellsNewKnownAndFixed(t *testing.T) {
	t.Parallel()
	broken := func(view, name string) Check {
		return Check{Tool: "axe", View: view, Found: []Finding{{Rule: "button-name", Severity: model.A11yCritical, Nodes: []Node{button(name)}}}}
	}
	base, _ := Join([]Check{broken("/cart", "Pay"), broken("/cart", "Back"), broken("/gone", "Old")})
	here, _ := Join([]Check{broken("/cart", "Pay"), broken("/cart", "Add"), broken("/new", "First")})
	got := Compare(here, base)
	states := map[string]string{}
	for i, p := range here.Problems {
		states[p.Name] = got.States[i]
	}
	if states["Pay"] != model.UIKnown || states["Add"] != model.UINew || states["First"] != model.UIUnknown {
		t.Errorf("states %v", states)
	}
	if len(got.Fixed) != 1 || got.Fixed[0].Name != "Back" {
		t.Errorf("fixed %+v, want only the one on a view that was checked again", got.Fixed)
	}
	for _, s := range Compare(here, nil).States {
		if s != model.UIUnknown {
			t.Errorf("without a base a problem is %q", s)
		}
	}
}

func TestRankPutsTheWorstFirst(t *testing.T) {
	t.Parallel()
	list := []string{"", model.A11yNotice, model.A11yMinor, model.A11yCritical, model.A11yError, "odd", model.A11ySerious}
	slices.SortStableFunc(list, func(a, b string) int { return Rank(a) - Rank(b) })
	if want := []string{model.A11yCritical, model.A11ySerious, model.A11yError, model.A11yMinor, model.A11yNotice, "", "odd"}; !slices.Equal(list, want) {
		t.Errorf("order %q, want %q", list, want)
	}
}

func TestEveryCriterionHasANameAndALevel(t *testing.T) {
	t.Parallel()
	if len(criteria) != 87 {
		t.Errorf("%d criteria: WCAG 2.2 has 86, and 4.1.1 is still in the results of older tools", len(criteria))
	}
	for number, c := range criteria {
		if c.name == "" || !slices.Contains([]string{"A", "AA", "AAA"}, c.level) {
			t.Errorf("%s: %+v", number, c)
		}
	}
}
