package config

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func panelsOf(t *testing.T, yaml string) ([]Panel, error) {
	t.Helper()
	c, err := Parse("mitoshi.yaml", []byte(yaml), noEnv)
	if err != nil {
		return nil, err
	}
	return c.Dashboard.Panels, nil
}

func TestADashboardCopiedFromTheBrowserIsRead(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../web/src/features/board/board.sample.yaml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := panelsOf(t, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	want := []Panel{
		{ID: "failure-rate", Type: "failure-rate", Span: 3, Height: 16},
		{ID: "wait", Type: "wait", Span: 3},
		{ID: "cost", Type: "cost", Repo: "acme/web", Span: 6},
		{ID: "attention", Type: "attention", Span: 6, Height: 84},
		{Span: 6, Stack: []Panel{
			{ID: "slowest", Type: "slowest", Span: 12, Height: 40},
			{ID: "on", Type: "open-prs", Repo: "7-seas/shop", Span: 6, Height: 60},
			{ID: "costs", Type: "acme:costs", Span: 6},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("panels = %+v\nwant     %+v", got, want)
	}
	doc, err := json.Marshal(got[4])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(doc), `{"span":6,"stack":[{"id":"slowest","type":"slowest","span":12,"height":40}`) {
		t.Fatalf("document = %s", doc)
	}
}

func TestThePanelsOfAConfigurationAreThoseOfTheGallery(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../docs/config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs struct {
			Panel struct {
				Properties struct {
					Type struct {
						AnyOf []struct{ Enum []string }
					}
				}
			}
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if got := schema.Defs.Panel.Properties.Type.AnyOf[0].Enum; !slices.Equal(got, PanelTypes) {
		t.Errorf("the schema has %v\nthe file takes %v", got, PanelTypes)
	}
	doc, err := os.ReadFile("../../docs/CONFIG.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range PanelTypes {
		if !strings.Contains(string(doc), "`"+id+"`") {
			t.Errorf("docs/CONFIG.md does not name the panel %s", id)
		}
	}
}

func TestPanelsThatCannotBeDrawnAreRefused(t *testing.T) {
	t.Parallel()
	panel := func(i int) string { return fmt.Sprintf("{ id: p%d, type: cost }", i) }
	deep := panel(0)
	for i := range 4 {
		deep = fmt.Sprintf("{ span: 6, stack: [%s, { id: s%d, type: cost, span: 6 }, %s] }", deep, i, panel(i+1))
	}
	many := make([]string, maxPanels+1)
	for i := range many {
		many[i] = panel(i)
	}
	half := strings.Join(many[:maxPanels/2], ", ")
	rest := strings.Join(many[maxPanels/2:], ", ")
	cases := map[string]struct{ panels, want string }{
		"no height":               {"{ id: a, type: cost, height: 0 }", "height must be between 1 and 100"},
		"more than all of it":     {"{ id: a, type: cost, height: 101 }", "height must be between 1 and 100"},
		"half a percent":          {"{ id: a, type: cost, height: 0.5 }", "whole number"},
		"an unknown panel":        {"{ id: a, type: costs }", `type "costs" is no panel of the gallery`},
		"a stack with a name":     {"{ id: a, stack: [{ id: b, type: cost }] }", "no id, type or repo"},
		"a stack that is empty":   {"{ stack: [] }", "at least one panel"},
		"a stack of nothing":      {"{ stack: cost }", "a stack must be a list"},
		"a stack that is wide":    {"{ span: 13, stack: [{ id: b, type: cost }] }", "a stack: span"},
		"a name twice in a stack": {"{ id: a, type: cost }, { stack: [{ id: a, type: cost }] }", "twice"},
		"a mistake in a stack":    {"{ stack: [{ id: a, type: cost, wide: 3 }] }", `unknown key "wide"`},
		"too many":                {strings.Join(many, ", "), "holds 51 panels, the limit is 50"},
		"too many with a stack":   {half + ", { stack: [" + rest + "] }", "holds 51 panels, the limit is 50"},
		"too deep":                {deep, "at most 6 rows and stacks"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := panelsOf(t, "dashboard: { panels: ["+tc.panels+"] }\n")
			if err == nil {
				t.Fatalf("accepted as %+v", got)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestAStackMayStandSixDeep(t *testing.T) {
	t.Parallel()
	inner := "{ id: a, type: cost, span: 6 }, { span: 6, stack: [{ id: b, type: cost, span: 6 }, { id: c, type: cost, span: 6 }, { id: g, type: cost }] }"
	middle := "{ id: d, type: cost, span: 6 }, { span: 6, stack: [" + inner + ", { id: e, type: cost }] }"
	got, err := panelsOf(t, "dashboard: { panels: ["+middle+", { id: f, type: cost }] }\n")
	if err != nil {
		t.Fatal(err)
	}
	if n := panelSplits(got); n != 6 {
		t.Fatalf("%d rows and stacks inside each other", n)
	}
}

func TestAReaderIsNotToldOfARepositoryTheyMayNotRead(t *testing.T) {
	t.Parallel()
	c, err := Parse("mitoshi.yaml", []byte(`
dashboard:
  panels:
    - { id: all, type: cost, span: 6 }
    - span: 6
      stack:
        - { id: web, type: cost, repo: acme/web }
        - { id: secret, type: cost, repo: acme/secret }
`), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	got := c.Dashboard.For(func(repo string) bool { return repo == "acme/web" })
	stack := got.Panels[1].Stack
	if stack[0].Repo != "acme/web" || stack[0].Hidden || stack[1].Repo != "" || !stack[1].Hidden || got.Panels[0].Hidden {
		t.Errorf("seen = %+v", got)
	}
	if kept := c.Dashboard.Panels[1].Stack[1]; kept.Repo != "acme/secret" || kept.Hidden {
		t.Errorf("the configuration itself changed: %+v", kept)
	}
	if none := (Dashboard{Panels: []Panel{}}).For(nil); none.Panels == nil {
		t.Error("no panels must stay an empty list")
	}
}
