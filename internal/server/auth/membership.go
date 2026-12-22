package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const membershipPages = 5

// ErrTokenRevoked reports that GitHub no longer accepts the user token.
var ErrTokenRevoked = errors.New("github token no longer valid")

// Membership lists the GitHub organizations and teams (org/slug, lower case) a user token belongs to.
type Membership struct {
	Orgs  []string
	Teams []string
}

// MembershipSource reads the membership of one user token.
type MembershipSource func(ctx context.Context, token string) (Membership, error)

// GitHubMembership reads /user/orgs and /user/teams with the user's own token; the token needs read:org.
func GitHubMembership(newClient func(token string) core.RepoReader) MembershipSource {
	return func(ctx context.Context, token string) (Membership, error) {
		c := newClient(token)
		var m Membership
		for page := 1; page <= membershipPages; page++ {
			var orgs []struct {
				Login string `json:"login"`
			}
			if err := c.GetJSON(ctx, fmt.Sprintf("/user/orgs?per_page=100&page=%d", page), &orgs); err != nil {
				return Membership{}, classifyMembership(err)
			}
			for _, o := range orgs {
				m.Orgs = append(m.Orgs, strings.ToLower(o.Login))
			}
			if len(orgs) < 100 {
				break
			}
		}
		for page := 1; page <= membershipPages; page++ {
			var teams []struct {
				Slug         string `json:"slug"`
				Organization struct {
					Login string `json:"login"`
				} `json:"organization"`
			}
			if err := c.GetJSON(ctx, fmt.Sprintf("/user/teams?per_page=100&page=%d", page), &teams); err != nil {
				return Membership{}, classifyMembership(err)
			}
			for _, t := range teams {
				m.Teams = append(m.Teams, strings.ToLower(t.Organization.Login+"/"+t.Slug))
			}
			if len(teams) < 100 {
				break
			}
		}
		slices.Sort(m.Orgs)
		slices.Sort(m.Teams)
		return m, nil
	}
}

func classifyMembership(err error) error {
	var api *github.APIError
	if errors.As(err, &api) && api.Status == http.StatusUnauthorized {
		return ErrTokenRevoked
	}
	return err
}

// Principal is the identity the access bindings are resolved against.
func (a *Auth) Principal(s *Session) rbac.Principal {
	return rbac.Principal{
		Provider: s.provider, Login: s.login, Email: s.email, EmailVerified: s.email != "",
		Groups: s.groups, Orgs: s.orgs, Teams: s.teams,
	}
}

// GrantSource adds grants for a principal from a provisioned directory; Gen changes whenever its answers may change.
type GrantSource interface {
	GrantsFor(ctx context.Context, p rbac.Principal) ([]rbac.Grant, error)
	Gen() uint64
}

const genPrime = 0x9E3779B97F4A7C15

func (a *Auth) grantGen() uint64 {
	gen := a.Bindings.Gen()
	if a.Directory != nil {
		gen ^= a.Directory.Gen() * genPrime
	}
	return gen
}

func (a *Auth) resolveGrants(ctx context.Context, s *Session) []rbac.Grant {
	if a.Bindings == nil {
		return nil
	}
	p := a.Principal(s)
	out := rbac.ResolveBindings(a.Bindings.List(), p)
	if a.Directory == nil {
		return out
	}
	extra, err := a.Directory.GrantsFor(ctx, p)
	if err != nil {
		a.logger().Warn("directory grants not resolved", "err", err.Error())
		return out
	}
	return append(out, extra...)
}

func (a *Auth) loadMembership(ctx context.Context, s *Session) error {
	if a.Membership == nil || a.Bindings == nil || s.token == "" {
		return nil
	}
	m, err := a.Membership(ctx, s.token)
	if err != nil {
		return err
	}
	s.orgs, s.teams = m.Orgs, m.Teams
	return nil
}
