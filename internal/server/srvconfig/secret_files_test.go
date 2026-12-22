package srvconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func authDoc(section string) string {
	return strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`, `"session_key_env": "MITOSHI_SESSION_KEY", "auth": `+section, 1)
}

func baseEnv(extra map[string]string) func(string) string {
	env := map[string]string{"MITOSHI_WEBHOOK_SECRET": "w", "MITOSHI_CLIENT_SECRET": "c", "MITOSHI_SESSION_KEY": strings.Repeat("k", 32)}
	for k, v := range extra {
		env[k] = v
	}
	return func(name string) string { return env[name] }
}

func put(t *testing.T, path, text string, ago time.Duration) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-ago)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func TestProviderSecretsComeFromFilesAndFollowThem(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	secret, token := filepath.Join(dir, "okta"), filepath.Join(dir, "scim")
	put(t, secret, "first\n", time.Hour)
	put(t, token, strings.Repeat("a", 40)+"\n"+strings.Repeat("b", 40)+"\n", time.Hour)
	c, err := ParseConfig(strings.NewReader(authDoc(fmt.Sprintf(`{
	  "providers": [{"kind": "github"}, {"kind": "okta", "tenant": "acme.okta.com", "client_id": "c", "client_secret_file": %q}],
	  "bindings": [{"provider": "okta", "group": "root", "role": "admin"}],
	  "scim": {"token_file": %q, "group_roles": [{"group": "eng", "role": "viewer"}]}}`, secret, token))))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.SCIM(); got.Provider != "okta" || len(got.GroupRoles) != 1 {
		t.Fatalf("scim = %+v", got)
	}
	s, err := c.Resolve(baseEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if s.Providers["okta"].Get() != "first" || len(s.SCIMToken.Lines()) != 2 {
		t.Fatal("the files were not read")
	}
	var told []string
	s.OnError(func(err error) { told = append(told, err.Error()) })
	s.Providers["okta"].Every(0)
	s.SCIMToken.Every(0)
	put(t, secret, "second\n", 0)
	if s.Providers["okta"].Get() != "second" {
		t.Fatal("a changed secret file is not followed")
	}
	put(t, token, "too short\n", 0)
	if len(s.SCIMToken.Lines()) != 2 || len(told) != 1 || !strings.Contains(told[0], "32 bytes") || strings.Contains(told[0], "too short") {
		t.Fatalf("a token that is too short must be refused and told without its text: %v", told)
	}
}

func TestSessionKeyRotatesWithoutARestart(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "session")
	first, second := strings.Repeat("1", 40), strings.Repeat("2", 40)
	put(t, path, first+"\n", time.Hour)
	doc := strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`, fmt.Sprintf(`"session_key_file": %q`, path), 1)
	c, err := ParseConfig(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.Resolve(baseEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(s.Session.Keys()[0]) != first {
		t.Fatal("the key of the file is not in use")
	}
	s.Session.Every(0)
	put(t, path, second+"\n"+first+"\n", 0)
	keys := s.Session.Keys()
	if string(keys[0]) != second || string(keys[1]) != first {
		t.Fatal("the first line must sign and the others must still verify")
	}
}

func TestAuthSectionRefusals(t *testing.T) {
	t.Parallel()
	okta := func(more string) string {
		return `{"providers": [{"kind": "github"}, {"kind": "okta", "tenant": "acme.okta.com", "client_id": "c", "client_secret_env": "OKTA_SECRET"` + more + `}]`
	}
	bound := `, "bindings": [{"provider": "okta", "group": "root", "role": "admin"}]`
	tests := []struct{ name, auth, want string }{
		{"two secrets", okta(`, "client_secret_file": "/s"`) + "}", "not both"},
		{"age above the limit", okta(`, "require": {"max_age_minutes": 5000}`) + "}", "max_age_minutes"},
		{"negative age", okta(`, "require": {"max_age_minutes": -1}`) + "}", "max_age_minutes"},
		{"class with a space", okta(`, "require": {"acr": ["a b"]}`) + "}", "require.acr"},
		{"empty factor", okta(`, "require": {"amr": [""]}`) + "}", "require.amr"},
		{"unknown sign-out", okta(`, "logout": "everywhere"`) + "}", "logout must be"},
		{"level of GitHub", `{"providers": [{"kind": "github", "require": {"amr": ["mfa"]}}]}`, "GitHub reports neither"},
		{"unknown product", `{"providers": [{"kind": "acme-sso", "issuer": "https://a.example", "client_id": "c", "client_secret_env": "S"}]}`, "kind must be"},
		{"wrong pool", `{"providers": [{"kind": "cognito", "tenant": "pool", "client_id": "c", "client_secret_env": "S"}]}`, "user pool id"},
		{"discovery address", `{"providers": [{"kind": "oidc", "issuer": "https://a.example/.well-known/openid-configuration", "client_id": "c", "client_secret_env": "S"}]}`, "address before"},
		{"scim without a token", okta("") + bound + `, "scim": {"provider": "okta"}}`, "token_env or token_file"},
		{"scim of GitHub", okta("") + bound + `, "scim": {"provider": "github", "token_env": "SCIM_TOKEN"}}`, "not an OpenID Connect provider"},
		{"scim without a provider", `{"providers": [{"kind": "github"}], "scim": {"token_env": "SCIM_TOKEN"}}`, "needs an OpenID Connect provider"},
		{"scim roles without bindings", okta("") + `, "scim": {"token_env": "SCIM_TOKEN", "group_roles": [{"group": "g", "role": "admin"}]}}`, "auth.bindings"},
		{"scim token in the file", okta("") + bound + `, "scim": {"token_env": "not-a-name"}}`, "auth.scim.token_env"},
		{"two scim tokens", okta("") + bound + `, "scim": {"token_env": "SCIM_TOKEN", "token_file": "/t"}}`, "not both"},
	}
	for _, tc := range tests {
		if _, err := ParseConfig(strings.NewReader(authDoc(tc.auth))); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	two := `{"providers": [{"kind": "okta", "tenant": "acme.okta.com", "client_id": "c", "client_secret_env": "A"},
	  {"kind": "google", "client_id": "c", "client_secret_env": "B"}], "scim": {"token_env": "SCIM_TOKEN"}}`
	if _, err := ParseConfig(strings.NewReader(authDoc(two))); err == nil || !strings.Contains(err.Error(), "okta, google") {
		t.Errorf("two providers: %v", err)
	}
	both := strings.Replace(oidcConfigDoc(goodIdentity), `"identity":`, `"auth": {"scim": {"token_env": "SCIM_TOKEN"}}, "identity":`, 1)
	if _, err := ParseConfig(strings.NewReader(both)); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Errorf("two scim forms: %v", err)
	}
}

func TestNoSignInProviderIsEverRequired(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.Resolve(baseEnv(nil))
	if err != nil || c.Identity.Provider != "github" || len(c.Auth.Providers) != 0 || s.IDPSecret != nil || s.SCIMToken != nil {
		t.Fatalf("GitHub alone must be enough: %+v %v", c.Identity, err)
	}
}
