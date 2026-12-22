package srvconfig

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type schemaNode struct {
	Type                 any                    `json:"type"`
	Properties           map[string]*schemaNode `json:"properties"`
	Items                *schemaNode            `json:"items"`
	AdditionalProperties any                    `json:"additionalProperties"`
}

func schemaGaps(t reflect.Type, n *schemaNode, path string) []string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Struct && n.Items != nil {
		return schemaGaps(t.Elem(), n.Items, path+"[]")
	}
	if t.Kind() != reflect.Struct || reflect.PointerTo(t).Implements(reflect.TypeFor[json.Unmarshaler]()) {
		return nil
	}
	var out []string
	if n.AdditionalProperties != false {
		out = append(out, path+": accepts keys that the server refuses")
	}
	known := map[string]bool{}
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		known[name] = true
		sub, ok := n.Properties[name]
		if !ok {
			out = append(out, path+"."+name+": not in the schema")
			continue
		}
		out = append(out, schemaGaps(f.Type, sub, path+"."+name)...)
	}
	for _, name := range slices.Sorted(maps.Keys(n.Properties)) {
		if !known[name] {
			out = append(out, path+"."+name+": only in the schema")
		}
	}
	return out
}

func TestTheSchemaOfTheServerFileHasEveryKey(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../deploy/config/server.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var root schemaNode
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	for _, gap := range schemaGaps(reflect.TypeFor[Config](), &root, "") {
		t.Error(gap)
	}
}

func TestTheExamplesOfTheServerFileLoad(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"server.example.json", "server.example.yaml"} {
		if _, err := LoadConfig("../../../deploy/config/" + name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheComposeFilesOfTheServerLoad(t *testing.T) {
	t.Parallel()
	for name, shared := range map[string]bool{"server.json": false, "server-ha.json": true} {
		c, err := LoadConfig("../../../deploy/compose/" + name)
		if err != nil || c.Platform.SharedState() != shared {
			t.Errorf("%s: shared state %v, %v", name, c.Platform.SharedState(), err)
		}
	}
}
