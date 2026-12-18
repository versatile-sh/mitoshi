package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// Config is the JSON file of the team server; secrets are named by environment variable, never held.
type Config struct {
	Listen         string          `json:"listen"`
	PublicURL      string          `json:"public_url"`
	TLSCert        string          `json:"tls_cert"`
	TLSKey         string          `json:"tls_key"`
	TrustedProxies []string        `json:"trusted_proxies"`
	Store          string          `json:"store"`
	Repos          []string        `json:"repos"`
	RetentionDays  RetentionConfig `json:"retention_days"`
	GitHub         GitHubConfig    `json:"github"`
	SessionKeyEnv  string          `json:"session_key_env"`
	OIDC           OIDCConfig      `json:"oidc"`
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
}

var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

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
	if c.OIDC.Issuer == "" {
		c.OIDC.Issuer = defaultIssuer
	}
	if c.OIDC.Audience == "" {
		c.OIDC.Audience = defaultAudience
	}
	return c, c.validate()
}

// LoadConfig reads and validates the config file at path.
func LoadConfig(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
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
		if !ok || owner == "" || (name != "*" && !validRepo(r)) {
			return fmt.Errorf("config: invalid repos entry %q", r)
		}
	}
	for field, v := range map[string]string{
		"github.webhook_secret_env": c.GitHub.WebhookSecretEnv,
		"github.client_secret_env":  c.GitHub.ClientSecretEnv,
		"session_key_env":           c.SessionKeyEnv,
	} {
		if !envName.MatchString(v) {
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
	if c.RetentionDays.Samples < 1 || c.RetentionDays.Analyses < 1 {
		return errors.New("config: retention_days must be positive")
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
	return Secrets{Webhook: []byte(w), Session: []byte(k), ClientSecret: cs}, nil
}

func webBase(apiURL string) string {
	if apiURL == "" || strings.Contains(apiURL, "api.github.com") {
		return "https://github.com"
	}
	u := strings.TrimRight(apiURL, "/")
	u = strings.TrimSuffix(u, "/api/v3")
	return u
}
