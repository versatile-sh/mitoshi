package auth

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// Provider kinds and ids the sign-in configuration accepts.
const (
	kindOIDCGeneric = "oidc"
	kindOkta        = "okta"
	kindKeycloak    = "keycloak"
	kindEntra       = "entra"
	kindGoogle      = "google"
	GitHubProvider  = "github"
	LegacyIDPID     = "idp"
	maxProviders    = 16
)

// ProviderConfig is one sign-in method of the team server; secrets are named by environment variable, never held.
type ProviderConfig struct {
	ID              string   `json:"id"`
	Kind            string   `json:"kind"`
	DisplayName     string   `json:"display_name,omitempty"`
	Issuer          string   `json:"issuer,omitempty"`
	Tenant          string   `json:"tenant,omitempty"`
	ClientID        string   `json:"client_id,omitempty"`
	ClientSecretEnv string   `json:"client_secret_env,omitempty"`
	Scopes          []string `json:"scopes,omitempty"`
	GroupsClaim     string   `json:"groups_claim,omitempty"`
}

// ProviderInfo is the public description of a provider shown on the login page; it never carries a secret.
type ProviderInfo struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	DisplayName string `json:"display_name"`
	LoginURL    string `json:"login_url"`
}

// IsOIDC reports whether the provider signs in through OpenID Connect rather than GitHub.
func (p ProviderConfig) IsOIDC() bool { return p.Kind != GitHubProvider }

// Info is the public description of the provider.
func (p ProviderConfig) Info() ProviderInfo {
	return ProviderInfo{ID: p.ID, Kind: p.Kind, DisplayName: p.DisplayName, LoginURL: "/auth/login/" + p.ID}
}

var multiTenantEntra = []string{"common", "organizations", "consumers"}

func presetIssuer(p ProviderConfig) (string, error) {
	if p.Issuer != "" {
		return p.Issuer, nil
	}
	t := strings.Trim(strings.TrimSpace(p.Tenant), "/")
	switch p.Kind {
	case kindGoogle:
		return "https://accounts.google.com", nil
	case kindOkta, kindKeycloak:
		if t == "" {
			return "", fmt.Errorf("config: auth.providers %q: %s needs issuer or tenant", p.ID, p.Kind)
		}
		return "https://" + t, nil
	case kindEntra:
		if t == "" {
			return "", fmt.Errorf("config: auth.providers %q: entra needs issuer or tenant", p.ID)
		}
		if slices.Contains(multiTenantEntra, strings.ToLower(t)) {
			return "", fmt.Errorf("config: auth.providers %q: entra needs a tenant-specific issuer, never %q", p.ID, t)
		}
		return "https://login.microsoftonline.com/" + t + "/v2.0", nil
	}
	return "", fmt.Errorf("config: auth.providers %q: oidc needs issuer", p.ID)
}

func presetDefaults(p *ProviderConfig) {
	names := map[string]string{
		kindOkta: "Okta", kindKeycloak: "Keycloak", kindEntra: "Microsoft Entra ID",
		kindGoogle: "Google", kindOIDCGeneric: "Single sign-on", GitHubProvider: "GitHub",
	}
	if p.DisplayName == "" {
		p.DisplayName = names[p.Kind]
	}
	if p.GroupsClaim == "" && p.IsOIDC() {
		p.GroupsClaim = "groups"
	}
	if len(p.Scopes) == 0 && p.IsOIDC() {
		p.Scopes = []string{"openid", "email", "profile"}
		if p.Kind == kindOkta {
			p.Scopes = append(p.Scopes, "groups")
		}
	}
}

func (p ProviderConfig) validate() error {
	if !rbac.ProviderID.MatchString(p.ID) {
		return fmt.Errorf("config: auth.providers id %q must be 1-32 lowercase letters, digits or dashes", p.ID)
	}
	if len(p.DisplayName) > 64 {
		return fmt.Errorf("config: auth.providers %q: display_name is too long", p.ID)
	}
	if !p.IsOIDC() {
		if p.ID != GitHubProvider {
			return fmt.Errorf("config: auth.providers %q: the github provider id must be %q", p.ID, GitHubProvider)
		}
		if p.Issuer != "" || p.Tenant != "" || p.GroupsClaim != "" || p.ClientID != "" || p.ClientSecretEnv != "" {
			return errors.New("config: auth.providers github takes its client from the github section; set only id, kind, display_name and scopes")
		}
		return nil
	}
	if p.ID == GitHubProvider || p.ID == LegacyIDPID {
		return fmt.Errorf("config: auth.providers id %q is reserved", p.ID)
	}
	if iu, err := url.Parse(p.Issuer); err != nil || iu.Scheme != "https" || iu.Host == "" {
		return fmt.Errorf("config: auth.providers %q: issuer must be an https URL", p.ID)
	}
	if p.ClientID == "" {
		return fmt.Errorf("config: auth.providers %q: client_id is required", p.ID)
	}
	if !core.EnvName.MatchString(p.ClientSecretEnv) {
		return fmt.Errorf("config: auth.providers %q: client_secret_env must name an environment variable, never hold the secret", p.ID)
	}
	if !slices.Contains(p.Scopes, "openid") {
		return fmt.Errorf("config: auth.providers %q: scopes must include openid", p.ID)
	}
	return nil
}

// ExpandProviders applies the preset of every entry (okta, keycloak, entra, google), fills defaults and validates the list.
func ExpandProviders(in []ProviderConfig) ([]ProviderConfig, error) {
	if len(in) == 0 {
		return in, nil
	}
	if len(in) > maxProviders {
		return nil, fmt.Errorf("config: auth.providers holds at most %d entries", maxProviders)
	}
	out := make([]ProviderConfig, 0, len(in))
	seen := map[string]bool{}
	for _, p := range in {
		p.Kind = strings.ToLower(strings.TrimSpace(p.Kind))
		switch p.Kind {
		case GitHubProvider:
			if p.ID == "" {
				p.ID = GitHubProvider
			}
		case kindOIDCGeneric, kindOkta, kindKeycloak, kindEntra, kindGoogle:
			if p.ID == "" {
				p.ID = p.Kind
			}
			iss, err := presetIssuer(p)
			if err != nil {
				return nil, err
			}
			p.Issuer = iss
		default:
			return nil, fmt.Errorf("config: auth.providers %q: kind must be github, oidc, okta, keycloak, entra or google", p.ID)
		}
		presetDefaults(&p)
		if err := p.validate(); err != nil {
			return nil, err
		}
		if seen[p.ID] {
			return nil, fmt.Errorf("config: auth.providers duplicate id %q", p.ID)
		}
		seen[p.ID] = true
		out = append(out, p)
	}
	return out, nil
}
