package server

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
)

const identityLookupTimeout = 3 * time.Second

type identityView struct {
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	Remaining *int       `json:"remaining"`
	Limit     *int       `json:"limit"`
	ResetAt   *time.Time `json:"reset_at"`
}

func loadOrgTokens(stateDir, apiURL string) (*github.OrgTokens, error) {
	creds, ok, err := github.LoadAppCredentials(stateDir)
	if err != nil || !ok {
		return nil, err
	}
	return github.NewOrgTokens(creds, apiURL)
}

func tokenFallbackName(token, source string) string {
	if token == "" {
		return "no token"
	}
	return source + " token"
}

func localTokenSource(hasToken, hasApp bool) string {
	if hasToken {
		return tokenSourceOf(os.Getenv, true)
	}
	if hasApp {
		return "app"
	}
	return "none"
}

func identityOf(orgs *github.OrgTokens, source string, hasToken bool, remaining func() int) func(context.Context, string) identityView {
	return func(ctx context.Context, repo string) identityView {
		if orgs != nil {
			lctx, cancel := context.WithTimeout(ctx, identityLookupTimeout)
			defer cancel()
			if q, ok, err := orgs.QuotaFor(lctx, github.OwnerOf(repo)); err == nil && ok {
				return identityView{Kind: "app", Name: fmt.Sprintf("%s (%d)", orgs.Slug(), orgs.AppID()), Remaining: &q.Remaining, Limit: &q.Limit, ResetAt: &q.ResetAt}
			}
		}
		if !hasToken {
			return identityView{Kind: "none", Name: "no token"}
		}
		v := identityView{Kind: "token", Name: source}
		if n := remaining(); n >= 0 {
			v.Remaining = &n
		}
		return v
	}
}

func teamIdentity(appID int64, remaining func() int) func(context.Context, string) identityView {
	return func(context.Context, string) identityView {
		v := identityView{Kind: "app", Name: fmt.Sprintf("app %d", appID)}
		if n := remaining(); n >= 0 {
			v.Remaining = &n
		}
		return v
	}
}
