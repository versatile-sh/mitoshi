package auth

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestEveryPresetExpandsToAProvider(t *testing.T) {
	t.Parallel()
	want := map[string]struct{ tenant, issuer, groups string }{
		"okta":      {"acme.okta.com", "https://acme.okta.com", "groups"},
		"keycloak":  {"sso.acme.com/realms/acme", "https://sso.acme.com/realms/acme", "groups"},
		"entra":     {"11111111-2222-3333-4444-555555555555", "https://login.microsoftonline.com/11111111-2222-3333-4444-555555555555/v2.0", "groups"},
		"google":    {"", "https://accounts.google.com", "groups"},
		"auth0":     {"https://acme.eu.auth0.com/", "https://acme.eu.auth0.com/", "groups"},
		"ping":      {"auth.pingone.eu/11111111-2222-3333-4444-555555555555", "https://auth.pingone.eu/11111111-2222-3333-4444-555555555555/as", "groups"},
		"onelogin":  {"acme.onelogin.com", "https://acme.onelogin.com/oidc/2", "groups"},
		"jumpcloud": {"", "https://oauth.id.jumpcloud.com/", "groups"},
		"authentik": {"auth.acme.com/application/o/mitoshi/", "https://auth.acme.com/application/o/mitoshi/", "groups"},
		"zitadel":   {"acme-x1y2z3.us1.zitadel.cloud", "https://acme-x1y2z3.us1.zitadel.cloud", "urn:zitadel:iam:org:project:roles"},
		"gitlab":    {"", "https://gitlab.com", "groups_direct"},
		"cognito":   {"eu-west-1_AbCdEfGhI", "https://cognito-idp.eu-west-1.amazonaws.com/eu-west-1_AbCdEfGhI", "cognito:groups"},
		"adfs":      {"fs.acme.com", "https://fs.acme.com/adfs", "group"},
	}
	for _, p := range Presets() {
		if p.Kind == kindOIDCGeneric {
			continue
		}
		w, ok := want[p.Kind]
		if !ok {
			t.Errorf("%s: the test does not know this preset", p.Kind)
			continue
		}
		out, err := ExpandProviders([]ProviderConfig{{Kind: p.Kind, Tenant: w.tenant, ClientID: "c", ClientSecretEnv: "S"}})
		if err != nil {
			t.Errorf("%s: %v", p.Kind, err)
			continue
		}
		got := out[0]
		if got.Issuer != w.issuer || got.GroupsClaim != w.groups || got.ID != p.Kind || got.DisplayName != p.Name || !slices.Contains(got.Scopes, "openid") || got.Logout != LogoutHere {
			t.Errorf("%s: %+v", p.Kind, got)
		}
		if p.Tenant == "" && p.DefaultTenant == "" {
			t.Errorf("%s: says nothing about its tenant", p.Kind)
		}
	}
}

func TestAPresetNeverAcceptsAnAddressAsTenant(t *testing.T) {
	t.Parallel()
	for _, tenant := range []string{"acme.okta.com?x=1", "user@acme.okta.com", "acme.okta.com#f", "http://acme.okta.com", "a b", "../x", "acme.okta.com/../evil", "{tenant}"} {
		out, err := ExpandProviders([]ProviderConfig{{Kind: "okta", Tenant: tenant, ClientID: "c", ClientSecretEnv: "S"}})
		if err == nil {
			t.Errorf("%q: accepted as %s", tenant, out[0].Issuer)
		}
	}
}

func TestEveryPresetHasAGuide(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile("../../../" + guidePage)
	if err != nil {
		t.Fatal(err)
	}
	anchors := map[string]bool{}
	drop := regexp.MustCompile(`[^a-z0-9 -]`)
	for line := range strings.Lines(string(page)) {
		if title, ok := strings.CutPrefix(line, "## "); ok {
			anchors[strings.ReplaceAll(drop.ReplaceAllString(strings.ToLower(strings.TrimSpace(title)), ""), " ", "-")] = true
		}
	}
	kinds := []string{GitHubProvider}
	for _, p := range Presets() {
		kinds = append(kinds, p.Kind)
	}
	for _, kind := range kinds {
		if _, anchor, _ := strings.Cut(GuideOf(kind), "#"); !anchors[anchor] {
			t.Errorf("%s: no section %q in %s", kind, anchor, guidePage)
		}
	}
}

func TestLevelRules(t *testing.T) {
	t.Parallel()
	rule := LevelConfig{ACR: []string{"gold", "silver"}, AMR: []string{"mfa"}}.Level()
	cases := []struct {
		acr  string
		amr  []string
		want bool
	}{
		{"gold", []string{"pwd", "mfa"}, true}, {"silver", []string{"mfa"}, true}, {"bronze", []string{"mfa"}, false},
		{"gold", nil, false}, {"", []string{"mfa"}, false}, {"Gold", []string{"mfa"}, false}, {"gold", []string{"MFA"}, false},
	}
	for _, tc := range cases {
		if got := rule.Holds(tc.acr, tc.amr); got != tc.want {
			t.Errorf("acr %q amr %v = %v", tc.acr, tc.amr, got)
		}
	}
	if !(Level{}).Holds("", nil) || (Level{}).Life() != maxIDPAge {
		t.Error("an empty rule asks for nothing and keeps the limit of twelve hours")
	}
}
