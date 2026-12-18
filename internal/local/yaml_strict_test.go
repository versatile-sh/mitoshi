package local

import (
	"strings"
	"testing"
)

func TestParseYAMLRejectsWhatItCannotRead(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, src, want string }{
		{"tab indent", "jobs:\n\tb:\n", "tab indentation"},
		{"leftover lines", "jobs:\n  b:\n    steps: []\n bad: 1\n", "unexpected content"},
		{"duplicate key", "a: 1\na: 2\n", "duplicate key"},
		{"flow mapping", "env: {A: b}\n", "flow mappings"},
		{"multi-line flow sequence", "xs: [a,\n  b]\n", "multi-line flow sequences"},
		{"alias", "a: *base\n", "anchors and aliases"},
		{"flow mapping in sequence", "xs:\n  - {A: b}\n", "flow mappings"},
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
