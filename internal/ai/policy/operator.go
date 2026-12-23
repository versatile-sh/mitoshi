package policy

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/fake"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/openaicompat"
)

// LongestTurn is the most time a deployment can give one turn of the assistant.
const LongestTurn = 10 * time.Minute

const (
	maxProviders  = 16
	maxModels     = 32
	maxHosts      = 32
	maxModelLen   = 128
	maxURLLen     = 512
	maxPriceMicro = 1_000_000_000

	maxEmbeddingDims = 2000
)

var (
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

// Default names the provider and models a turn uses unless the tenant setting narrows them.
type Default struct {
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	FastModel string `json:"fast_model"`
	Effort    string `json:"effort"`
}

// Embeddings turns on vector retrieval: the provider must implement provider.Embedder, and the model and its fixed dimension are stored with every vector.
type Embeddings struct {
	Enabled    bool   `json:"enabled"`
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	Dimensions int    `json:"dimensions"`
}

// Retrieval is the `ai.retrieval` block; lexical search needs no configuration.
type Retrieval struct {
	Embeddings Embeddings `json:"embeddings"`
}

// Operator is the server-config block `ai`: the providers and the ceiling every tenant setting stays under. It is never read from a repository file.
type Operator struct {
	Enabled   bool             `json:"enabled"`
	Providers []provider.Entry `json:"providers"`
	Default   Default          `json:"default"`
	Limits    Limits           `json:"limits"`
	Budgets   Budgets          `json:"budgets"`
	Prices    map[string]Price `json:"prices"`
	Egress    Egress           `json:"egress"`
	Retrieval Retrieval        `json:"retrieval"`
}

// Provider returns the provider with the given id.
func (o Operator) Provider(id string) (provider.Entry, bool) {
	i := slices.IndexFunc(o.Providers, func(p provider.Entry) bool { return p.ID == id })
	if i < 0 {
		return provider.Entry{}, false
	}
	return o.Providers[i], true
}

// Normalize applies defaults and validates o strictly; a disabled block still checks its provider entries but is never built.
func (o *Operator) Normalize() error {
	if len(o.Providers) > maxProviders {
		return fmt.Errorf("config: ai.providers holds at most %d entries", maxProviders)
	}
	if err := provider.Validate(o.Providers); err != nil {
		return err
	}
	for i, p := range o.Providers {
		if p.Kind == fake.Kind {
			return fmt.Errorf("config: ai.providers[%d] (%s): kind fake is for tests only", i, p.ID)
		}
	}
	if !o.Enabled {
		if o.Retrieval.Embeddings.Enabled {
			return errors.New("config: ai.retrieval.embeddings.enabled needs ai.enabled")
		}
		return nil
	}
	o.Limits = o.Limits.withDefaults()
	if err := o.Limits.validate(); err != nil {
		return err
	}
	if o.Budgets.UserDayMicroUSD <= 0 || o.Budgets.TenantDayMicroUSD <= 0 {
		return errors.New("config: ai.budgets.user_day_micro_usd and ai.budgets.tenant_day_micro_usd must be positive")
	}
	if len(o.Providers) == 0 {
		return errors.New("config: ai.providers is empty while ai.enabled is true")
	}
	if err := o.Egress.validate(); err != nil {
		return err
	}
	for i, p := range o.Providers {
		if err := validateEntry(p, o.Egress.AllowedHosts, o.Prices); err != nil {
			return fmt.Errorf("config: ai.providers[%d] (%s): %w", i, p.ID, err)
		}
	}
	if err := o.Default.validate(o.Providers); err != nil {
		return err
	}
	if err := o.Retrieval.Embeddings.validate(o.Providers); err != nil {
		return err
	}
	for model, pr := range o.Prices {
		if !modelRegexp.MatchString(model) || len(model) > maxModelLen {
			return fmt.Errorf("config: ai.prices: invalid model %q", model)
		}
		if pr.InputMicroUSD < 0 || pr.OutputMicroUSD < 0 || pr.CacheReadMicroUSD < 0 ||
			pr.InputMicroUSD > maxPriceMicro || pr.OutputMicroUSD > maxPriceMicro || pr.CacheReadMicroUSD > maxPriceMicro {
			return fmt.Errorf("config: ai.prices: %q is out of range", model)
		}
	}
	return nil
}

func (e Embeddings) validate(providers []provider.Entry) error {
	if !e.Enabled {
		return nil
	}
	i := slices.IndexFunc(providers, func(p provider.Entry) bool { return p.ID == e.Provider })
	if i < 0 {
		return fmt.Errorf("config: ai.retrieval.embeddings.provider %q is not in ai.providers", e.Provider)
	}
	chosen := providers[i]
	if chosen.Kind != openaicompat.Kind {
		return fmt.Errorf("config: ai.retrieval.embeddings.provider %s must be of kind %s: Anthropic has no embeddings endpoint", chosen.ID, openaicompat.Kind)
	}
	if !slices.Contains(chosen.Models, e.Model) {
		return fmt.Errorf("config: ai.retrieval.embeddings.model %q is not listed in provider %s", e.Model, chosen.ID)
	}
	if e.Dimensions < 1 || e.Dimensions > maxEmbeddingDims {
		return fmt.Errorf("config: ai.retrieval.embeddings.dimensions must be between 1 and %d", maxEmbeddingDims)
	}
	if chosen.Dimensions > 0 && chosen.Dimensions != e.Dimensions {
		return fmt.Errorf("config: ai.retrieval.embeddings.dimensions %d differs from ai.providers[%s].dimensions %d", e.Dimensions, chosen.ID, chosen.Dimensions)
	}
	return nil
}

var efforts = []string{"low", "medium", "high", "xhigh", "max"}

func (d Default) validate(providers []provider.Entry) error {
	i := slices.IndexFunc(providers, func(p provider.Entry) bool { return p.ID == d.Provider })
	if i < 0 {
		return fmt.Errorf("config: ai.default.provider %q is not in ai.providers", d.Provider)
	}
	chosen := providers[i]
	if !slices.Contains(chosen.Models, d.Model) {
		return fmt.Errorf("config: ai.default.model %q is not listed in provider %s", d.Model, chosen.ID)
	}
	if d.FastModel != "" && !slices.Contains(chosen.Models, d.FastModel) {
		return fmt.Errorf("config: ai.default.fast_model %q is not listed in provider %s", d.FastModel, chosen.ID)
	}
	if d.Effort != "" && !slices.Contains(efforts, d.Effort) {
		return errors.New("config: ai.default.effort must be low, medium, high, xhigh or max")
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
		{"max_tool_calls", l.MaxToolCalls, 32}, {"turn_seconds", l.TurnSeconds, int(LongestTurn / time.Second)},
		{"max_turn_tokens", l.MaxTurnTokens, 200000}, {"requests_per_minute", l.RequestsPerMinute, 600}, {"active_turns", l.ActiveTurns, 10},
	} {
		if c.v < 1 || c.v > c.limit {
			return fmt.Errorf("config: ai: limits.%s must be between 1 and %d", c.name, c.limit)
		}
	}
	return nil
}

func (e Egress) validate() error {
	if len(e.AllowedHosts) > maxHosts {
		return fmt.Errorf("config: ai: egress.allowed_hosts holds at most %d entries", maxHosts)
	}
	for _, h := range e.AllowedHosts {
		if len(h) > 253 || !hostPattern.MatchString(h) {
			return fmt.Errorf("config: ai: egress.allowed_hosts: invalid host %q", h)
		}
	}
	return nil
}

func validateEntry(p provider.Entry, allowedHosts []string, prices map[string]Price) error {
	if len(p.Models) > maxModels {
		return fmt.Errorf("models must hold at most %d entries", maxModels)
	}
	for _, m := range p.Models {
		if !modelRegexp.MatchString(m) || len(m) > maxModelLen {
			return fmt.Errorf("invalid model %q", m)
		}
		if _, ok := prices[m]; !ok && p.Locality == provider.External {
			return fmt.Errorf("model %q needs an entry in ai.prices", m)
		}
	}
	if p.Locality == provider.External && p.APIKeyEnv == "" {
		return errors.New("an external provider needs api_key_env, the name of an environment variable")
	}
	return validateURL(p, allowedHosts)
}

func validateURL(p provider.Entry, allowedHosts []string) error {
	if p.BaseURL == "" {
		if p.Kind == openaicompat.Kind {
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
	case u.Scheme == "http" && p.Locality == provider.Private:
	default:
		return errors.New("base_url must use https unless the provider is private")
	}
	if p.Locality == provider.External && !slices.Contains(allowedHosts, strings.ToLower(u.Hostname())) {
		return fmt.Errorf("base_url host %q is not in ai.egress.allowed_hosts", u.Hostname())
	}
	return nil
}
