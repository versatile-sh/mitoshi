package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/export"
)

func TestExportsAreOffByDefault(t *testing.T) {
	t.Parallel()
	c, err := config.Parse("x.yaml", []byte("disable: [PAR004]\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Exports.Prometheus || c.Exports.OTLP != nil {
		t.Fatalf("exports = %+v", c.Exports)
	}
}

func TestExportsDecodeWithDefaults(t *testing.T) {
	t.Parallel()
	src := "exports:\n  prometheus: { enabled: true }\n  otlp:\n    endpoint_env: MITOSHI_OTLP_ENDPOINT\n    headers_env: MITOSHI_OTLP_HEADERS\n"
	c, err := config.Parse("x.yaml", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := export.OTLPSpec{EndpointEnv: "MITOSHI_OTLP_ENDPOINT", HeadersEnv: "MITOSHI_OTLP_HEADERS", Traces: true, Metrics: true, Batch: export.DefaultBatch, FlushS: export.DefaultFlushS}
	if !c.Exports.Prometheus || c.Exports.OTLP == nil || *c.Exports.OTLP != want {
		t.Fatalf("exports = %+v %+v", c.Exports, c.Exports.OTLP)
	}
}

func TestExportsDecodeEveryKey(t *testing.T) {
	t.Parallel()
	src := `{"exports":{"prometheus":{"enabled":false},"otlp":{"endpoint_env":"E","traces":false,"metrics":true,"batch":10,"flush_s":5}}}`
	c, err := config.Parse("x.json", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Exports.Prometheus || c.Exports.OTLP == nil || c.Exports.OTLP.Traces || !c.Exports.OTLP.Metrics || c.Exports.OTLP.Batch != 10 || c.Exports.OTLP.FlushS != 5 {
		t.Fatalf("exports = %+v", c.Exports.OTLP)
	}
}

func TestExportsRejectBadShapesWithTheLine(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, src, want string }{
		{"literal endpoint", "exports:\n  otlp:\n    endpoint_env: \"https://x\"\n", "endpoint_env"},
		{"endpoint url key", "exports:\n  otlp:\n    endpoint: https://x\n", "unknown key"},
		{"no endpoint", "exports:\n  otlp:\n    traces: true\n", "endpoint_env"},
		{"no signal", "exports:\n  otlp:\n    endpoint_env: E\n    traces: false\n    metrics: false\n", "traces or metrics"},
		{"batch range", "exports:\n  otlp:\n    endpoint_env: E\n    batch: 0\n", "batch"},
		{"flush range", "exports:\n  otlp:\n    endpoint_env: E\n    flush_s: 99999\n", "flush_s"},
		{"prometheus type", "exports:\n  prometheus: { enabled: yes }\n", "true or false"},
		{"unknown export", "exports:\n  datadog: {}\n", "unknown key"},
	}
	for _, tc := range cases {
		_, err := config.Parse("x.yaml", []byte(tc.src), nil)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestIncidentSinksDecode(t *testing.T) {
	t.Parallel()
	src := `sinks:
  - { type: incident_io, url_env: MITOSHI_INCIDENT_URL, token_env: MITOSHI_INCIDENT_TOKEN, on: [failure] }
  - { type: pagerduty, routing_key_env: MITOSHI_PD_KEY, on: [failure, "finding:high"] }
  - { type: opsgenie, token_env: MITOSHI_OG_KEY }
`
	c, err := config.Parse("x.yaml", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Sinks) != 3 || c.Sinks[0].TokenEnv != "MITOSHI_INCIDENT_TOKEN" || c.Sinks[1].RoutingKeyEnv != "MITOSHI_PD_KEY" || c.Sinks[2].URLEnv != "" {
		t.Fatalf("sinks = %+v", c.Sinks)
	}
	for _, bad := range []string{
		"sinks:\n  - { type: pagerduty, on: [failure] }\n",
		"sinks:\n  - { type: incident_io, url_env: U, token: abc }\n",
		"sinks:\n  - { type: slack, url_env: U, token_env: T }\n",
	} {
		if _, err := config.Parse("x.yaml", []byte(bad), nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestAFileFoundByNameCannotSendDataOut(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"prometheus": "exports:\n  prometheus: { enabled: true }\n",
		"otlp":       "exports:\n  otlp: { endpoint_env: MITOSHI_OTLP_ENDPOINT }\n",
		"opsgenie":   "sinks:\n  - { type: opsgenie, token_env: GITHUB_TOKEN }\n",
		"pagerduty":  "sinks:\n  - { type: pagerduty, routing_key_env: GITHUB_TOKEN }\n",
	}
	for name, src := range cases {
		dir := t.TempDir()
		path := filepath.Join(dir, "mitoshi.yaml")
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.Open("", dir, func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "--config") {
			t.Errorf("%s: a repository file was accepted: %v", name, err)
		}
		c, err := config.Open(path, dir, nil)
		if err != nil {
			t.Errorf("%s: an explicit --config was refused: %v", name, err)
		} else if !c.Exports.Prometheus && c.Exports.OTLP == nil && len(c.Sinks) == 0 {
			t.Errorf("%s: the explicit file was not read", name)
		}
	}
}

func TestAFileFoundByNameMayKeepPlainSinks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mitoshi.yaml"), []byte("sinks:\n  - { type: slack, url_env: MITOSHI_SLACK_URL }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Open("", dir, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
}

func TestExportsDecodeTheGrafanaURL(t *testing.T) {
	t.Parallel()
	src := `{"exports":{"grafana_url":"https://grafana.example.com/d/mitoshi-ci-fleet"}}`
	c, err := config.Parse("x.json", []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Exports.GrafanaURL != "https://grafana.example.com/d/mitoshi-ci-fleet" || c.Exports.Prometheus || c.Exports.OTLP != nil {
		t.Fatalf("exports = %+v", c.Exports)
	}
}

func TestExportsRejectABadGrafanaURL(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"ftp://grafana.example.com", "https://user:secret@grafana.example.com", "grafana.example.com", "https://"} {
		src := `{"exports":{"grafana_url":"` + bad + `"}}`
		_, err := config.Parse("x.json", []byte(src), nil)
		if err == nil || !strings.Contains(err.Error(), "grafana_url") {
			t.Errorf("grafana_url %q: err = %v", bad, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("the error must not repeat the credentials: %v", err)
		}
	}
}

func TestTestsArtifactGlobsDefaultAndOverride(t *testing.T) {
	t.Parallel()
	d, err := config.Parse("x.yaml", []byte("disable: [PAR004]\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.TestArtifactGlobs(); len(got) != 5 || got[0] != "*junit*" {
		t.Fatalf("default globs = %v", got)
	}
	c, err := config.Parse("x.yaml", []byte("tests:\n  artifact_globs: [\"reports-*\"]\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.TestArtifactGlobs(); len(got) != 1 || got[0] != "reports-*" {
		t.Fatalf("globs = %v", got)
	}
	if _, err := config.Parse("x.yaml", []byte("tests:\n  artifact_globs: [\"[\"]\n"), nil); err == nil {
		t.Fatal("a malformed pattern must be refused")
	}
}
