package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
)

func TestDetectorCatalogIsDescribed(t *testing.T) {
	t.Parallel()
	tunable := detect.Tunables()
	for _, d := range detect.Catalog() {
		info, ok := api.DetectorCatalog[d.ID()]
		if !ok {
			t.Errorf("detector %s has no entry in the alerting catalog", d.ID())
			continue
		}
		if info.Title == "" || info.Summary == "" || info.Category == "" {
			t.Errorf("detector %s has an incomplete entry", d.ID())
		}
		keys := make([]string, 0, len(info.Params))
		for _, p := range info.Params {
			keys = append(keys, p.Key)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, tunable[d.ID()]) {
			t.Errorf("detector %s params %v differ from tunables %v", d.ID(), keys, tunable[d.ID()])
		}
	}
}

func TestAlertingReportsConfig(t *testing.T) {
	t.Setenv("MITOSHI_TEST_ALERT_URL", "https://hooks.example.com/services/secret")
	ac := config.Default()
	ac.Path = "/home/someone/work/mitoshi.yaml"
	ac.Disable = []string{"PAR005"}
	ac.Thresholds = map[string]map[string]float64{"PAR001": {"ratio": 2}}
	ac.Rules = []detect.RuleSpec{{
		ID: "ORG001", Title: "Docker build without cache", Severity: "medium", Action: "Use cache-from",
		StepName: "(?i)docker build", Numeric: map[string]string{"duration_s": ">120"},
	}}
	ac.Detectors = []config.External{{Exec: "/opt/tools/my-detector", Args: []string{"--token=abc"}, ID: "EXT:mine"}}
	ac.Sinks = []notify.Spec{{Type: notify.TypeSlack, URLEnv: "MITOSHI_TEST_ALERT_URL", On: []string{"failure"}}}
	s := newTestServer(t, newFakeHub(), nil, Options{Actions: ac})
	rec := do(s.Handler(), http.MethodGet, "/api/alerting", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d", rec.Code)
	}
	body := rec.Body.String()
	for _, leak := range []string{"/home/someone", "/opt/tools", "--token", "services/secret"} {
		if strings.Contains(body, leak) {
			t.Fatalf("response leaks %q", leak)
		}
	}
	var out api.AlertingView
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.ConfigFile != "mitoshi.yaml" || out.Sampler {
		t.Fatalf("file %q sampler %v", out.ConfigFile, out.Sampler)
	}
	byID := map[string]api.AlertDetector{}
	for _, d := range out.Detectors {
		byID[d.ID] = d
	}
	par1 := byID["PAR001"]
	if par1.Category != api.CatSharding || par1.State != "active" || len(par1.Params) != 2 || !par1.Params[0].Overridden || par1.Params[0].Value != 2 || par1.Params[0].Default != 1.25 {
		t.Fatalf("PAR001 = %+v", par1)
	}
	if !strings.Contains(par1.YAML, "PAR001: { ratio: 2, gap_s: 30 }") || par1.DisableYAML != "disable: [PAR001]" {
		t.Fatalf("PAR001 yaml = %q", par1.YAML)
	}
	if d := byID["PAR005"]; d.Enabled || d.State != "disabled" {
		t.Fatalf("PAR005 = %+v", d)
	}
	if d := byID["RES002"]; d.State != "needs_samples" || !slices.Contains(d.Needs, "samples") {
		t.Fatalf("RES002 = %+v", d)
	}
	if len(out.Rules) != 1 || out.Rules[0].Scope != "step" || !strings.Contains(out.Rules[0].YAML, `when: { step_name: "(?i)docker build", duration_s: ">120" }`) {
		t.Fatalf("rules = %+v", out.Rules)
	}
	if len(out.External) != 1 || out.External[0].Program != "my-detector" || out.External[0].ID != "EXT:mine" {
		t.Fatalf("external = %+v", out.External)
	}
	if len(out.Sinks) != 1 || out.Sinks[0].Target != "hooks.example.com" || out.Sinks[0].URLEnv != "MITOSHI_TEST_ALERT_URL" || !strings.Contains(out.Sinks[0].YAML, "type: slack") {
		t.Fatalf("sinks = %+v", out.Sinks)
	}
}

func TestAlertingWithoutConfigListsTheCatalog(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{IngestToken: "x"})
	rec := do(s.Handler(), http.MethodGet, "/api/alerting", nil)
	var out api.AlertingView
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %v", rec.Code, err)
	}
	if len(out.Detectors) != len(detect.Catalog()) || len(out.Rules) != 0 || len(out.Sinks) != 0 || !out.Sampler || out.ConfigFile != "" {
		t.Fatalf("view = %+v", out)
	}
	for _, d := range out.Detectors {
		if d.State == "needs_samples" {
			t.Fatalf("%s must not wait for samples when the sampler is on", d.ID)
		}
	}
}

func TestASinkOfARepositoryAPersonCannotReadIsNotShown(t *testing.T) {
	t.Setenv("MITOSHI_TEST_ALERT_URL", "https://hooks.example.com/services/secret")
	ac := config.Default()
	ac.Sinks = []notify.Spec{
		{Type: notify.TypeSlack, Name: "everything", URLEnv: "MITOSHI_TEST_ALERT_URL", On: []string{"failure"}},
		{Type: notify.TypeSlack, Name: "shared", URLEnv: "MITOSHI_TEST_ALERT_URL", On: []string{"failure"}, Repos: []string{"o/web", "o/secret"}},
		{Type: notify.TypeSlack, Name: "hidden", URLEnv: "MITOSHI_TEST_ALERT_URL", On: []string{"failure"}, Repos: []string{"o/secret", "other/*"}},
		{Type: notify.TypeSlack, Name: "owner", URLEnv: "MITOSHI_TEST_ALERT_URL", On: []string{"failure"}, Repos: []string{"o/*"}},
	}
	f := newSSOFixtureTweaked(t, ssoPolicy, func(_ *auth.Auth, o *Options) {
		o.Actions, o.Repos = ac, []string{"o/web", "o/secret"}
	})
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	f.allow("alice", "o/web")
	body := f.get("/api/alerting", alice).Body.String()
	var view struct {
		Sinks []struct {
			ID     string   `json:"id"`
			Repos  []string `json:"repos"`
			Hidden int      `json:"repos_hidden"`
			YAML   string   `json:"yaml"`
		} `json:"sinks"`
	}
	if err := json.Unmarshal([]byte(body), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Sinks) != 3 || view.Sinks[0].ID != "everything" || view.Sinks[1].ID != "shared" || view.Sinks[2].ID != "owner" {
		t.Fatalf("sinks = %+v", view.Sinks)
	}
	if shared := view.Sinks[1]; !slices.Equal(shared.Repos, []string{"o/web"}) || shared.Hidden != 1 || !strings.Contains(shared.YAML, `repos: ["o/web"]`) {
		t.Errorf("shared = %+v", shared)
	}
	page := f.get("/api/config", alice).Body.String()
	if !strings.Contains(page, `"id":"shared"`) || strings.Contains(page, `"id":"hidden"`) {
		t.Errorf("config = %s", page)
	}
	for _, doc := range []string{body, page} {
		if strings.Contains(doc, "o/secret") || strings.Contains(doc, "other/") {
			t.Errorf("a repository the person cannot read is named: %s", doc)
		}
	}
}
