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

// Provider kinds and ids the sign-in configuration accepts; the other kinds are the presets.
const (
	kindOIDCGeneric = "oidc"
	kindEntra       = "entra"
	GitHubProvider  = "github"
	LegacyIDPID     = "idp"
	maxProviders    = 16
)

// Where a sign-out ends the session: only in Mitoshi, or at the identity provider as well.
const (
	LogoutHere     = "mitoshi"
	LogoutProvider = "provider"
)

// ProviderConfig is one sign-in method of the team server; a secret is named by variable or by file, never held.
type ProviderConfig struct {
	ID               string      `json:"id"`
	Kind             string      `json:"kind"`
	DisplayName      string      `json:"display_name,omitempty"`
	Issuer           string      `json:"issuer,omitempty"`
	Tenant           string      `json:"tenant,omitempty"`
	ClientID         string      `json:"client_id,omitempty"`
	ClientSecretEnv  string      `json:"client_secret_env,omitempty"`
	ClientSecretFile string      `json:"client_secret_file,omitempty"`
	Scopes           []string    `json:"scopes,omitempty"`
	GroupsClaim      string      `json:"groups_claim,omitempty"`
	Require          LevelConfig `json:"require,omitzero"`
	Logout           string      `json:"logout,omitempty"`
}

// ProviderInfo is the public description of a provider shown on the login page; it never carries a secret, and Issuer stays on the server.
type ProviderInfo struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	DisplayName string `json:"display_name"`
	LoginURL    string `json:"login_url"`
	Issuer      string `json:"-"`
}

// IsOIDC reports whether the provider signs in through OpenID Connect rather than GitHub.
func (p ProviderConfig) IsOIDC() bool { return p.Kind != GitHubProvider }

// Info is the public description of the provider.
func (p ProviderConfig) Info() ProviderInfo {
	return ProviderInfo{ID: p.ID, Kind: p.Kind, DisplayName: p.DisplayName, LoginURL: "/auth/login/" + p.ID, Issuer: p.Issuer}
}

// Preset is what is known about the provider of this entry; the GitHub entry has none.
func (p ProviderConfig) Preset() Preset {
	known, _ := presetOf(p.Kind)
	if known.LogoutReturn == "" {
		known.LogoutReturn = defaultLogoutTo
	}
	return known
}

func presetDefaults(p *ProviderConfig) {
	known, _ := presetOf(p.Kind)
	if !p.IsOIDC() {
		known = Preset{Name: "GitHub"}
	}
	if p.DisplayName == "" {
		p.DisplayName = known.Name
	}
	if p.GroupsClaim == "" {
		p.GroupsClaim = known.GroupsClaim
	}
	if len(p.Scopes) == 0 && p.IsOIDC() {
		p.Scopes = append([]string{"openid", "email", "profile"}, known.Scopes...)
	}
	if p.Logout == "" && p.IsOIDC() {
		p.Logout = LogoutHere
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
		if p.Issuer != "" || p.Tenant != "" || p.GroupsClaim != "" || p.ClientID != "" || p.ClientSecretEnv != "" || p.ClientSecretFile != "" {
			return errors.New("config: auth.providers github takes its client from the github section; set only id, kind, display_name and scopes")
		}
		if !p.Require.IsZero() || p.Logout != "" {
			return errors.New("config: auth.providers github has no require and no logout: GitHub reports neither; demand a second factor in the settings of the organization")
		}
		return nil
	}
	if p.ID == GitHubProvider || p.ID == LegacyIDPID {
		return fmt.Errorf("config: auth.providers id %q is reserved", p.ID)
	}
	if iu, err := url.Parse(p.Issuer); err != nil || iu.Scheme != "https" || iu.Host == "" || iu.User != nil || iu.RawQuery != "" || iu.Fragment != "" {
		return fmt.Errorf("config: auth.providers %q: issuer must be an https URL without a user, a query or a fragment", p.ID)
	}
	if strings.HasSuffix(p.Issuer, "/.well-known/openid-configuration") {
		return fmt.Errorf("config: auth.providers %q: issuer is the address before /.well-known/openid-configuration", p.ID)
	}
	if p.ClientID == "" {
		return fmt.Errorf("config: auth.providers %q: client_id is required", p.ID)
	}
	if err := p.validateSecret(); err != nil {
		return err
	}
	if p.Logout != LogoutHere && p.Logout != LogoutProvider {
		return fmt.Errorf("config: auth.providers %q: logout must be %s or %s", p.ID, LogoutHere, LogoutProvider)
	}
	if err := p.Require.Validate(); err != nil {
		return fmt.Errorf("config: auth.providers %q: %w", p.ID, err)
	}
	if !slices.Contains(p.Scopes, "openid") {
		return fmt.Errorf("config: auth.providers %q: scopes must include openid", p.ID)
	}
	return nil
}

func (p ProviderConfig) validateSecret() error {
	switch {
	case p.ClientSecretEnv != "" && p.ClientSecretFile != "":
		return fmt.Errorf("config: auth.providers %q: set either client_secret_env or client_secret_file, not both", p.ID)
	case p.ClientSecretFile != "":
		if strings.ContainsAny(p.ClientSecretFile, "\r\n") {
			return fmt.Errorf("config: auth.providers %q: client_secret_file must be a path", p.ID)
		}
		return nil
	case core.EnvName.MatchString(p.ClientSecretEnv):
		return nil
	}
	return fmt.Errorf("config: auth.providers %q: client_secret_env must name an environment variable, never hold the secret (or set client_secret_file)", p.ID)
}

// ExpandProviders applies the preset of every entry, fills defaults and validates the list.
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
		if p.ID == "" {
			p.ID = p.Kind
		}
		if p.IsOIDC() {
			known, ok := presetOf(p.Kind)
			if !ok {
				return nil, fmt.Errorf("config: auth.providers %q: kind must be %s", p.ID, presetKinds())
			}
			if p.Issuer == "" {
				iss, err := known.issuerOf(p.ID, p.Tenant)
				if err != nil {
					return nil, err
				}
				p.Issuer = iss
			}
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
