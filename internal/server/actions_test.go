package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
)

func TestConfigEndpointServesFeaturesAndDashboard(t *testing.T) {
	t.Parallel()
	get := func(opt Options) map[string]any {
		s := newTestServer(t, newFakeHub(), nil, opt)
		rec := do(s.Handler(), http.MethodGet, "/api/config", nil)
		var c map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	def := get(Options{Repos: []string{"o/r"}})
	if !reflect.DeepEqual(def["features"], map[string]any{"prs": true, "logs": true, "diagnosis": true, "graph": true, "cards": true}) {
		t.Errorf("default features = %v", def["features"])
	}
	if !reflect.DeepEqual(def["dashboard"], map[string]any{"panels": []any{}}) {
		t.Errorf("default dashboard = %v", def["dashboard"])
	}
	cfg, err := config.Parse("x.yaml", []byte("features: { logs: false }\ndashboard:\n  panels:\n    - { id: runs, type: runs, span: 6 }\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := get(Options{Repos: []string{"o/r"}, Actions: cfg})
	if !reflect.DeepEqual(got["features"], map[string]any{"prs": true, "logs": false, "diagnosis": true, "graph": true, "cards": true}) {
		t.Errorf("features = %v", got["features"])
	}
	want := map[string]any{"panels": []any{map[string]any{"id": "runs", "type": "runs", "span": float64(6)}}}
	if !reflect.DeepEqual(got["dashboard"], want) {
		t.Errorf("dashboard = %v", got["dashboard"])
	}
}
