package srvconfig

import (
	"strings"
	"testing"
)

func TestParseConfigAuthSection(t *testing.T) {
	t.Parallel()
	doc := strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`, `"session_key_env": "MITOSHI_SESSION_KEY",
  "auth": {
    "providers": [
      {"kind": "github"},
      {"id": "okta", "kind": "okta", "tenant": "acme.okta.com", "client_id": "c", "client_secret_env": "OKTA_SECRET"}
    ],
    "bindings": [
      {"provider": "github", "github_org": "acme", "role": "viewer"},
      {"provider": "okta", "group": "platform", "role": "admin", "repos": "acme/*"}
    ]
  }`, 1)
	c, err := ParseConfig(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Auth.Providers) != 2 || c.Auth.Providers[1].Issuer != "https://acme.okta.com" || len(c.Auth.Bindings) != 2 {
		t.Fatalf("auth = %+v", c.Auth)
	}
	secrets, err := c.Resolve(func(name string) string {
		return map[string]string{
			"MITOSHI_WEBHOOK_SECRET": "w", "MITOSHI_CLIENT_SECRET": "c", "OKTA_SECRET": "okta-secret",
			"MITOSHI_SESSION_KEY": "0123456789abcdef0123456789abcdef",
		}[name]
	})
	if err != nil || secrets.Providers["okta"].Get() != "okta-secret" {
		t.Fatalf("secrets = %+v %v", secrets, err)
	}
	if _, err := c.Resolve(func(string) string { return "" }); err == nil {
		t.Fatal("a missing variable must be refused")
	}
}

func TestParseConfigAuthRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, auth, want string
	}{
		{"binding for unknown provider", `{"bindings":[{"provider":"okta","group":"a","role":"viewer"}]}`, "unknown provider"},
		{"binding without condition", `{"bindings":[{"provider":"github","role":"viewer"}]}`, "exactly one"},
		{"unknown field", `{"providers":[{"kind":"github","secret":"x"}]}`, "unknown field"},
	}
	for _, tc := range tests {
		doc := strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`, `"session_key_env": "MITOSHI_SESSION_KEY", "auth": `+tc.auth, 1)
		_, err := ParseConfig(strings.NewReader(doc))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	both := strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`, `"session_key_env": "MITOSHI_SESSION_KEY",
  "policy_file": "/p.json",
  "identity": {"provider": "oidc", "issuer": "https://i.example", "client_id": "c", "client_secret_env": "I_SECRET"},
  "auth": {"providers": [{"kind": "github"}]}`, 1)
	if _, err := ParseConfig(strings.NewReader(both)); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both = %v", err)
	}
}
