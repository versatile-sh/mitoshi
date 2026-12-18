package policy

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	// KindAnthropic selects the Anthropic Messages API adapter.
	KindAnthropic = "anthropic"
	// KindOpenAICompat selects the OpenAI-compatible chat adapter.
	KindOpenAICompat = "openai_compat"
	// LocalityExternal marks a provider outside the cluster; data classes must be ticked per tenant.
	LocalityExternal = "external"
	// LocalityPrivate marks a cluster-internal provider; every data class may be sent.
	LocalityPrivate = "private"

	maxProviders  = 16
	maxModels     = 32
	maxHosts      = 32
	maxIDLen      = 64
	maxModelLen   = 128
	maxURLLen     = 512
	maxPriceMicro = 1_000_000_000
)

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	envPattern  = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
	hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
	modelRegexp = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]*$`)
)

// Limits caps one turn and one person; a tenant can never raise them.
type Limits struct {
	MaxToolCalls      int `json:"max_tool_calls"`
	TurnSeconds       int `json:"turn_seconds"`
	MaxTurnTokens     int `json:"max_turn_tokens"`
	RequestsPerMinute int `json:"requests_per_minute"`
	ActiveTurns       int `json:"active_turns"`
}

// Budgets caps spending per day in micro-USD; a tenant can only lower them.
type Budgets struct {
	UserDayMicroUSD   int64 `json:"user_day_micro_usd"`
	TenantDayMicroUSD int64 `json:"tenant_day_micro_usd"`
}

// Price is the cost of a model in micro-USD per million tokens.
type Price struct {
	InputMicroUSD     int64 `json:"input_micro_usd"`
	OutputMicroUSD    int64 `json:"output_micro_usd"`
	CacheReadMicroUSD int64 `json:"cache_read_micro_usd"`
}

// Egress lists the hosts the deployment lets the server reach for the assistant.
type Egress struct {
	AllowedHosts []string `json:"allowed_hosts"`
}

// Provider is one model endpoint the operator offers; BaseURL and KeyEnv are never shown to tenants.
type Provider struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Locality string   `json:"locality"`
	BaseURL  string   `json:"base_url"`
	KeyEnv   string   `json:"key_env"`
	Models   []string `json:"models"`
}

// Operator is the server-config block `ai`: the ceiling every tenant setting stays under. It is never read from a repository file.
type Operator struct {
	Enabled   bool             `json:"enabled"`
	Providers []Provider       `json:"providers"`
	Default   string           `json:"default"`
	Limits    Limits           `json:"limits"`
	Budgets   Budgets          `json:"budgets"`
	Prices    map[string]Price `json:"prices"`
	Egress    Egress           `json:"egress"`
}

// Provider returns the provider with the given id.
func (o Operator) Provider(id string) (Provider, bool) {
	i := slices.IndexFunc(o.Providers, func(p Provider) bool { return p.ID == id })
	if i < 0 {
		return Provider{}, false
	}
	return o.Providers[i], true
}

// Normalize applies defaults to o and validates it strictly; a disabled block must hold no provider.
func (o *Operator) Normalize() error {
	if !o.Enabled {
		if len(o.Providers) > 0 || o.Default != "" {
			return errors.New("ai: providers are set but ai.enabled is false")
		}
		return nil
	}
	o.Limits = o.Limits.withDefaults()
	if err := o.Limits.validate(); err != nil {
		return err
	}
	if o.Budgets.UserDayMicroUSD <= 0 || o.Budgets.TenantDayMicroUSD <= 0 {
		return errors.New("ai: budgets.user_day_micro_usd and budgets.tenant_day_micro_usd must be positive")
	}
	if len(o.Providers) == 0 || len(o.Providers) > maxProviders {
		return fmt.Errorf("ai: providers must hold 1 to %d entries", maxProviders)
	}
	if err := o.Egress.validate(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i, p := range o.Providers {
		if err := p.validate(o.Egress.AllowedHosts, o.Prices); err != nil {
			return fmt.Errorf("ai: providers %d: %w", i+1, err)
		}
		if seen[p.ID] {
			return fmt.Errorf("ai: duplicate provider id %q", p.ID)
		}
		seen[p.ID] = true
	}
	if o.Default == "" && len(o.Providers) == 1 {
		o.Default = o.Providers[0].ID
	}
	if !seen[o.Default] {
		return fmt.Errorf("ai: default %q is not a provider", o.Default)
	}
	for model, pr := range o.Prices {
		if !modelRegexp.MatchString(model) || len(model) > maxModelLen {
			return fmt.Errorf("ai: prices: invalid model %q", model)
		}
		if pr.InputMicroUSD < 0 || pr.OutputMicroUSD < 0 || pr.CacheReadMicroUSD < 0 ||
			pr.InputMicroUSD > maxPriceMicro || pr.OutputMicroUSD > maxPriceMicro || pr.CacheReadMicroUSD > maxPriceMicro {
			return fmt.Errorf("ai: prices: %q is out of range", model)
		}
	}
	return nil
}

func (l Limits) withDefaults() Limits {
	set := func(v *int, d int) {
		if *v == 0 {
			*v = d
		}
	}
	set(&l.MaxToolCalls, 8)
	set(&l.TurnSeconds, 120)
	set(&l.MaxTurnTokens, 16000)
	set(&l.RequestsPerMinute, 20)
	set(&l.ActiveTurns, 2)
	return l
}

func (l Limits) validate() error {
	for _, c := range []struct {
		name     string
		v, limit int
	}{
		{"max_tool_calls", l.MaxToolCalls, 32}, {"turn_seconds", l.TurnSeconds, 600},
		{"max_turn_tokens", l.MaxTurnTokens, 200000}, {"requests_per_minute", l.RequestsPerMinute, 600}, {"active_turns", l.ActiveTurns, 10},
	} {
		if c.v < 1 || c.v > c.limit {
			return fmt.Errorf("ai: limits.%s must be between 1 and %d", c.name, c.limit)
		}
	}
	return nil
}

func (e Egress) validate() error {
	if len(e.AllowedHosts) > maxHosts {
		return fmt.Errorf("ai: egress.allowed_hosts holds at most %d entries", maxHosts)
	}
	for _, h := range e.AllowedHosts {
		if len(h) > 253 || !hostPattern.MatchString(h) {
			return fmt.Errorf("ai: egress.allowed_hosts: invalid host %q", h)
		}
	}
	return nil
}

func (p Provider) validate(allowedHosts []string, prices map[string]Price) error {
	if !idPattern.MatchString(p.ID) || len(p.ID) > maxIDLen {
		return errors.New("id must be lowercase letters, digits, - or _ (at most 64)")
	}
	if p.Kind != KindAnthropic && p.Kind != KindOpenAICompat {
		return fmt.Errorf("kind must be %s or %s", KindAnthropic, KindOpenAICompat)
	}
	if p.Locality != LocalityExternal && p.Locality != LocalityPrivate {
		return fmt.Errorf("locality must be %s or %s", LocalityExternal, LocalityPrivate)
	}
	if len(p.Models) == 0 || len(p.Models) > maxModels {
		return fmt.Errorf("models must hold 1 to %d entries", maxModels)
	}
	for _, m := range p.Models {
		if !modelRegexp.MatchString(m) || len(m) > maxModelLen {
			return fmt.Errorf("invalid model %q", m)
		}
		if _, ok := prices[m]; !ok && p.Locality == LocalityExternal {
			return fmt.Errorf("model %q needs an entry in prices", m)
		}
	}
	if p.Locality == LocalityExternal && !envPattern.MatchString(p.KeyEnv) {
		return errors.New("an external provider needs key_env, the name of an environment variable")
	}
	if p.KeyEnv != "" && !envPattern.MatchString(p.KeyEnv) {
		return errors.New("key_env must be an environment variable name")
	}
	return p.validateURL(allowedHosts)
}

func (p Provider) validateURL(allowedHosts []string) error {
	if p.BaseURL == "" {
		if p.Kind == KindOpenAICompat {
			return errors.New("an openai_compat provider needs base_url")
		}
		return nil
	}
	u, err := url.Parse(p.BaseURL)
	if err != nil || len(p.BaseURL) > maxURLLen || u.Host == "" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("base_url must be an http(s) URL without credentials, query or fragment")
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && p.Locality == LocalityPrivate:
	default:
		return errors.New("base_url must use https unless the provider is private")
	}
	if p.Locality == LocalityExternal && !slices.Contains(allowedHosts, strings.ToLower(u.Hostname())) {
		return fmt.Errorf("base_url host %q is not in egress.allowed_hosts", u.Hostname())
	}
	return nil
}
