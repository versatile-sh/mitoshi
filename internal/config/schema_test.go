package config

import (
	"encoding/json"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type schemaNode struct {
	Ref        string                `json:"$ref"`
	Type       any                   `json:"type"`
	Closed     *json.RawMessage      `json:"additionalProperties"`
	Properties map[string]schemaNode `json:"properties"`
	Items      *schemaNode           `json:"items"`
	Defs       map[string]schemaNode `json:"$defs"`
}

func (n schemaNode) walk(defs map[string]schemaNode, wrap func(string) string, visit func(doc string, keys []string)) {
	if n.Ref != "" {
		n = defs[strings.TrimPrefix(n.Ref, "#/$defs/")]
	}
	if n.Items != nil {
		n.Items.walk(defs, func(in string) string { return wrap("[" + in + "]") }, visit)
	}
	if len(n.Properties) == 0 {
		return
	}
	if n.Closed != nil && string(*n.Closed) == "false" {
		visit(wrap(`{"no_such_key": 1}`), slices.Sorted(maps.Keys(n.Properties)))
	}
	for key, p := range n.Properties {
		p.walk(defs, func(in string) string { return wrap(`{"` + key + `": ` + in + `}`) }, visit)
	}
}

func TestTheSchemaHasTheKeysThatTheFileHas(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../docs/config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var root schemaNode
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	delete(root.Properties, "thresholds")
	allowed := regexp.MustCompile(`unknown key "no_such_key" .*\(allowed: ([^)]*)\)`)
	seen := 0
	root.walk(root.Defs, func(in string) string { return in }, func(doc string, keys []string) {
		_, err := Parse("mitoshi.json", []byte(doc), nil)
		if err == nil {
			t.Errorf("%s is accepted", doc)
			return
		}
		m := allowed.FindStringSubmatch(err.Error())
		if m == nil {
			t.Errorf("%s: %v", doc, err)
			return
		}
		got := slices.DeleteFunc(strings.Split(m[1], ", "), func(k string) bool { return k == "thresholds" })
		slices.Sort(got)
		if !slices.Equal(got, keys) {
			t.Errorf("%s: the file takes %v, the schema has %v", doc, got, keys)
		}
		seen++
	})
	if seen < 15 {
		t.Errorf("only %d objects were compared", seen)
	}
}
