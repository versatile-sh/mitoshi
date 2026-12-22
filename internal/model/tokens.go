package model

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Scopes an API token can carry.
const (
	ScopeRead    = "read"
	ScopeIngest  = "ingest"
	ScopeMetrics = "metrics"
	ScopeAdmin   = "admin"
)

// TokenPrefix starts every API token so a secret scanner and the server can tell it from other bearers.
const TokenPrefix = "mts_"

// Kinds of token owner.
const (
	OwnerUser    = "user"
	OwnerService = "service"
)

// Caps the stores enforce so one owner or one deployment cannot grow a table without bound.
const (
	MaxTokensPerOwner  = 50
	MaxServiceAccounts = 200
)

var (
	// ErrTokenLimit reports an owner that already holds the most active tokens a store keeps.
	ErrTokenLimit = errors.New("model: token limit reached")
	// ErrServiceAccountLimit reports a store that already holds the most service accounts it keeps.
	ErrServiceAccountLimit = errors.New("model: service account limit reached")
)

// APIToken is one personal access or service account token; Hash is the SHA-256 of the secret, which is never stored.
type APIToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	OwnerKind  string     `json:"owner_kind"`
	Owner      string     `json:"owner"`
	Scopes     []string   `json:"scopes"`
	Repos      []string   `json:"repos,omitempty"`
	Hash       string     `json:"hash"`
	Hint       string     `json:"hint"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// Active reports whether the token is neither revoked nor expired at now.
func (t APIToken) Active(now time.Time) bool {
	return t.RevokedAt == nil && now.Before(t.ExpiresAt)
}

// HasScope reports whether the token carries scope.
func (t APIToken) HasScope(scope string) bool { return slices.Contains(t.Scopes, scope) }

// ServiceAccount is a non-human identity: tokens it owns act with Role, limited to Repos when set.
type ServiceAccount struct {
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Role        string    `json:"role"`
	Repos       []string  `json:"repos,omitempty"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

// TokenOwner filters a token listing; the zero value lists every token.
type TokenOwner struct {
	Kind string
	Name string
}

// TokenStore keeps API tokens and service accounts; a Store may implement it and every adapter of the store does.
// PutToken refuses with ErrTokenLimit past MaxTokensPerOwner active tokens; RevokeToken keeps the first revocation time and reports false for an unknown id.
// RevokeTokensOf revokes every active token of one owner in one step, keeps earlier revocation times and returns the tokens it changed.
type TokenStore interface {
	PutToken(ctx context.Context, t APIToken) error
	GetToken(ctx context.Context, id string) (APIToken, bool, error)
	TokenByHash(ctx context.Context, hash string) (APIToken, bool, error)
	ListTokens(ctx context.Context, owner TokenOwner) ([]APIToken, error)
	RevokeToken(ctx context.Context, id string, at time.Time) (APIToken, bool, error)
	RevokeTokensOf(ctx context.Context, owner TokenOwner, at time.Time) ([]APIToken, error)
	TouchToken(ctx context.Context, id string, at time.Time, every time.Duration) (bool, error)
	PutServiceAccount(ctx context.Context, sa ServiceAccount) (created bool, err error)
	GetServiceAccount(ctx context.Context, name string) (ServiceAccount, bool, error)
	ListServiceAccounts(ctx context.Context) ([]ServiceAccount, error)
	DeleteServiceAccount(ctx context.Context, name string, at time.Time) (bool, error)
}
