package auth

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Preset is what Mitoshi knows about one identity provider: only data on top of the generic OpenID Connect client.
type Preset struct {
	Kind          string
	Name          string
	Issuer        string
	Tenant        string
	DefaultTenant string
	Scopes        []string
	GroupsClaim   string
	GroupKeys     bool
	Claims        []string
	LogoutReturn  string
	Guide         string
}

const (
	tenantMark      = "{tenant}"
	regionMark      = "{region}"
	defaultGroups   = "groups"
	defaultLogoutTo = "post_logout_redirect_uri"
	guidePage       = "docs/AUTH-PROVIDERS.md"
)

var presets = []Preset{
	{Kind: "oidc", Name: "Single sign-on", GroupsClaim: defaultGroups, Guide: "any-other-provider"},
	{Kind: "okta", Name: "Okta", Issuer: "https://{tenant}", Tenant: "the Okta domain, as acme.okta.com", Scopes: []string{"groups"}, GroupsClaim: defaultGroups, Guide: "okta"},
	{Kind: "keycloak", Name: "Keycloak", Issuer: "https://{tenant}", Tenant: "the host and the realm path, as sso.acme.com/realms/acme", GroupsClaim: defaultGroups, Guide: "keycloak"},
	{Kind: "entra", Name: "Microsoft Entra ID", Issuer: "https://login.microsoftonline.com/{tenant}/v2.0", Tenant: "the directory (tenant) id", GroupsClaim: defaultGroups, Guide: "microsoft-entra-id"},
	{Kind: "google", Name: "Google", Issuer: "https://{tenant}", DefaultTenant: "accounts.google.com", GroupsClaim: defaultGroups, Claims: []string{"auth_time"}, Guide: "google"},
	{Kind: "auth0", Name: "Auth0", Issuer: "https://{tenant}/", Tenant: "the tenant domain, as acme.eu.auth0.com", GroupsClaim: defaultGroups, Guide: "auth0"},
	{Kind: "ping", Name: "PingOne", Issuer: "https://{tenant}/as", Tenant: "the host and the environment id, as auth.pingone.eu/11111111-2222-3333-4444-555555555555", GroupsClaim: defaultGroups, Guide: "pingone-and-pingfederate"},
	{Kind: "onelogin", Name: "OneLogin", Issuer: "https://{tenant}/oidc/2", Tenant: "the OneLogin domain, as acme.onelogin.com", Scopes: []string{"groups"}, GroupsClaim: defaultGroups, Guide: "onelogin"},
	{Kind: "jumpcloud", Name: "JumpCloud", Issuer: "https://{tenant}/", DefaultTenant: "oauth.id.jumpcloud.com", GroupsClaim: defaultGroups, Guide: "jumpcloud"},
	{Kind: "authentik", Name: "authentik", Issuer: "https://{tenant}/", Tenant: "the host and the application path, as auth.acme.com/application/o/mitoshi", GroupsClaim: defaultGroups, Guide: "authentik"},
	{Kind: "zitadel", Name: "ZITADEL", Issuer: "https://{tenant}", Tenant: "the instance domain, as acme-x1y2z3.us1.zitadel.cloud", GroupsClaim: "urn:zitadel:iam:org:project:roles", GroupKeys: true, Guide: "zitadel"},
	{Kind: "gitlab", Name: "GitLab", Issuer: "https://{tenant}", DefaultTenant: "gitlab.com", GroupsClaim: "groups_direct", Guide: "gitlab"},
	{Kind: "cognito", Name: "Amazon Cognito", Issuer: "https://cognito-idp.{region}.amazonaws.com/{tenant}", Tenant: "the user pool id, as eu-west-1_AbCdEfGhI", GroupsClaim: "cognito:groups", LogoutReturn: "logout_uri", Guide: "amazon-cognito"},
	{Kind: "adfs", Name: "AD FS", Issuer: "https://{tenant}/adfs", Tenant: "the federation service name, as fs.acme.com", Scopes: []string{"allatclaims"}, GroupsClaim: "group", Guide: "ad-fs"},
}

// Presets lists the identity providers with a preset, the generic one first.
func Presets() []Preset { return slices.Clone(presets) }

func presetOf(kind string) (Preset, bool) {
	i := slices.IndexFunc(presets, func(p Preset) bool { return p.Kind == kind })
	if i < 0 {
		return Preset{}, false
	}
	return presets[i], true
}

func presetKinds() string {
	kinds := []string{GitHubProvider}
	for _, p := range presets {
		kinds = append(kinds, p.Kind)
	}
	last := len(kinds) - 1
	return strings.Join(kinds[:last], ", ") + " or " + kinds[last]
}

// GuideOf is the page with the exact fields to fill at the provider of a kind.
func GuideOf(kind string) string {
	if p, ok := presetOf(kind); ok {
		return guidePage + "#" + p.Guide
	}
	return guidePage + "#github"
}

var (
	multiTenantEntra = []string{"common", "organizations", "consumers"}
	tenantText       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(:[0-9]{1,5})?(/[A-Za-z0-9._~-]+)*$`)
	poolID           = regexp.MustCompile(`^([a-z]{2}(?:-[a-z]+)+-[0-9])_[A-Za-z0-9]+$`)
)

func (p Preset) issuerOf(id, tenant string) (string, error) {
	fail := func(format string, a ...any) (string, error) {
		return "", fmt.Errorf("config: auth.providers %q: "+format, append([]any{id}, a...)...)
	}
	if p.Issuer == "" {
		return fail("%s needs issuer, the address that the provider signs with", p.Kind)
	}
	t := strings.Trim(strings.TrimPrefix(strings.TrimSpace(tenant), "https://"), "/")
	if t == "" {
		t = p.DefaultTenant
	}
	switch {
	case t == "":
		return fail("%s needs issuer or tenant; tenant is %s", p.Kind, p.Tenant)
	case !tenantText.MatchString(t) || strings.Contains(t, ".."):
		return fail("tenant is not valid; it is %s", p.Tenant)
	case p.Kind == kindEntra && slices.Contains(multiTenantEntra, strings.ToLower(t)):
		return fail("entra needs a tenant-specific issuer, never %q", t)
	}
	region := ""
	if strings.Contains(p.Issuer, regionMark) {
		m := poolID.FindStringSubmatch(t)
		if m == nil {
			return fail("tenant is not valid; it is %s", p.Tenant)
		}
		region = m[1]
	}
	return strings.NewReplacer(tenantMark, t, regionMark, region).Replace(p.Issuer), nil
}
