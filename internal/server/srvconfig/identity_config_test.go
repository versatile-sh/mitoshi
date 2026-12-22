package srvconfig

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
)

func oidcConfigDoc(identity string) string {
	return strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`,
		`"session_key_env": "MITOSHI_SESSION_KEY", "policy_file": "/etc/va/policy.json", "identity": `+identity, 1)
}

const goodIdentity = `{"provider": "oidc", "issuer": "https://idp.example.com/realms/acme", "client_id": "va",
  "client_secret_env": "MITOSHI_IDP_SECRET", "groups_claim": "roles", "scopes": ["openid", "email"], "scim_token_env": "MITOSHI_SCIM_TOKEN"}`

func TestIdentityDefaultsToGitHub(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	if c.Identity.Provider != "github" || c.Identity.GroupsClaim != "groups" || len(c.Identity.Scopes) != 3 {
		t.Fatalf("identity = %+v", c.Identity)
	}
}

func TestIdentityOIDCConfigAndSecrets(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(oidcConfigDoc(goodIdentity)))
	if err != nil {
		t.Fatal(err)
	}
	if c.Identity.GroupsClaim != "roles" || c.PolicyFile != "/etc/va/policy.json" {
		t.Fatalf("config = %+v", c)
	}
	env := map[string]string{
		"MITOSHI_WEBHOOK_SECRET": "w", "MITOSHI_CLIENT_SECRET": "c", "MITOSHI_SESSION_KEY": strings.Repeat("k", 32),
		"MITOSHI_IDP_SECRET": "idp", "MITOSHI_SCIM_TOKEN": strings.Repeat("s", 32),
	}
	s, err := c.Resolve(func(k string) string { return env[k] })
	if err != nil || s.IDPSecret.Get() != "idp" || s.SCIMToken.Get() != strings.Repeat("s", 32) {
		t.Fatalf("secrets = %+v err=%v", s, err)
	}
	env["MITOSHI_SCIM_TOKEN"] = "short"
	if _, err := c.Resolve(func(k string) string { return env[k] }); err == nil {
		t.Fatal("short SCIM token accepted")
	}
	env["MITOSHI_SCIM_TOKEN"] = strings.Repeat("s", 32)
	env["MITOSHI_IDP_SECRET"] = ""
	if _, err := c.Resolve(func(k string) string { return env[k] }); err == nil {
		t.Fatal("missing IDP secret accepted")
	}
}

func TestIdentityConfigRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, doc, want string
	}{
		{"unknown provider", strings.Replace(goodIdentity, `"oidc"`, `"saml"`, 1), "provider"},
		{"http issuer", strings.Replace(goodIdentity, "https://idp", "http://idp", 1), "https"},
		{"no client id", strings.Replace(goodIdentity, `"client_id": "va"`, `"client_id": ""`, 1), "client_id"},
		{"literal secret", strings.Replace(goodIdentity, `"MITOSHI_IDP_SECRET"`, `"s3cr3t-literal-value"`, 1), "client_secret_env"},
		{"literal scim token", strings.Replace(goodIdentity, `"MITOSHI_SCIM_TOKEN"`, `"scim-literal"`, 1), "scim_token_env"},
		{"no openid scope", strings.Replace(goodIdentity, `"openid", `, "", 1), "openid"},
	}
	for _, tc := range tests {
		_, err := ParseConfig(strings.NewReader(oidcConfigDoc(tc.doc)))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want containing %q", tc.name, err, tc.want)
		}
	}
	noPolicy := strings.Replace(oidcConfigDoc(goodIdentity), `"policy_file": "/etc/va/policy.json", `, "", 1)
	if _, err := ParseConfig(strings.NewReader(noPolicy)); err == nil || !strings.Contains(err.Error(), "policy_file") {
		t.Errorf("oidc without policy: %v", err)
	}
	scimOnGitHub := oidcConfigDoc(`{"provider": "github", "scim_token_env": "MITOSHI_SCIM_TOKEN"}`)
	if _, err := ParseConfig(strings.NewReader(scimOnGitHub)); err == nil {
		t.Error("scim token accepted with provider github")
	}
}

func scimRolesDoc(identity, auth string) string {
	return strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`,
		`"session_key_env": "MITOSHI_SESSION_KEY", "identity": `+identity+auth, 1)
}

func TestSCIMGroupRolesConfig(t *testing.T) {
	t.Parallel()
	withRoles := func(roles string) string {
		return strings.Replace(goodIdentity, `"scim_token_env": "MITOSHI_SCIM_TOKEN"`, `"scim_token_env": "MITOSHI_SCIM_TOKEN", "scim_group_roles": `+roles, 1)
	}
	bindings := `, "auth": {"bindings": [{"provider": "` + auth.LegacyIDPID + `", "group": "root", "role": "admin"}]}`
	good := `[{"group": "Platform Admins", "role": "admin"}, {"group": "Eng", "role": "viewer", "repos": ["acme/*"]}]`
	c, err := ParseConfig(strings.NewReader(scimRolesDoc(withRoles(good), bindings)))
	if err != nil || len(c.Identity.SCIMGroupRoles) != 2 || c.Identity.SCIMGroupRoles[1].Repos[0] != "acme/*" {
		t.Fatalf("good config: %+v %v", c.Identity.SCIMGroupRoles, err)
	}
	tests := []struct {
		name, doc, want string
	}{
		{"unknown role", scimRolesDoc(withRoles(`[{"group": "g", "role": "root"}]`), bindings), "role"},
		{"no group", scimRolesDoc(withRoles(`[{"group": " ", "role": "admin"}]`), bindings), "group"},
		{"bad glob", scimRolesDoc(withRoles(`[{"group": "g", "role": "admin", "repos": ["["]}]`), bindings), "glob"},
		{"no bindings", scimRolesDoc(withRoles(good), `, "policy_file": "/etc/va/policy.json"`), "auth.bindings"},
		{"no scim token", scimRolesDoc(strings.Replace(withRoles(good), `"scim_token_env": "MITOSHI_SCIM_TOKEN", `, "", 1), bindings), "scim_token_env"},
		{"unknown field", scimRolesDoc(withRoles(`[{"group": "g", "role": "admin", "extra": 1}]`), bindings), "extra"},
	}
	for _, tc := range tests {
		_, err := ParseConfig(strings.NewReader(tc.doc))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want containing %q", tc.name, err, tc.want)
		}
	}
}
