package srvconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/builtin"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
)

// Config is the JSON file of the team server; secrets are named by environment variable, never held.
type Config struct {
	Listen         string              `json:"listen"`
	PublicURL      string              `json:"public_url"`
	TLSCert        string              `json:"tls_cert"`
	TLSKey         string              `json:"tls_key"`
	TrustedProxies []string            `json:"trusted_proxies"`
	Store          string              `json:"store"`
	Repos          []string            `json:"repos"`
	Discover       DiscoverConfig      `json:"discover"`
	RetentionDays  RetentionConfig     `json:"retention_days"`
	Retention      retention.Retention `json:"retention"`
	GitHub         GitHubConfig        `json:"github"`
	SessionKeyEnv  string              `json:"session_key_env"`
	OIDC           OIDCConfig          `json:"oidc"`
	Identity       IdentityConfig      `json:"identity"`
	Auth           AuthConfig          `json:"auth"`
	Session        SessionConfig       `json:"session"`
	PolicyFile     string              `json:"policy_file"`
	Policy         *rbac.Policy        `json:"policy,omitempty"`
	ActionsConfig  string              `json:"actions_config"`
	Platform       PlatformConfig      `json:"platform"`
	AI             policy.Operator     `json:"ai"`
}

// DiscoverConfig lets each signed-in person see every allowed repository their own GitHub token can read; it is on unless enabled is false.
type DiscoverConfig struct {
	Enabled   *bool    `json:"enabled"`
	Orgs      []string `json:"orgs"`
	MaxRepos  int      `json:"max_repos"`
	APIBudget *int     `json:"api_budget"`
}

// On reports whether discovery runs.
func (d DiscoverConfig) On() bool { return d.Enabled == nil || *d.Enabled }

// Budget is the hourly GitHub REST request allowance of discovery.
func (d DiscoverConfig) Budget() int {
	if d.APIBudget == nil {
		return defaultAPIBudget
	}
	return *d.APIBudget
}

func (d DiscoverConfig) validate() error {
	if d.MaxRepos < 0 || d.MaxRepos > maxFollowed {
		return fmt.Errorf("config: discover.max_repos must be between 0 and %d", maxFollowed)
	}
	if d.APIBudget != nil && *d.APIBudget < 0 {
		return errors.New("config: discover.api_budget cannot be negative")
	}
	for _, o := range d.Orgs {
		if !rbac.TenantPattern.MatchString(o) {
			return fmt.Errorf("config: invalid discover.orgs entry %q", o)
		}
	}
	return nil
}

// SessionConfig bounds browser sessions; a zero value keeps the default of 12 hours absolute and no idle limit.
type SessionConfig struct {
	TTLMinutes  int `json:"ttl_minutes"`
	IdleMinutes int `json:"idle_minutes"`
}

// Bounds, in minutes, of a configured session lifetime.
const (
	MinSessionMinutes = 5
	MaxSessionMinutes = 7 * 24 * 60
)

// Validate refuses session lifetimes outside the allowed bounds.
func (c SessionConfig) Validate() error {
	if c.TTLMinutes != 0 && (c.TTLMinutes < MinSessionMinutes || c.TTLMinutes > MaxSessionMinutes) {
		return fmt.Errorf("config: session.ttl_minutes must be between %d and %d", MinSessionMinutes, MaxSessionMinutes)
	}
	if c.IdleMinutes < 0 || c.IdleMinutes > MaxSessionMinutes {
		return fmt.Errorf("config: session.idle_minutes must be between 0 and %d", MaxSessionMinutes)
	}
	if c.TTLMinutes != 0 && c.IdleMinutes > c.TTLMinutes {
		return errors.New("config: session.idle_minutes cannot exceed session.ttl_minutes")
	}
	return nil
}

// TTL is the absolute session lifetime; zero selects the default.
func (c SessionConfig) TTL() time.Duration { return time.Duration(c.TTLMinutes) * time.Minute }

// Idle is the idle timeout; zero turns it off.
func (c SessionConfig) Idle() time.Duration { return time.Duration(c.IdleMinutes) * time.Minute }

// IdentityConfig selects how people sign in: GitHub OAuth, or a generic OIDC provider linked to a GitHub login.
type IdentityConfig struct {
	Provider        string   `json:"provider"`
	Issuer          string   `json:"issuer"`
	ClientID        string   `json:"client_id"`
	ClientSecretEnv string   `json:"client_secret_env"`
	GroupsClaim     string   `json:"groups_claim"`
	Scopes          []string `json:"scopes"`
	SCIMTokenEnv    string   `json:"scim_token_env"`
}

// AuthConfig lists the sign-in providers and the bindings that turn identities into roles.
type AuthConfig struct {
	Providers    []auth.ProviderConfig `json:"providers"`
	Bindings     []rbac.Binding        `json:"bindings"`
	BindingsFile string                `json:"bindings_file"`
}

// Enforced reports whether any role binding is configured.
func (a AuthConfig) Enforced() bool {
	return len(a.Bindings) > 0 || a.BindingsFile != ""
}

func (a AuthConfig) providerIDs(identityProvider string) []string {
	switch {
	case len(a.Providers) > 0:
		ids := make([]string, len(a.Providers))
		for i, p := range a.Providers {
			ids[i] = p.ID
		}
		return ids
	case identityProvider == "oidc":
		return []string{auth.LegacyIDPID}
	}
	return []string{auth.GitHubProvider}
}

func (a AuthConfig) validate(identityProvider string) error {
	if len(a.Providers) > 0 && identityProvider == "oidc" {
		return errors.New("config: use auth.providers or identity.provider oidc, not both")
	}
	if err := rbac.ValidateBindings(a.Bindings); err != nil {
		return fmt.Errorf("config: auth.bindings: %w", err)
	}
	ids := a.providerIDs(identityProvider)
	for i, b := range a.Bindings {
		if !slices.Contains(ids, b.Provider) {
			return fmt.Errorf("config: auth.bindings %d: unknown provider %q", i+1, b.Provider)
		}
	}
	return nil
}

// RetentionConfig sets how many days samples and analyses are kept.
type RetentionConfig struct {
	Samples  int `json:"samples"`
	Analyses int `json:"analyses"`
}

// GitHubConfig holds the GitHub App and OAuth settings; every secret is an environment variable name.
type GitHubConfig struct {
	APIURL           string `json:"api_url"`
	AppID            int64  `json:"app_id"`
	PrivateKeyFile   string `json:"private_key_file"`
	InstallationID   int64  `json:"installation_id"`
	WebhookSecretEnv string `json:"webhook_secret_env"`
	ClientID         string `json:"client_id"`
	ClientSecretEnv  string `json:"client_secret_env"`
}

// OIDCConfig names the issuer and audience of sampler tokens.
type OIDCConfig struct {
	Issuer   string `json:"issuer"`
	Audience string `json:"audience"`
}

// Secrets are the values resolved from the environment variables a Config names.
type Secrets struct {
	Webhook      []byte
	Session      []byte
	ClientSecret string
	IDPSecret    string
	SCIMToken    string
	Providers    map[string]string
}

// ParseConfig decodes and validates a config file, applying defaults.
func ParseConfig(r io.Reader) (Config, error) {
	var c Config
	dec := json.NewDecoder(io.LimitReader(r, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	if c.Listen == "" {
		c.Listen = "127.0.0.1:8080"
	}
	if c.Store == "" {
		c.Store = "memory"
	}
	if c.RetentionDays.Samples == 0 {
		c.RetentionDays.Samples = 30
	}
	if c.RetentionDays.Analyses == 0 {
		c.RetentionDays.Analyses = 365
	}
	if c.Identity.Provider == "" {
		c.Identity.Provider = "github"
	}
	if c.Identity.GroupsClaim == "" {
		c.Identity.GroupsClaim = "groups"
	}
	if len(c.Identity.Scopes) == 0 {
		c.Identity.Scopes = []string{"openid", "email", "profile"}
	}
	c.Retention = c.Retention.WithDefaults(c.RetentionDays.Analyses, c.RetentionDays.Samples)
	if c.OIDC.Issuer == "" {
		c.OIDC.Issuer = defaultIssuer
	}
	if c.OIDC.Audience == "" {
		c.OIDC.Audience = defaultAudience
	}
	var err error
	if c.Auth.Providers, err = auth.ExpandProviders(c.Auth.Providers); err != nil {
		return Config{}, err
	}
	builtin.Register()
	if err := c.AI.Normalize(); err != nil {
		return Config{}, err
	}
	if c.AI.Retrieval.Embeddings.Enabled && (!c.Platform.Queue.Enabled || !strings.HasPrefix(c.Store, "postgres")) {
		return Config{}, errors.New("config: ai.retrieval.embeddings needs a postgres:// store and platform.queue.enabled")
	}
	return c, c.validate()
}

// LoadConfig reads and validates the config file at path; a .yaml or .yml file is read through the mitoshi.yaml subset parser.
func LoadConfig(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext == ".yaml" || ext == ".yml" {
		if b, err = config.ToJSON(b); err != nil {
			return Config{}, fmt.Errorf("config: %s: %w", filepath.Base(path), err)
		}
	}
	return ParseConfig(bytes.NewReader(b))
}

func (c Config) validate() error {
	u, err := url.Parse(c.PublicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("config: public_url must be an http(s) URL")
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return errors.New("config: tls_cert and tls_key must be set together")
	}
	if _, err := c.Prefixes(); err != nil {
		return err
	}
	if len(c.Repos) == 0 {
		return errors.New("config: repos allowlist is empty")
	}
	for _, r := range c.Repos {
		owner, name, ok := strings.Cut(r, "/")
		if !ok || owner == "" || (name != "*" && !httpx.ValidRepo(r)) {
			return fmt.Errorf("config: invalid repos entry %q", r)
		}
	}
	for field, v := range map[string]string{
		"github.webhook_secret_env": c.GitHub.WebhookSecretEnv,
		"github.client_secret_env":  c.GitHub.ClientSecretEnv,
		"session_key_env":           c.SessionKeyEnv,
	} {
		if !core.EnvName.MatchString(v) {
			return fmt.Errorf("config: %s must name an environment variable, never hold the secret", field)
		}
	}
	if strings.Contains(c.GitHub.PrivateKeyFile, "-----BEGIN") {
		return errors.New("config: github.private_key_file must be a path, never hold the key")
	}
	if c.GitHub.ClientID == "" {
		return errors.New("config: github.client_id is required")
	}
	hasID, hasKey, hasInstall := c.GitHub.AppID != 0, c.GitHub.PrivateKeyFile != "", c.GitHub.InstallationID != 0
	if (hasID || hasKey || hasInstall) && (!hasID || !hasKey || !hasInstall) {
		return errors.New("config: github app_id, private_key_file and installation_id go together")
	}
	if iu, err := url.Parse(c.OIDC.Issuer); err != nil || iu.Scheme != "https" || iu.Host == "" {
		return errors.New("config: oidc.issuer must be an https URL")
	}
	policySource, err := c.policySource()
	if err != nil {
		return err
	}
	if err := c.Auth.validate(c.Identity.Provider); err != nil {
		return err
	}
	if err := c.Identity.validate(policySource != "" || c.Auth.Enforced()); err != nil {
		return err
	}
	if err := c.Retention.Validate(); err != nil {
		return err
	}
	if err := c.Session.Validate(); err != nil {
		return err
	}
	if err := c.Discover.validate(); err != nil {
		return err
	}
	if err := c.Platform.validate(c.Store); err != nil {
		return err
	}
	if err := c.validatePlatformMode(); err != nil {
		return err
	}
	if c.RetentionDays.Samples < 1 || c.RetentionDays.Analyses < 1 {
		return errors.New("config: retention_days must be positive")
	}
	return nil
}

func (i IdentityConfig) validate(hasPolicy bool) error {
	switch i.Provider {
	case "github":
		if i.SCIMTokenEnv != "" {
			return errors.New("config: identity.scim_token_env needs provider oidc")
		}
		return nil
	case "oidc":
	default:
		return errors.New("config: identity.provider must be github or oidc")
	}
	if iu, err := url.Parse(i.Issuer); err != nil || iu.Scheme != "https" || iu.Host == "" {
		return errors.New("config: identity.issuer must be an https URL")
	}
	if i.ClientID == "" {
		return errors.New("config: identity.client_id is required")
	}
	if !core.EnvName.MatchString(i.ClientSecretEnv) {
		return errors.New("config: identity.client_secret_env must name an environment variable, never hold the secret")
	}
	if i.SCIMTokenEnv != "" && !core.EnvName.MatchString(i.SCIMTokenEnv) {
		return errors.New("config: identity.scim_token_env must name an environment variable, never hold the secret")
	}
	if !slices.Contains(i.Scopes, "openid") {
		return errors.New("config: identity.scopes must include openid")
	}
	if !hasPolicy {
		return errors.New("config: policy_file or auth.bindings is required with provider oidc (deny by default)")
	}
	return nil
}

// Prefixes parses trusted_proxies, accepting CIDRs and single addresses.
func (c Config) Prefixes() ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range c.TrustedProxies {
		if p, err := netip.ParsePrefix(s); err == nil {
			out = append(out, p)
			continue
		}
		a, err := netip.ParseAddr(s)
		if err != nil {
			return nil, fmt.Errorf("config: invalid trusted_proxies entry %q", s)
		}
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

// Resolve reads the named environment variables and refuses missing or too short values.
func (c Config) Resolve(getenv func(string) string) (Secrets, error) {
	var s Secrets
	read := func(name string) (string, error) {
		v := getenv(name)
		if v == "" {
			return "", fmt.Errorf("config: environment variable %s is empty", name)
		}
		return v, nil
	}
	w, err := read(c.GitHub.WebhookSecretEnv)
	if err != nil {
		return s, err
	}
	k, err := read(c.SessionKeyEnv)
	if err != nil {
		return s, err
	}
	if len(k) < 32 {
		return s, fmt.Errorf("config: %s must hold at least 32 bytes", c.SessionKeyEnv)
	}
	cs, err := read(c.GitHub.ClientSecretEnv)
	if err != nil {
		return s, err
	}
	out := Secrets{Webhook: []byte(w), Session: []byte(k), ClientSecret: cs}
	if c.Identity.Provider == "oidc" {
		if out.IDPSecret, err = read(c.Identity.ClientSecretEnv); err != nil {
			return s, err
		}
		if c.Identity.SCIMTokenEnv != "" {
			if out.SCIMToken, err = read(c.Identity.SCIMTokenEnv); err != nil {
				return s, err
			}
			if len(out.SCIMToken) < 32 {
				return s, fmt.Errorf("config: %s must hold at least 32 bytes", c.Identity.SCIMTokenEnv)
			}
		}
	}
	for _, p := range c.Auth.Providers {
		if !p.IsOIDC() {
			continue
		}
		v, err := read(p.ClientSecretEnv)
		if err != nil {
			return s, err
		}
		if out.Providers == nil {
			out.Providers = map[string]string{}
		}
		out.Providers[p.ID] = v
	}
	return out, nil
}

// WebBase returns the browser origin that matches a GitHub API URL.
func WebBase(apiURL string) string {
	if apiURL == "" || strings.Contains(apiURL, "api.github.com") {
		return "https://github.com"
	}
	u := strings.TrimRight(apiURL, "/")
	u = strings.TrimSuffix(u, "/api/v3")
	return u
}

const (
	defaultAPIBudget = 3000
	maxFollowed      = 200
	defaultIssuer    = "https://token.actions.githubusercontent.com"
	defaultAudience  = "mitoshi"
)
