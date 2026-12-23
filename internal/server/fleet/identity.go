package fleet

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const identityLookupTimeout = 3 * time.Second

// IdentityView is the credential a source polls with.
type IdentityView struct {
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	Remaining *int       `json:"remaining"`
	Limit     *int       `json:"limit"`
	ResetAt   *time.Time `json:"reset_at"`
}

// LoadOrgTokens loads the GitHub App credentials kept in stateDir, or nil when none are stored.
func LoadOrgTokens(stateDir, apiURL string) (*github.OrgTokens, error) {
	creds, ok, err := github.LoadAppCredentials(stateDir)
	if err != nil || !ok {
		return nil, err
	}
	return github.NewOrgTokens(creds, apiURL)
}

// TokenFallbackName names the token a repository outside the app organizations falls back to.
func TokenFallbackName(token, source string) string {
	if token == "" {
		return "no token"
	}
	return source + " token"
}

// LocalTokenSource names where the local token comes from: the environment, app or none.
func LocalTokenSource(hasToken, hasApp bool) string {
	if hasToken {
		return sources.TokenSourceOf(os.Getenv, true)
	}
	if hasApp {
		return "app"
	}
	return "none"
}

// IdentityOf builds the per-repository credential lookup for local mode.
func IdentityOf(orgs *github.OrgTokens, source string, hasToken bool, remaining func() int) func(context.Context, string) IdentityView {
	return func(ctx context.Context, repo string) IdentityView {
		if orgs != nil {
			lctx, cancel := context.WithTimeout(ctx, identityLookupTimeout)
			defer cancel()
			if q, ok, err := orgs.QuotaFor(lctx, github.OwnerOf(repo)); err == nil && ok {
				v := IdentityView{Kind: "app", Name: fmt.Sprintf("%s (%d)", orgs.Slug(), orgs.AppID())}
				if q.Limit > 0 {
					v.Remaining, v.Limit, v.ResetAt = &q.Remaining, &q.Limit, &q.ResetAt
				}
				return v
			}
		}
		if !hasToken {
			return IdentityView{Kind: "none", Name: "no token"}
		}
		v := IdentityView{Kind: "token", Name: source}
		if n := remaining(); n >= 0 {
			v.Remaining = &n
		}
		return v
	}
}

// TeamIdentity builds the credential lookup for a server running as one GitHub App.
func TeamIdentity(appID int64, remaining func() int) func(context.Context, string) IdentityView {
	return func(context.Context, string) IdentityView {
		v := IdentityView{Kind: "app", Name: fmt.Sprintf("app %d", appID)}
		if n := remaining(); n >= 0 {
			v.Remaining = &n
		}
		return v
	}
}
