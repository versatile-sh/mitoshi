// Package tokens issues, verifies and revokes API tokens: personal access tokens and service account tokens.
// A token is a random secret shown once; only its SHA-256 is stored, and what it may do is the minimum of its scopes and its owner's access.
package tokens

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// Lifetimes and sizes of the token policy; the deployment can lower or raise the default and the maximum.
const (
	DefaultTTL    = 90 * 24 * time.Hour
	DefaultMaxTTL = 365 * 24 * time.Hour
	MinTTL        = time.Hour
	TouchEvery    = time.Minute
	secretBytes   = 32
	hintLen       = 4
	maxName       = 100
	maxRepoGlobs  = 20
	maxGlobLen    = 100
	maxDescLen    = 300
)

// Denial reasons recorded by Authenticate in the audit trail.
const (
	ReasonMalformed   = "malformed"
	ReasonUnknown     = "unknown"
	ReasonRevoked     = "revoked"
	ReasonExpired     = "expired"
	ReasonOwnerGone   = "owner_gone"
	ReasonStoreFailed = "store_unavailable"
)

// ActionRevoke is the audit action of a token that is ended before its time.
const ActionRevoke = "token.revoke"

// EndedDetail is what the audit log keeps of a token that ended with the access of its owner.
func EndedDetail(t model.APIToken) string {
	return "name=" + t.Name + " owner=" + t.OwnerKind + ":" + t.Owner + " reason=owner_deprovisioned"
}

var validScopes = []string{model.ScopeRead, model.ScopeIngest, model.ScopeMetrics, model.ScopeAdmin}

const scopeHint = "scopes must be read, ingest, metrics or admin"

// ErrNotFound reports a token or service account that does not exist for the caller.
var ErrNotFound = errors.New("tokens: not found")

// InvalidError reports a request the policy refuses; Msg is safe to show the caller.
type InvalidError struct{ Msg string }

// Error reports the refusal.
func (e *InvalidError) Error() string { return "tokens: " + e.Msg }

func invalid(format string, args ...any) error {
	return &InvalidError{Msg: fmt.Sprintf(format, args...)}
}

// Config carries what a Service needs; zero lifetimes take the defaults.
type Config struct {
	Store      model.TokenStore
	Now        func() time.Time
	DefaultTTL time.Duration
	MaxTTL     time.Duration
}

// Service is the token policy over a TokenStore.
type Service struct {
	store      model.TokenStore
	now        func() time.Time
	defaultTTL time.Duration
	maxTTL     time.Duration
}

// New builds a Service; the default lifetime never exceeds the maximum.
func New(cfg Config) *Service {
	s := &Service{store: cfg.Store, now: cfg.Now, defaultTTL: cfg.DefaultTTL, maxTTL: cfg.MaxTTL}
	if s.now == nil {
		s.now = time.Now
	}
	if s.maxTTL <= 0 {
		s.maxTTL = DefaultMaxTTL
	}
	if s.defaultTTL <= 0 {
		s.defaultTTL = DefaultTTL
	}
	s.defaultTTL = min(s.defaultTTL, s.maxTTL)
	return s
}

// Limits reports the default and the maximum lifetime a new token can have.
func (s *Service) Limits() (def, maxTTL time.Duration) { return s.defaultTTL, s.maxTTL }

// Hash is the stored form of a token secret.
func Hash(secret string) string { return state.HashID(secret) }

// NewSecret returns a fresh token secret: the prefix and 32 random bytes.
func NewSecret() string { return model.TokenPrefix + httpx.RandomToken(secretBytes) }

// CreateInput is one token request; Bind runs before the token is stored and may return a function that undoes it.
type CreateInput struct {
	Name      string
	OwnerKind string
	Owner     string
	CreatedBy string
	Scopes    []string
	Repos     []string
	TTL       time.Duration
	Bind      func(ctx context.Context, secret string, exp time.Time) (undo func(), err error)
}

// Issued is a created token and its secret, which exists only in this value.
type Issued struct {
	Token  model.APIToken
	Secret string
}

// NormalizeScopes validates, deduplicates and sorts scopes.
func NormalizeScopes(in []string) ([]string, error) {
	if len(in) == 0 || len(in) > len(validScopes)*2 {
		return nil, invalid(scopeHint)
	}
	out := make([]string, 0, len(in))
	for _, sc := range in {
		sc = strings.ToLower(strings.TrimSpace(sc))
		if !slices.Contains(validScopes, sc) {
			return nil, invalid(scopeHint)
		}
		if !slices.Contains(out, sc) {
			out = append(out, sc)
		}
	}
	slices.Sort(out)
	return out, nil
}

// NormalizeRepos validates repository limits: owner/name globs, lower-cased, deduplicated and sorted.
func NormalizeRepos(in []string) ([]string, error) {
	if len(in) > maxRepoGlobs {
		return nil, invalid("at most %d repository limits", maxRepoGlobs)
	}
	var out []string
	for _, g := range in {
		g = strings.ToLower(strings.TrimSpace(g))
		owner, name, ok := strings.Cut(g, "/")
		if !ok || owner == "" || name == "" || strings.Contains(name, "/") || len(g) > maxGlobLen {
			return nil, invalid("a repository limit looks like owner/name or owner/*")
		}
		if _, err := path.Match(g, "x/y"); err != nil {
			return nil, invalid("bad repository limit %q", g)
		}
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Create validates the request, stores the token hash and returns the secret once.
func (s *Service) Create(ctx context.Context, in CreateInput) (Issued, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxName {
		return Issued{}, invalid("name is required and at most %d characters", maxName)
	}
	scopes, err := NormalizeScopes(in.Scopes)
	if err != nil {
		return Issued{}, err
	}
	repos, err := NormalizeRepos(in.Repos)
	if err != nil {
		return Issued{}, err
	}
	ttl := in.TTL
	switch {
	case ttl == 0:
		ttl = s.defaultTTL
	case ttl < MinTTL:
		return Issued{}, invalid("expiry must be at least %s", MinTTL)
	case ttl > s.maxTTL:
		return Issued{}, invalid("expiry cannot be more than %d days", int(s.maxTTL.Hours()/24))
	}
	if in.OwnerKind == model.OwnerService {
		if _, ok, err := s.store.GetServiceAccount(ctx, in.Owner); err != nil {
			return Issued{}, err
		} else if !ok {
			return Issued{}, ErrNotFound
		}
	}
	now := s.now().UTC()
	secret := NewSecret()
	tok := model.APIToken{
		ID: httpx.RandomToken(12), Name: name, OwnerKind: in.OwnerKind, Owner: in.Owner, Scopes: scopes, Repos: repos,
		Hash: Hash(secret), Hint: secret[len(secret)-hintLen:], CreatedBy: in.CreatedBy, CreatedAt: now, ExpiresAt: now.Add(ttl),
	}
	undo := func() {}
	if in.Bind != nil {
		if undo, err = in.Bind(ctx, secret, tok.ExpiresAt); err != nil {
			return Issued{}, err
		}
	}
	if err := s.store.PutToken(ctx, tok); err != nil {
		undo()
		if errors.Is(err, model.ErrTokenLimit) {
			return Issued{}, invalid("this owner already has %d active tokens; revoke one first", model.MaxTokensPerOwner)
		}
		return Issued{}, err
	}
	return Issued{Token: tok, Secret: secret}, nil
}

func deniedFor(tok model.APIToken, reason string) *auth.TokenDenied {
	return &auth.TokenDenied{Reason: reason, TokenID: tok.ID, OwnerKind: tok.OwnerKind, Owner: tok.Owner}
}

// Authenticate verifies a secret and returns the identity it acts as; a denial is an *auth.TokenDenied with a stable reason.
// The last-used time is written at most once a minute per token.
func (s *Service) Authenticate(ctx context.Context, secret string) (auth.TokenIdentity, error) {
	if !strings.HasPrefix(secret, model.TokenPrefix) || len(secret) < len(model.TokenPrefix)+secretBytes {
		return auth.TokenIdentity{}, &auth.TokenDenied{Reason: ReasonMalformed}
	}
	tok, ok, err := s.store.TokenByHash(ctx, Hash(secret))
	switch {
	case err != nil:
		return auth.TokenIdentity{}, &auth.TokenDenied{Reason: ReasonStoreFailed}
	case !ok:
		return auth.TokenIdentity{}, &auth.TokenDenied{Reason: ReasonUnknown}
	case tok.RevokedAt != nil:
		return auth.TokenIdentity{}, deniedFor(tok, ReasonRevoked)
	}
	now := s.now()
	if !now.Before(tok.ExpiresAt) {
		return auth.TokenIdentity{}, deniedFor(tok, ReasonExpired)
	}
	id := auth.TokenIdentity{ID: tok.ID, Name: tok.Name, OwnerKind: tok.OwnerKind, Owner: tok.Owner, Scopes: tok.Scopes, Repos: tok.Repos, Secret: secret}
	if tok.OwnerKind == model.OwnerService {
		sa, found, err := s.store.GetServiceAccount(ctx, tok.Owner)
		if err != nil {
			return auth.TokenIdentity{}, &auth.TokenDenied{Reason: ReasonStoreFailed}
		}
		if !found {
			return auth.TokenIdentity{}, deniedFor(tok, ReasonOwnerGone)
		}
		id.Grants = []rbac.Grant{{Role: sa.Role, Repos: sa.Repos, Source: "service-account:" + sa.Name}}
	}
	if tok.LastUsedAt == nil || now.Sub(*tok.LastUsedAt) >= TouchEvery {
		_, _ = s.store.TouchToken(ctx, tok.ID, now, TouchEvery)
	}
	return id, nil
}

// List returns the tokens of one owner, newest first.
func (s *Service) List(ctx context.Context, owner model.TokenOwner) ([]model.APIToken, error) {
	return s.store.ListTokens(ctx, owner)
}

// Get returns one token by id.
func (s *Service) Get(ctx context.Context, id string) (model.APIToken, bool, error) {
	return s.store.GetToken(ctx, id)
}

// Revoke ends a token; owner limits the caller to tokens that owner holds, and the zero owner reaches every token.
func (s *Service) Revoke(ctx context.Context, id string, owner model.TokenOwner) (model.APIToken, error) {
	tok, ok, err := s.store.GetToken(ctx, id)
	if err != nil {
		return model.APIToken{}, err
	}
	if !ok || (owner.Kind != "" && (tok.OwnerKind != owner.Kind || tok.Owner != owner.Name)) {
		return model.APIToken{}, ErrNotFound
	}
	tok, ok, err = s.store.RevokeToken(ctx, id, s.now().UTC())
	if err != nil {
		return model.APIToken{}, err
	}
	if !ok {
		return model.APIToken{}, ErrNotFound
	}
	return tok, nil
}

// RevokeOwnerTokens revokes every active token of a person in one step and returns the tokens it ended.
func (s *Service) RevokeOwnerTokens(ctx context.Context, login string) ([]model.APIToken, error) {
	login = strings.ToLower(strings.TrimSpace(login))
	if login == "" {
		return nil, nil
	}
	return s.store.RevokeTokensOf(ctx, model.TokenOwner{Kind: model.OwnerUser, Name: login}, s.now().UTC())
}

// AccountInput is one service account request.
type AccountInput struct {
	Name        string
	Description string
	Role        string
	Repos       []string
	CreatedBy   string
}

var accountName = func(n string) bool {
	if n == "" || len(n) > 63 {
		return false
	}
	for i, r := range n {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case (r == '-' || r == '_') && i > 0:
		default:
			return false
		}
	}
	return true
}

// PutServiceAccount creates or updates a service account; its role must be a built-in role, which is the ceiling of every token it owns.
func (s *Service) PutServiceAccount(ctx context.Context, in AccountInput) (model.ServiceAccount, bool, error) {
	name := strings.ToLower(strings.TrimSpace(in.Name))
	if !accountName(name) {
		return model.ServiceAccount{}, false, invalid("name is 1 to 63 lowercase letters, digits, - or _, starting with a letter or digit")
	}
	if _, ok := rbac.RoleActions[in.Role]; !ok {
		return model.ServiceAccount{}, false, invalid("role must be one of the built-in roles")
	}
	if len(in.Description) > maxDescLen {
		return model.ServiceAccount{}, false, invalid("description is at most %d characters", maxDescLen)
	}
	repos, err := NormalizeRepos(in.Repos)
	if err != nil {
		return model.ServiceAccount{}, false, err
	}
	sa := model.ServiceAccount{Name: name, Description: strings.TrimSpace(in.Description), Role: in.Role, Repos: repos, CreatedBy: in.CreatedBy, CreatedAt: s.now().UTC()}
	created, err := s.store.PutServiceAccount(ctx, sa)
	if errors.Is(err, model.ErrServiceAccountLimit) {
		return model.ServiceAccount{}, false, invalid("at most %d service accounts", model.MaxServiceAccounts)
	}
	if err != nil {
		return model.ServiceAccount{}, false, err
	}
	cur, _, err := s.store.GetServiceAccount(ctx, name)
	return cur, created, err
}

// ListServiceAccounts returns every service account sorted by name.
func (s *Service) ListServiceAccounts(ctx context.Context) ([]model.ServiceAccount, error) {
	return s.store.ListServiceAccounts(ctx)
}

// DeleteServiceAccount removes a service account and revokes its tokens.
func (s *Service) DeleteServiceAccount(ctx context.Context, name string) error {
	ok, err := s.store.DeleteServiceAccount(ctx, strings.ToLower(name), s.now().UTC())
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}
