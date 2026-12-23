package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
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

func TestTheOperatorsPanelsDoNotNameARepositoryItsReaderMayNotSee(t *testing.T) {
	t.Parallel()
	layout, err := config.Parse("x.yaml", []byte(`
dashboard:
  panels:
    - { id: web, type: cost, repo: o/web, span: 6 }
    - span: 6
      stack:
        - { id: secret, type: cost, repo: o/secret }
`), nil)
	if err != nil {
		t.Fatal(err)
	}
	f := newSSOFixtureTweaked(t, dashboardPolicy, func(_ *auth.Auth, opt *Options) { opt.Actions = layout })
	f.allow("alice", "o/web", "o/secret")
	f.allow("carol", "o/web")
	read := func(c *http.Cookie) string {
		var doc struct {
			Dashboard json.RawMessage `json:"dashboard"`
		}
		if err := json.Unmarshal(f.get("/api/config", c).Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return string(doc.Dashboard)
	}
	all := read(f.signIn(t, "alice", []string{"platform"}, "alice"))
	if !strings.Contains(all, `"repo":"o/web"`) || !strings.Contains(all, `"repo":"o/secret"`) || strings.Contains(all, "hidden") {
		t.Errorf("somebody who may read both sees %s", all)
	}
	some := read(f.signIn(t, "carol", []string{"team"}, "carol"))
	if !strings.Contains(some, `"repo":"o/web"`) || strings.Contains(some, "o/secret") || !strings.Contains(some, `"id":"secret","type":"cost","span":12,"hidden":true`) {
		t.Errorf("somebody who may read one of them sees %s", some)
	}
}
