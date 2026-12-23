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
	if name := strings.TrimPrefix(n.Ref, "#/$defs/"); name != "" {
		n, defs = defs[name], maps.Clone(defs)
		delete(defs, name)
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

func TestTheSchemasHaveTheKeysThatTheFilesHave(t *testing.T) {
	t.Parallel()
	compareKeys(t, "config.schema.json", 16, func(doc []byte) error {
		_, err := Parse("mitoshi.json", doc, nil)
		return err
	})
	compareKeys(t, "extension.schema.json", 10, func(doc []byte) error {
		_, err := ParseManifest("extension.json", doc)
		return err
	})
}

func compareKeys(t *testing.T, file string, least int, parse func(doc []byte) error) {
	raw, err := os.ReadFile("../../docs/" + file)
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
		err := parse([]byte(doc))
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
	if seen < least {
		t.Errorf("%s: only %d objects were compared", file, seen)
	}
}
