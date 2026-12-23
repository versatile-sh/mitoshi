package config

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

const wholeManifest = `schema: mitoshi.extension/1
name: everything
version: 1.2.0-rc.1
description: One of each.
rules:
  - {id: PULL001, title: Slow pull, severity: low, when: {step_name: pull, duration_s: ">60"}}
detectors:
  - {id: look, exec: ./look.sh, args: [a, b]}
readers:
  - id: json
    files: ["*.json", b.json]
    artifacts: probe-*
    format: json
    tests: suites.tests
    where: {kind: test}
    fields: {name: title, duration_ms: ms}
    status: {from: ok, passed: true, failed: [false, 0], flaky: maybe}
  - {id: text, files: "*.txt", exec: read.py}
sinks:
  - id: chat
    url_env: MITOSHI_EXT_CHAT
    method: PUT
    headers:
      X-Team: shop
      Authorization: {env: MITOSHI_EXT_TOKEN, prefix: "Bearer "}
    body: "{}"
    on: [failure, "finding:high"]
    repos: acme/*
panels:
  - {id: slow, title: Slowest, on: home, chart: rank, query: {from: runs, measure: count, by: workflow, where: {branch: [main, dev]}, since: 2d, limit: 5}}
links:
  - {id: logs, title: Logs, on: [run, job], url: "https://logs.test/{run_id}"}
prices: {big: 0.5}
`

func TestAManifestIsRead(t *testing.T) {
	t.Parallel()
	m, err := ParseManifest(ManifestName, []byte(wholeManifest))
	if err != nil {
		t.Fatal(err)
	}
	r, s, p := m.Readers[0], m.Sinks[0], m.Panels[0]
	switch {
	case m.Name != "everything" || m.Version != "1.2.0-rc.1" || m.Lines["sinks"] != 19 || m.Prices["big"] != 0.5:
		t.Errorf("head = %+v", m)
	case m.Rules[0].Line != 6 || m.Rules[0].Spec.Numeric["duration_s"] != ">60" || m.Detectors[0].Exec != "./look.sh" || len(m.Detectors[0].Args) != 2:
		t.Errorf("detectors = %+v, %+v", m.Rules, m.Detectors)
	case len(r.Files) != 2 || r.Artifacts[0] != "probe-*" || r.Where["kind"][0] != "test" || r.Fields["duration_ms"] != "ms" || !slices.Equal(r.Words["failed"], []string{"false", "0"}) || r.Words["flaky"][0] != "maybe":
		t.Errorf("reader = %+v", r)
	case m.Readers[1].Exec != "read.py" || m.Readers[1].Files[0] != "*.txt":
		t.Errorf("reader = %+v", m.Readers[1])
	case s.Method != "PUT" || s.Headers[0].Value != "shop" || s.Headers[1].Env != "MITOSHI_EXT_TOKEN" || s.Headers[1].Prefix != "Bearer " || s.BodyLine != 26 || s.Repos[0] != "acme/*" || len(s.On) != 2:
		t.Errorf("sink = %+v", s)
	case p.Since != 48*time.Hour || p.Limit != 5 || p.By[0] != "workflow" || len(p.Where["branch"]) != 2 || p.On[0] != "home":
		t.Errorf("panel = %+v", p)
	case m.Links[0].URL != "https://logs.test/{run_id}" || len(m.Links[0].On) != 2:
		t.Errorf("link = %+v", m.Links[0])
	}
}

func TestAManifestSaysTheLineOfEachProblem(t *testing.T) {
	t.Parallel()
	for from, tc := range map[string]struct{ to, want string }{
		"schema: mitoshi.extension/1":       {"schema: mitoshi.extension/2", "extension.yaml:1: schema must be mitoshi.extension/1"},
		"name: everything":                  {"name: Every Thing", "extension.yaml:2: name \"Every Thing\" must be"},
		"version: 1.2.0-rc.1\n":             {"", "an extension needs version"},
		"description: One of each.":         {"description: " + strings.Repeat("x", 301), "extension.yaml:4: description must hold at most 300"},
		"id: PULL001":                       {"id: pull", "extension.yaml:6: rule pull:"},
		"{id: look, exec":                   {"{id: Look, exec", "extension.yaml:8: a detector id \"Look\""},
		"exec: ./look.sh, ":                 {"", "extension.yaml:8: a detector needs exec"},
		"  - {id: text, files: \"*.txt\", ": {"  - {id: json, files: \"*.txt\", ", "extension.yaml:18: a reader id \"json\" is used twice"},
		"exec: read.py":                     {"exec: read.py, format: json", "a reader with exec does not take format"},
		"format: json":                      {"format: csv", "a reader needs format json, ndjson or xml"},
		"{name: title, ":                    {"{", "fields needs name"},
		"passed: true, ":                    {"", "status needs passed and failed"},
		"body: \"{}\"":                      {"body: x\n    body_file: y", "extension.yaml:26: a sink takes body or body_file"},
		"X-Team: shop":                      {"X-Team: {url: x}", "unknown key \"url\" in header X-Team"},
		"since: 2d":                         {"since: 2w", "query.since must be a number of hours or days"},
		"limit: 5":                          {"limit: many", "query.limit"},
		"on: [run, job], ":                  {"", "a link needs on"},
		"{big: 0.5}":                        {"{big: -1}", "prices.big must be 0 or more"},
		"rules:":                            {"rule:", "unknown key \"rule\""},
		"detectors:\n":                      {"detectors:\n  - text\n", `extension.yaml:8: detectors must hold entries with settings of their own, got "text"`},
	} {
		src := strings.Replace(wholeManifest, from, tc.to, 1)
		if src == wholeManifest {
			t.Fatalf("%q is not in the manifest", from)
		}
		if _, err := ParseManifest(ManifestName, []byte(src)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.to, err, tc.want)
		}
	}
	if _, err := ParseManifest(ManifestName, []byte("a: [")); err == nil {
		t.Error("a document that is not closed was read")
	}
	many := "links:\n" + strings.Repeat("  - {id: a, title: a, on: run, url: \"https://a.test\"}\n", 51)
	if _, err := ParseManifest(ManifestName, []byte(many)); err == nil || !strings.Contains(err.Error(), "links holds 51 entries, the limit is 50") {
		t.Errorf("links without a limit: %v", err)
	}
}

func TestADetectorOfAnExtensionMayBeNamedBeforeItIsThere(t *testing.T) {
	t.Parallel()
	c, err := Parse("mitoshi.yaml", []byte("disable: [\"slow-pull:PULL001\"]\nthresholds:\n  slow-pull:PULL001: {min_saving_s: 5}\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if ds, err := c.DetectorSet(); err != nil || len(ds) == 0 || c.Thresholds["slow-pull:PULL001"]["min_saving_s"] != 5 {
		t.Errorf("config = %+v, %v", c.Thresholds, err)
	}
	if _, err := Parse("mitoshi.yaml", []byte("thresholds:\n  slow-pull:PULL001: {ratio: 5}\n"), nil); err == nil || !strings.Contains(err.Error(), "has no threshold") {
		t.Errorf("a threshold that no extension has: %v", err)
	}
}

func TestWhatExtensionsAddGoesUnderTheFile(t *testing.T) {
	t.Parallel()
	c, err := Parse("mitoshi.yaml", []byte("cost: {prices: {Big: 1}}\ntests: {artifact_globs: [\"mine-*\"]}\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	x := c.With(Extra{Prices: map[string]float64{"big": 5, "small": 2}, Artifacts: []string{"probe-*"}})
	if got := x.Prices(); !maps.Equal(got, map[string]float64{"big": 1, "small": 2}) {
		t.Errorf("prices = %v", got)
	}
	if got := x.TestArtifactGlobs(); !slices.Equal(got, []string{"mine-*", "probe-*"}) || len(c.TestArtifactGlobs()) != 1 || len(x.With(Extra{}).TestArtifactGlobs()) != 1 {
		t.Errorf("artifacts = %v, %v", got, c.TestArtifactGlobs())
	}
}
