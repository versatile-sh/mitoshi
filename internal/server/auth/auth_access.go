package auth

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// PublicProviders lists the sign-in methods the login page offers; it never carries a secret.
func (a *Auth) PublicProviders() []ProviderInfo {
	switch {
	case len(a.Providers) > 0:
		return a.Providers
	case a.IDP != nil:
		return []ProviderInfo{{ID: LegacyIDPID, Kind: kindOIDCGeneric, DisplayName: "Single sign-on", LoginURL: "/auth/login/" + LegacyIDPID}}
	}
	return []ProviderInfo{{ID: GitHubProvider, Kind: GitHubProvider, DisplayName: "GitHub", LoginURL: "/auth/login/" + GitHubProvider}}
}

// Users lists the signed-in people, one row per identity, newest session first.
func (a *Auth) Users() []AccessUser {
	a.Init()
	ctx, cancel := a.stateCtx(context.Background())
	defer cancel()
	recs, err := a.State.Sessions.List(ctx, a.now())
	if err != nil {
		a.logger().Warn("sessions not listed", "err", err.Error())
	}
	byKey := map[string]AccessUser{}
	for _, rec := range recs {
		s, err := sessionOf(rec)
		if err != nil {
			continue
		}
		key := s.provider + "\x00" + s.login + "\x00" + s.sub
		row := AccessUser{
			Login: s.login, Sub: s.sub, Email: s.email, Provider: s.provider,
			Roles: rbac.RoleSummary(s.grants), Grants: slices.Clone(s.grants), Since: s.since, Expires: s.exp, WithoutGitHub: s.WithoutGitHub(),
		}
		if row.Grants == nil {
			row.Grants = []rbac.Grant{}
		}
		if cur, ok := byKey[key]; !ok || row.Since.After(cur.Since) {
			byKey[key] = row
		}
	}
	out := make([]AccessUser, 0, len(byKey))
	for _, u := range byKey {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Login != out[j].Login {
			return out[i].Login < out[j].Login
		}
		return out[i].Sub < out[j].Sub
	})
	return out
}

// RevokeLogin drops every session of one GitHub login and forgets its cached permissions.
func (a *Auth) RevokeLogin(login string) int {
	a.Init()
	login = strings.ToLower(strings.TrimSpace(login))
	if login == "" {
		return 0
	}
	ctx, cancel := a.stateCtx(context.Background())
	defer cancel()
	gone, err := a.State.Sessions.DeleteBy(ctx, state.Selector{Login: login})
	if err != nil {
		a.logger().Warn("sessions not revoked", "err", err.Error())
	}
	a.PurgeUser(login)
	a.loginEnded(login)
	return len(gone)
}

func (a *Auth) loginEnded(login string) {
	if login = strings.ToLower(strings.TrimSpace(login)); login != "" && a.OnLoginEnded != nil {
		a.OnLoginEnded(login)
	}
}

// ActorOf is the audit actor name of a user: sub/login, or whichever of the two is set.
func ActorOf(u User) string {
	switch {
	case u.Sub != "" && u.Login != "":
		return u.Sub + "/" + u.Login
	case u.Sub != "":
		return u.Sub
	}
	return u.Login
}

// AccessUser is one signed-in person as the admin access API reports it.
type AccessUser struct {
	Login    string       `json:"login"`
	Sub      string       `json:"sub,omitempty"`
	Email    string       `json:"email,omitempty"`
	Provider string       `json:"provider"`
	Roles    []string     `json:"roles"`
	Grants   []rbac.Grant `json:"grants"`
	Since    time.Time    `json:"since"`
	Expires  time.Time    `json:"expires"`

	WithoutGitHub bool `json:"without_github,omitempty"`
}

// User is the identity the session authorizes requests as.
func (s *Session) User() User {
	return User{Login: s.login, Sub: s.sub, Email: s.email, Groups: s.groups, Claims: s.claims, Grants: s.grants, Service: s.provider == ServiceProvider, WithoutGitHub: s.WithoutGitHub(), token: s.token}
}
