package model

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestE2EDemoFilesFollowTheContract(t *testing.T) {
	root := filepath.Join("..", "..", "web", "public", "demo")
	cases := map[string]func() any{
		"run/e2e.json":           func() any { return new(E2ERunReport) },
		"run/e2e-*.json":         func() any { return new(E2ERunReport) },
		"run/e2e/compare*.json":  func() any { return new(E2EComparison) },
		"pr/e2e-*.json":          func() any { return new(E2EPullReport) },
		"run/e2e/test.json":      func() any { return new(E2ETestDetail) },
		"run/e2e/test/*.json":    func() any { return new(E2ETestDetail) },
		"run/e2e/timeline*.json": func() any { return new(E2ETimeline) },
		"run/tests-live.json":    func() any { return new(RunLiveTests) },
		"e2e.json":               func() any { return new(E2EFleet) },
		"e2e/suites.json":        func() any { return new(E2ESuites) },
		"e2e/specs.json":         func() any { return new(E2ESpecs) },
		"e2e/tests*.json":        func() any { return new(E2ETests) },
		"e2e/history.json":       func() any { return new(E2EHistory) },
		"e2e/history/*.json":     func() any { return new(E2EHistory) },
		"e2e/errors.json":        func() any { return new(E2EErrors) },
		"e2e/errors/*.json":      func() any { return new(E2EErrorTests) },

		"fleet/*/run/e2e.json":        func() any { return new(E2ERunReport) },
		"fleet/*/run/e2e/test/*.json": func() any { return new(E2ETestDetail) },
		"fleet/*/e2e.json":            func() any { return new(E2EFleet) },
		"fleet/*/e2e/suites.json":     func() any { return new(E2ESuites) },
		"fleet/*/e2e/specs.json":      func() any { return new(E2ESpecs) },
		"fleet/*/e2e/tests*.json":     func() any { return new(E2ETests) },
		"fleet/*/e2e/history/*.json":  func() any { return new(E2EHistory) },
		"fleet/*/e2e/errors.json":     func() any { return new(E2EErrors) },
		"fleet/*/e2e/errors/*.json":   func() any { return new(E2EErrorTests) },

		"interface.json":            func() any { return new(UIFleet) },
		"run/interface.json":        func() any { return new(UIRunCoverage) },
		"run/interface/view/*.json": func() any { return new(UIViewMap) },
		"run/a11y.json":             func() any { return new(A11yRun) },
		"pr/interface-*.json":       func() any { return new(UIPull) },
	}
	for glob, value := range cases {
		files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(glob)))
		if err != nil || len(files) == 0 {
			t.Errorf("%s: no sample file (%v)", glob, err)
			continue
		}
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			v := value()
			if err := dec.Decode(v); err != nil {
				t.Errorf("%s: %v", strings.TrimPrefix(f, root), err)
				continue
			}
			out, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			var want, got any
			_ = json.Unmarshal(raw, &want)
			_ = json.Unmarshal(out, &got)
			sameKeys(t, strings.TrimPrefix(f, root), want, got)
		}
	}
}

func demoFile(t *testing.T, name string, v any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "web", "public", "demo", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestE2EDemoComparisonAgreesWithTheDemoReport(t *testing.T) {
	for _, tool := range []string{"", "-cypress", "-junit"} {
		var report E2ERunReport
		var got E2EComparison
		demoFile(t, "run/e2e"+tool+".json", &report)
		demoFile(t, "run/e2e/compare"+tool+".json", &got)
		if got.RunID != report.RunID || got.RunAttempt != report.RunAttempt || len(got.Runs) != len(report.Runs) {
			t.Fatalf("compare%s.json is about run %d/%d, the report about %d/%d", tool, got.RunID, got.RunAttempt, report.RunID, report.RunAttempt)
		}
		for i, c := range got.Runs {
			r := report.Runs[i]
			if !reflect.DeepEqual(c.Totals, r.Totals) || !reflect.DeepEqual(c.DurationMS, r.DurationMS) {
				t.Errorf("compare%s.json: totals or time of %s differ from the report", tool, c.Framework)
			}
			listed := map[string]string{}
			for mark, list := range map[string]*E2EDelta{E2EFailureNew: c.Failed.New, E2EFailureKnown: c.Failed.Known, E2EFailureUnknown: c.Failed.Unknown} {
				if list == nil {
					continue
				}
				for _, x := range list.Tests {
					listed[x.ID] = mark
				}
			}
			for _, x := range r.Tests {
				if listed[x.ID] != x.Failure {
					t.Errorf("compare%s.json: test %s is %q in the report and %q in the comparison", tool, x.ID, x.Failure, listed[x.ID])
				}
			}
		}
	}
	var run E2EComparison
	var pull E2EPullReport
	demoFile(t, "run/e2e/compare.json", &run)
	demoFile(t, "pr/e2e-712.json", &pull)
	if pull.Number != run.PullRequest || len(pull.Runs) != 1 || !reflect.DeepEqual(pull.Runs[0], run) {
		t.Error("pull request 712 and its run do not tell the same comparison")
	}
}

func sameKeys(t *testing.T, at string, want, got any) {
	t.Helper()
	switch g := got.(type) {
	case map[string]any:
		w, _ := want.(map[string]any)
		for k, v := range g {
			if _, ok := w[k]; !ok {
				t.Errorf("%s: the sample lacks %q, which the server always sends", at, k)
				continue
			}
			sameKeys(t, at+"."+k, w[k], v)
		}
	case []any:
		w, _ := want.([]any)
		for i := range min(len(g), len(w)) {
			sameKeys(t, at, w[i], g[i])
		}
	}
}
