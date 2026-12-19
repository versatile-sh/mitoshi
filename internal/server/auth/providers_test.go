package auth

import (
	"strings"
	"testing"
)

func TestExpandProvidersPresets(t *testing.T) {
	t.Parallel()
	got, err := ExpandProviders([]ProviderConfig{
		{Kind: "github"},
		{ID: "okta", Kind: "okta", Tenant: "acme.okta.com", ClientID: "c1", ClientSecretEnv: "OKTA_SECRET"},
		{ID: "kc", Kind: "keycloak", Tenant: "sso.acme.com/realms/acme", ClientID: "c2", ClientSecretEnv: "KC_SECRET"},
		{ID: "entra", Kind: "entra", Tenant: "11111111-2222-3333-4444-555555555555", ClientID: "c3", ClientSecretEnv: "ENTRA_SECRET"},
		{ID: "google", Kind: "google", ClientID: "c4", ClientSecretEnv: "GOOGLE_SECRET"},
		{ID: "corp", Kind: "oidc", Issuer: "https://idp.acme.com", ClientID: "c5", ClientSecretEnv: "CORP_SECRET", Scopes: []string{"openid"}, GroupsClaim: "roles"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ issuer, name, claim string }{
		"github": {"", "GitHub", ""},
		"okta":   {"https://acme.okta.com", "Okta", "groups"},
		"kc":     {"https://sso.acme.com/realms/acme", "Keycloak", "groups"},
		"entra":  {"https://login.microsoftonline.com/11111111-2222-3333-4444-555555555555/v2.0", "Microsoft Entra ID", "groups"},
		"google": {"https://accounts.google.com", "Google", "groups"},
		"corp":   {"https://idp.acme.com", "Single sign-on", "roles"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d providers", len(got))
	}
	for _, p := range got {
		w := want[p.ID]
		if p.Issuer != w.issuer || p.DisplayName != w.name || p.GroupsClaim != w.claim {
			t.Errorf("%s = issuer %q name %q claim %q", p.ID, p.Issuer, p.DisplayName, p.GroupsClaim)
		}
		if p.IsOIDC() && p.Scopes[0] != "openid" {
			t.Errorf("%s scopes = %v", p.ID, p.Scopes)
		}
	}
	if !strings.Contains(strings.Join(got[1].Scopes, " "), "groups") {
		t.Fatalf("okta scopes = %v", got[1].Scopes)
	}
}

func TestExpandProvidersRefuses(t *testing.T) {
	t.Parallel()
	oidc := ProviderConfig{ID: "a", Kind: "oidc", Issuer: "https://i.example", ClientID: "c", ClientSecretEnv: "A_SECRET"}
	tests := []struct {
		name string
		in   []ProviderConfig
		want string
	}{
		{"unknown kind", []ProviderConfig{{ID: "a", Kind: "saml"}}, "kind must be"},
		{"literal secret", []ProviderConfig{{ID: "a", Kind: "oidc", Issuer: "https://i.example", ClientID: "c", ClientSecretEnv: "s3cr3t-value"}}, "never hold the secret"},
		{"http issuer", []ProviderConfig{{ID: "a", Kind: "oidc", Issuer: "http://i.example", ClientID: "c", ClientSecretEnv: "A_SECRET"}}, "https"},
		{"entra common", []ProviderConfig{{ID: "e", Kind: "entra", Tenant: "common", ClientID: "c", ClientSecretEnv: "E_SECRET"}}, "tenant-specific"},
		{"okta without tenant", []ProviderConfig{{ID: "o", Kind: "okta", ClientID: "c", ClientSecretEnv: "O_SECRET"}}, "issuer or tenant"},
		{"duplicate", []ProviderConfig{oidc, oidc}, "duplicate"},
		{"reserved id", []ProviderConfig{{ID: "github", Kind: "oidc", Issuer: "https://i.example", ClientID: "c", ClientSecretEnv: "A_SECRET"}}, "reserved"},
		{"github with a client", []ProviderConfig{{Kind: "github", ClientID: "x"}}, "github section"},
		{"missing client id", []ProviderConfig{{ID: "a", Kind: "oidc", Issuer: "https://i.example", ClientSecretEnv: "A_SECRET"}}, "client_id"},
		{"openid scope missing", []ProviderConfig{{ID: "a", Kind: "oidc", Issuer: "https://i.example", ClientID: "c", ClientSecretEnv: "A_SECRET", Scopes: []string{"email"}}}, "openid"},
	}
	for _, tc := range tests {
		_, err := ExpandProviders(tc.in)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), "s3cr3t-value") {
			t.Errorf("%s: error leaks the value", tc.name)
		}
	}
}
