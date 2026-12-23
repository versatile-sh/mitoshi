package provider

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/outbound"
)

// Entry is one provider configured in the server file; the API key is only ever named, never held.
type Entry struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Locality   Locality `json:"locality"`
	BaseURL    string   `json:"base_url"`
	APIKeyEnv  string   `json:"api_key_env"`
	Models     []string `json:"models"`
	Fallbacks  string   `json:"fallbacks"`
	APIVersion string   `json:"api_version"`
	Dimensions int      `json:"dimensions"`
}

// Deps are the collaborators a factory receives.
type Deps struct {
	Getenv func(string) string
	HTTP   *http.Client
	Redact func(string) string
	Log    *slog.Logger
}

// Factory builds a Provider from an entry.
type Factory func(e Entry, d Deps) (Provider, error)

var (
	regMu     sync.RWMutex
	factories = map[string]Factory{}
	envName   = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
	idName    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
)

// Register adds a provider kind; registering the same kind twice panics.
func Register(kind string, f Factory) {
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := factories[kind]; dup {
		panic("provider: kind registered twice: " + kind)
	}
	factories[kind] = f
}

// Kinds lists the registered kinds in order.
func Kinds() []string {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]string, 0, len(factories))
	for k := range factories {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Validate checks entries without building anything: unique ids, a known kind, a locality, and an environment variable name instead of a key.
func Validate(entries []Entry) error {
	seen := map[string]bool{}
	for i, e := range entries {
		at := fmt.Sprintf("ai.providers[%d]", i)
		if !idName.MatchString(e.ID) {
			return fmt.Errorf("config: %s.id must be lowercase letters, digits, - or _", at)
		}
		if seen[e.ID] {
			return fmt.Errorf("config: %s.id %q is duplicated", at, e.ID)
		}
		seen[e.ID] = true
		regMu.RLock()
		_, known := factories[e.Kind]
		regMu.RUnlock()
		if !known {
			return fmt.Errorf("config: %s (%s) has unknown kind %q; known kinds: %s", at, e.ID, e.Kind, strings.Join(Kinds(), ", "))
		}
		if e.Locality != External && e.Locality != Private {
			return fmt.Errorf("config: %s (%s).locality must be external or private", at, e.ID)
		}
		if e.APIKeyEnv != "" && !envName.MatchString(e.APIKeyEnv) {
			return fmt.Errorf("config: %s (%s).api_key_env must name an environment variable, never hold the key", at, e.ID)
		}
		if len(e.Models) == 0 {
			return fmt.Errorf("config: %s (%s).models is empty", at, e.ID)
		}
	}
	return nil
}

// Set holds the providers built from the configuration.
type Set struct {
	order     []string
	providers map[string]Provider
}

// Build validates entries and constructs every provider; a missing key variable or an unknown kind fails start-up with a clear message.
func Build(entries []Entry, d Deps) (*Set, error) {
	if err := Validate(entries); err != nil {
		return nil, err
	}
	if d.Getenv == nil {
		return nil, errors.New("provider: Deps.Getenv is required")
	}
	if d.HTTP == nil {
		d.HTTP = &http.Client{CheckRedirect: outbound.NoRedirect}
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	s := &Set{providers: map[string]Provider{}}
	for _, e := range entries {
		regMu.RLock()
		f := factories[e.Kind]
		regMu.RUnlock()
		if e.Locality == Private && e.BaseURL != "" && !looksPrivate(e.BaseURL) {
			d.Log.Warn("provider is declared private but its base_url does not look local", "provider", e.ID)
		}
		p, err := f(e, d)
		if err != nil {
			return nil, fmt.Errorf("config: provider %s: %w", e.ID, err)
		}
		s.order = append(s.order, e.ID)
		s.providers[e.ID] = p
	}
	return s, nil
}

// NewSet wraps ready providers, mainly for tests.
func NewSet(ps ...Provider) *Set {
	s := &Set{providers: map[string]Provider{}}
	for _, p := range ps {
		s.order = append(s.order, p.ID())
		s.providers[p.ID()] = p
	}
	return s
}

// Provider returns the provider with the id.
func (s *Set) Provider(id string) (Provider, bool) {
	p, ok := s.providers[id]
	return p, ok
}

// Embedder returns the provider with the id when it can embed.
func (s *Set) Embedder(id string) (Embedder, bool) {
	e, ok := s.providers[id].(Embedder)
	return e, ok
}

// IDs lists provider ids in configuration order.
func (s *Set) IDs() []string { return slices.Clone(s.order) }

func looksPrivate(base string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	if h == "localhost" || !strings.Contains(h, ".") {
		return true
	}
	for _, suffix := range []string{".local", ".internal", ".lan", ".localhost", ".svc", ".cluster.local"} {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	return false
}
