package mcp

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var existingTools = map[string]string{
	"list_runs":      `{"repo":"o/r"}`,
	"get_run":        `{"url":"https://github.com/o/r/actions/runs/9"}`,
	"analyze_run":    `{"url":"https://github.com/o/r/actions/runs/9"}`,
	"get_fix_prompt": `{"url":"https://github.com/o/r/actions/runs/9"}`,
	"get_findings":   `{"url":"https://github.com/o/r/actions/runs/9"}`,
	"compare_runs":   `{"url_a":"https://github.com/o/r/actions/runs/9","url_b":"https://github.com/o/r/actions/runs/10"}`,
}

func TestCallMatchesToolsCallForEveryExistingTool(t *testing.T) {
	t.Parallel()
	c := NewCore(newBackend(), "test")
	for name, args := range existingTools {
		line := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
		var wire struct {
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal(c.Handle(context.Background(), []byte(line), nil), &wire); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		res, ok := c.Call(context.Background(), name, json.RawMessage(args))
		if !ok {
			t.Fatalf("%s: Call reported the tool unknown", name)
		}
		got, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(wire.Result) {
			t.Errorf("%s: Call = %s, tools/call = %s", name, got, wire.Result)
		}
	}
}

func TestCallReportsUnknownTool(t *testing.T) {
	t.Parallel()
	if _, ok := NewCore(newBackend(), "test").Call(context.Background(), "delete_run", nil); ok {
		t.Fatal("unknown tool answered")
	}
}

type listOnly struct{ f *fakeBackend }

func (l listOnly) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.RunSummary, error) {
	return l.f.ListRuns(ctx, repo, opt)
}

func TestToolWithoutItsBackendInterfaceIsAbsent(t *testing.T) {
	t.Parallel()
	c := NewCore(listOnly{newBackend()}, "test")
	names := map[string]bool{}
	for _, tl := range c.Tools() {
		names[tl.Name] = true
	}
	if len(names) != 1 || !names["list_runs"] {
		t.Fatalf("tools = %v, want only list_runs", names)
	}
	var list struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(c.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), nil), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Result.Tools) != 1 || list.Result.Tools[0].Name != "list_runs" {
		t.Fatalf("tools/list = %+v", list.Result.Tools)
	}
	if _, ok := c.Call(context.Background(), "get_run", json.RawMessage(`{"url":"x"}`)); ok {
		t.Fatal("unbacked tool callable")
	}
}

func TestEveryToolCarriesAnnotations(t *testing.T) {
	t.Parallel()
	got := map[string]ToolDef{}
	for _, tl := range NewCore(newBackend(), "test").Tools() {
		got[tl.Name] = tl
		a := tl.Annotations
		if !a.ReadOnly || !dataClasses[a.DataClass] {
			t.Errorf("%s: annotations = %+v", tl.Name, a)
		}
	}
	for name := range existingTools {
		if _, ok := got[name]; !ok {
			t.Errorf("missing tool %s", name)
		}
	}
}

func TestRegisterRejectsDuplicatesAndBadClasses(t *testing.T) {
	t.Parallel()
	run := func(context.Context, RunLister, json.RawMessage) (any, error) { return nil, nil }
	good := Annotations{ReadOnly: true, DataClass: ClassRunMetadata}
	for name, s := range map[string]Spec{
		"duplicate":   {Name: "list_runs", Description: "d", Schema: map[string]any{}, Annotations: good},
		"bad class":   {Name: "x_bad_class", Description: "d", Schema: map[string]any{}, Annotations: Annotations{DataClass: "nope"}},
		"no schema":   {Name: "x_no_schema", Description: "d", Annotations: good},
		"no describe": {Name: "x_no_desc", Schema: map[string]any{}, Annotations: good},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: Register did not panic", name)
				}
			}()
			Register(s, run)
		}()
	}
}

func TestUIKindsMatchTheWebRegistry(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("../../web/src/genui/registry.ts")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)toolKinds[^=]*=\s*\{(.*?)\n\}`).FindSubmatch(src)
	if block == nil {
		t.Fatal("toolKinds not found")
	}
	web := map[string]string{}
	for _, m := range regexp.MustCompile(`(\w+):\s*'(\w+)'`).FindAllSubmatch(block[1], -1) {
		web[string(m[1])] = string(m[2])
	}
	byName := map[string]ToolDef{}
	for _, e := range registered() {
		byName[e.info.Name] = e.info
	}
	for tool, kind := range web {
		def, ok := byName[tool]
		if !ok {
			t.Errorf("web toolKinds names %s, which no MCP tool has", tool)
			continue
		}
		if def.Annotations.UIKind != kind {
			t.Errorf("%s: ui_kind %q, web kind %q", tool, def.Annotations.UIKind, kind)
		}
	}
	for name, def := range byName {
		if def.Annotations.UIKind != "" && web[name] != def.Annotations.UIKind {
			t.Errorf("%s: ui_kind %q has no matching web toolKinds entry", name, def.Annotations.UIKind)
		}
	}
}
