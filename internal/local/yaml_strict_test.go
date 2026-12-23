package local

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseYAMLRejectsWhatItCannotRead(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, src, want string }{
		{"tab indent", "jobs:\n\tb:\n", ":2: a tab cannot indent"},
		{"leftover lines", "jobs:\n  b:\n    steps: []\n bad: 1\n", ":4: unexpected content"},
		{"duplicate key", "a: 1\na: 2\n", ":2: duplicate key"},
		{"no key", "a: 1\nb\n", ":2: expected key: value"},
		{"alias", "a: 1\nb: *base\n", ":2: anchors and aliases"},
		{"bracket without its end", "a: 1\nenv: { A: b,\n  C: d\n", ":2: this bracket is not closed"},
		{"wrong word in a bracket", "a: 1\nenv: {\n  # why\n\n  A: b,\n  C\n}\n", `:6: key "C" has no value`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := parseYAML(c.src)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestParseYAMLReadsBrackets(t *testing.T) {
	t.Parallel()
	doc, err := parseYAML(`on: { push: { branches: [main, "release/**"] }, pull_request: {} }
env: { A: b, PORT: 8080 } # both
include:
  - { os: linux, go: "1.27" }
  - {
      os: mac, # the slow one

      go: "1.26",
    }
  - [x, y]
plain: echo { not: read }
steps: [
  one,
  two]
last: z
`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"on":      map[string]any{"push": map[string]any{"branches": []any{"main", "release/**"}}, "pull_request": map[string]any{}},
		"env":     map[string]any{"A": "b", "PORT": "8080"},
		"include": []any{map[string]any{"os": "linux", "go": "1.27"}, map[string]any{"os": "mac", "go": "1.26"}, []any{"x", "y"}},
		"plain":   "echo { not: read }", "steps": []any{"one", "two"}, "last": "z",
	}
	if !reflect.DeepEqual(doc, want) {
		t.Errorf("got  %#v\nwant %#v", doc, want)
	}
}

func TestParseYAMLAcceptsADocumentStartMarker(t *testing.T) {
	t.Parallel()
	doc, err := parseYAML("---\njobs:\n  b:\n    name: x\n")
	if err != nil {
		t.Fatal(err)
	}
	if asString(asMap(asMap(asMap(doc)["jobs"])["b"])["name"]) != "x" {
		t.Fatalf("doc = %#v", doc)
	}
}

func TestStepEnvDropsMitoshiVariables(t *testing.T) {
	t.Parallel()
	got := stepEnv([]string{"PATH=/bin", "MITOSHI_INGEST_TOKEN=secret", "MITOSHI_TOKEN=x", "HOME=/h"})
	if len(got) != 2 || got[0] != "PATH=/bin" || got[1] != "HOME=/h" {
		t.Fatalf("env = %v", got)
	}
}
