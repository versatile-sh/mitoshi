package srvconfig

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
)

const validConfig = `{
  "listen": "0.0.0.0:8443",
  "public_url": "https://va.example.com",
  "trusted_proxies": ["10.0.0.0/8", "192.0.2.1"],
  "repos": ["acme/*", "other/tool"],
  "github": {
    "app_id": 1, "private_key_file": "/etc/va/app.pem", "installation_id": 2,
    "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET", "client_id": "Iv1.abc", "client_secret_env": "MITOSHI_CLIENT_SECRET"
  },
  "session_key_env": "MITOSHI_SESSION_KEY"
}`

func TestParseConfigDefaults(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	if c.Store != "memory" || c.RetentionDays.Samples != 30 || c.RetentionDays.Analyses != 365 ||
		c.OIDC.Issuer != oidc.DefaultIssuer || c.OIDC.Audience != "mitoshi" {
		t.Fatalf("defaults = %+v", c)
	}
	p, err := c.Prefixes()
	if err != nil || len(p) != 2 || p[1].Bits() != 32 {
		t.Fatalf("prefixes = %v %v", p, err)
	}
}

func TestParseConfigRefusesLiteralSecrets(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, from, to, want string
	}{
		{"webhook secret literal", `"MITOSHI_WEBHOOK_SECRET"`, `"whsec_9f8e7d6c5b4a"`, "github.webhook_secret_env"},
		{"client secret literal", `"MITOSHI_CLIENT_SECRET"`, `"gho_literalsecretvalue"`, "github.client_secret_env"},
		{"session key literal", `"MITOSHI_SESSION_KEY"`, `"0123456789abcdef0123456789abcdef"`, "session_key_env"},
		{"lowercase env name", `"MITOSHI_SESSION_KEY"`, `"mitoshi_session_key"`, "session_key_env"},
		{"private key inline", `"/etc/va/app.pem"`, `"-----BEGIN RSA PRIVATE KEY-----"`, "private_key_file"},
	}
	for _, tc := range tests {
		doc := strings.Replace(validConfig, tc.from, tc.to, 1)
		_, err := ParseConfig(strings.NewReader(doc))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v", tc.name, err)
			continue
		}
		if strings.Contains(err.Error(), "whsec_") || strings.Contains(err.Error(), "gho_") || strings.Contains(err.Error(), "0123456789abcdef") {
			t.Errorf("%s: error leaks the value: %v", tc.name, err)
		}
	}
}

func TestParseConfigRejectsInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, from, to string
	}{
		{"unknown field (inline secret key)", `"session_key_env"`, `"session_key": "x", "session_key_env"`},
		{"http issuer", `"session_key_env": "MITOSHI_SESSION_KEY"`, `"session_key_env": "MITOSHI_SESSION_KEY", "oidc": {"issuer": "http://x.example"}`},
		{"empty allowlist", `["acme/*", "other/tool"]`, `[]`},
		{"bad repo entry", `"other/tool"`, `"not a repo"`},
		{"bad proxy", `"192.0.2.1"`, `"nope"`},
		{"tls half set", `"listen"`, `"tls_cert": "/c.pem", "listen"`},
		{"partial app", `"app_id": 1,`, ``},
		{"relative public url", `"https://va.example.com"`, `"va.example.com"`},
	}
	for _, tc := range tests {
		doc := strings.Replace(validConfig, tc.from, tc.to, 1)
		if _, err := ParseConfig(strings.NewReader(doc)); err == nil {
			t.Errorf("%s: accepted", tc.name)
		}
	}
}

func TestResolveSecrets(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"MITOSHI_WEBHOOK_SECRET": "w", "MITOSHI_CLIENT_SECRET": "c", "MITOSHI_SESSION_KEY": strings.Repeat("k", 32),
	}
	s, err := c.Resolve(func(k string) string { return env[k] })
	if err != nil || string(s.Webhook) != "w" || s.ClientSecret.Get() != "c" || len(s.Session.Keys()[0]) != 32 {
		t.Fatalf("resolve = %+v %v", s, err)
	}
	for _, drop := range []string{"MITOSHI_WEBHOOK_SECRET", "MITOSHI_CLIENT_SECRET", "MITOSHI_SESSION_KEY"} {
		cp := map[string]string{}
		for k, v := range env {
			if k != drop {
				cp[k] = v
			}
		}
		if _, err := c.Resolve(func(k string) string { return cp[k] }); err == nil || !strings.Contains(err.Error(), drop) {
			t.Errorf("missing %s: err = %v", drop, err)
		}
	}
	env["MITOSHI_SESSION_KEY"] = "short"
	if _, err := c.Resolve(func(k string) string { return env[k] }); err == nil {
		t.Error("short session key accepted")
	}
}

func TestWebBase(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"":                                "https://github.com",
		"https://api.github.com":          "https://github.com",
		"https://ghe.example.com/api/v3/": "https://ghe.example.com",
	}
	for in, want := range tests {
		if got := WebBase(in); got != want {
			t.Errorf("webBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHostAllowed(t *testing.T) {
	t.Parallel()
	if !httpx.HostAllowed("localhost:1", "1") || httpx.HostAllowed("0.0.0.0:1", "1") || httpx.HostAllowed("[fe80::1]:1", "1") {
		t.Fatal("host allowlist wrong")
	}
}

func TestParseConfigDiscover(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Discover.On() || c.Discover.Budget() != fleet.DefaultAPIBudget {
		t.Fatalf("defaults = %+v", c.Discover)
	}
	off := strings.Replace(validConfig, `"session_key_env"`, `"discover": {"enabled": false, "orgs": ["acme"], "max_repos": 50, "api_budget": 0}, "session_key_env"`, 1)
	c, err = ParseConfig(strings.NewReader(off))
	if err != nil {
		t.Fatal(err)
	}
	if c.Discover.On() || c.Discover.MaxRepos != 50 || c.Discover.Budget() != 0 {
		t.Fatalf("explicit = %+v", c.Discover)
	}
	bad := strings.Replace(validConfig, `"session_key_env"`, `"discover": {"max_repos": 9999}, "session_key_env"`, 1)
	if _, err := ParseConfig(strings.NewReader(bad)); err == nil {
		t.Fatal("max_repos above the follow cap accepted")
	}
}

func TestParseConfigGitHubActionsWriteIsOffByDefault(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(validConfig))
	if err != nil || c.GitHub.Actions.Write {
		t.Fatalf("default write = %v err = %v", c.GitHub.Actions.Write, err)
	}
	on := strings.Replace(validConfig, `"client_id": "Iv1.abc",`, `"client_id": "Iv1.abc", "actions": {"write": true, "approve": true},`, 1)
	c, err = ParseConfig(strings.NewReader(on))
	if err != nil || !c.GitHub.Actions.Write || !c.GitHub.Actions.Approve {
		t.Fatalf("write = %v err = %v", c.GitHub.Actions.Write, err)
	}
}
