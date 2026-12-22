package srvconfig

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

// SCIMConfig turns on the provisioning of people and groups by one identity provider; what it sends counts only for sign-ins of Provider.
type SCIMConfig struct {
	Provider   string           `json:"provider"`
	TokenEnv   string           `json:"token_env"`
	TokenFile  string           `json:"token_file"`
	GroupRoles []rbac.GroupRole `json:"group_roles"`
}

// On reports whether a token is named, which is what opens /scim/v2.
func (s SCIMConfig) On() bool { return s.TokenEnv != "" || s.TokenFile != "" }

func (s SCIMConfig) isZero() bool { return !s.On() && s.Provider == "" && len(s.GroupRoles) == 0 }

// SCIM is the provisioning in effect, from auth.scim or from the identity section.
func (c Config) SCIM() SCIMConfig {
	s, _ := c.scim()
	return s
}

func (c Config) scim() (s SCIMConfig, field string) {
	if i := c.Identity; i.Provider == "oidc" && c.Auth.SCIM.isZero() {
		return SCIMConfig{Provider: auth.LegacyIDPID, TokenEnv: i.SCIMTokenEnv, TokenFile: i.SCIMTokenFile, GroupRoles: i.SCIMGroupRoles}, "identity.scim_"
	}
	s = c.Auth.SCIM
	if s.Provider == "" {
		if ids := c.oidcProviders(); len(ids) == 1 {
			s.Provider = ids[0]
		}
	}
	return s, "auth.scim."
}

func (c Config) oidcProviders() []string {
	if c.Identity.Provider == "oidc" {
		return []string{auth.LegacyIDPID}
	}
	var ids []string
	for _, p := range c.Auth.Providers {
		if p.IsOIDC() {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

func (c Config) validateSCIM() error {
	if !c.Auth.SCIM.isZero() && (c.Identity.SCIMTokenEnv != "" || c.Identity.SCIMTokenFile != "" || len(c.Identity.SCIMGroupRoles) > 0) {
		return errors.New("config: use auth.scim or identity.scim_token_env, not both")
	}
	s, field := c.scim()
	if s.On() {
		if err := checkSecretRef(field+"token", s.TokenEnv, s.TokenFile); err != nil {
			return err
		}
	}
	if len(s.GroupRoles) > 0 {
		if err := rbac.ValidateGroupRoles(s.GroupRoles); err != nil {
			return fmt.Errorf("config: %sgroup_roles: %w", field, err)
		}
		if !s.On() {
			return fmt.Errorf("config: %sgroup_roles needs %stoken_env or %stoken_file", field, field, field)
		}
		if !c.Auth.Enforced() {
			return fmt.Errorf("config: %sgroup_roles needs auth.bindings or auth.bindings_file", field)
		}
	}
	if c.Auth.SCIM.isZero() {
		return nil
	}
	switch ids := c.oidcProviders(); {
	case !s.On():
		return errors.New("config: auth.scim needs token_env or token_file")
	case len(ids) == 0:
		return errors.New("config: auth.scim needs an OpenID Connect provider in auth.providers")
	case s.Provider == "":
		return errors.New("config: auth.scim.provider must name the provider that sends the people: " + strings.Join(ids, ", "))
	case !slices.Contains(ids, s.Provider):
		return fmt.Errorf("config: auth.scim.provider %q is not an OpenID Connect provider of this file", s.Provider)
	}
	return nil
}

// SCIMSecret reads the token of the provisioning, nil while provisioning is off.
func (c Config) SCIMSecret(getenv func(string) string) (*secrets.Value, error) {
	s, field := c.scim()
	if !s.On() {
		return nil, nil
	}
	return readSecret(getenv, field+"token", s.TokenEnv, s.TokenFile, longTokens)
}

// SecretOf reads the client secret of one OpenID Connect provider.
func SecretOf(getenv func(string) string, p auth.ProviderConfig) (*secrets.Value, error) {
	field := fmt.Sprintf("auth.providers %q client_secret", p.ID)
	if p.ID == auth.LegacyIDPID {
		field = "identity.client_secret"
	}
	return readSecret(getenv, field, p.ClientSecretEnv, p.ClientSecretFile, nil)
}

func longTokens(text string) error {
	for line := range strings.Lines(text) {
		if n := len(strings.TrimSpace(line)); n > 0 && n < secrets.MinKey {
			return fmt.Errorf("it must hold at least %d bytes in every line", secrets.MinKey)
		}
	}
	return nil
}

// IdentityProvider is the identity section written as an entry of auth.providers, under the id that its bindings use.
func (c Config) IdentityProvider() auth.ProviderConfig {
	i := c.Identity
	return auth.ProviderConfig{
		ID: auth.LegacyIDPID, Kind: "oidc", DisplayName: "Single sign-on", Issuer: i.Issuer, ClientID: i.ClientID,
		ClientSecretEnv: i.ClientSecretEnv, ClientSecretFile: i.ClientSecretFile, Scopes: i.Scopes, GroupsClaim: i.GroupsClaim,
		Require: i.Require, Logout: i.Logout,
	}
}
