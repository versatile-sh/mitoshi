package model

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestE2EDemoFilesFollowTheContract(t *testing.T) {
	root := filepath.Join("..", "..", "web", "public", "demo")
	cases := map[string]func() any{
		"run/e2e.json":           func() any { return new(E2ERunReport) },
		"run/e2e-*.json":         func() any { return new(E2ERunReport) },
		"run/e2e/test.json":      func() any { return new(E2ETestDetail) },
		"run/e2e/test/*.json":    func() any { return new(E2ETestDetail) },
		"run/e2e/timeline*.json": func() any { return new(E2ETimeline) },
		"e2e.json":               func() any { return new(E2EFleet) },
		"e2e/specs.json":         func() any { return new(E2ESpecs) },
		"e2e/tests*.json":        func() any { return new(E2ETests) },
		"e2e/history.json":       func() any { return new(E2EHistory) },
		"e2e/history/*.json":     func() any { return new(E2EHistory) },
		"e2e/errors.json":        func() any { return new(E2EErrors) },
		"e2e/errors/*.json":      func() any { return new(E2EErrorTests) },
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
