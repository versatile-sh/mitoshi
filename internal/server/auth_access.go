package server

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

// PublicProviders lists the sign-in methods the login page offers; it never carries a secret.
func (a *Auth) PublicProviders() []ProviderInfo {
	switch {
	case len(a.Providers) > 0:
		return a.Providers
	case a.IDP != nil:
		return []ProviderInfo{{ID: legacyIDPID, Kind: kindOIDCGeneric, DisplayName: "Single sign-on", LoginURL: "/auth/login/" + legacyIDPID}}
	}
	return []ProviderInfo{{ID: githubProvider, Kind: githubProvider, DisplayName: "GitHub", LoginURL: "/auth/login/" + githubProvider}}
}

func (a *Auth) users() []accessUser {
	a.init()
	ctx, cancel := a.stateCtx(context.Background())
	defer cancel()
	recs, err := a.State.Sessions.List(ctx, a.now())
	if err != nil {
		a.logger().Warn("sessions not listed", "err", err.Error())
	}
	byKey := map[string]accessUser{}
	for _, rec := range recs {
		s, err := sessionOf(rec)
		if err != nil {
			continue
		}
		key := s.provider + "\x00" + s.login + "\x00" + s.sub
		row := accessUser{
			Login: s.login, Sub: s.sub, Email: s.email, Provider: s.provider,
			Roles: RoleSummary(s.grants), Grants: slices.Clone(s.grants), Since: s.since, Expires: s.exp,
		}
		if row.Grants == nil {
			row.Grants = []Grant{}
		}
		if cur, ok := byKey[key]; !ok || row.Since.After(cur.Since) {
			byKey[key] = row
		}
	}
	out := make([]accessUser, 0, len(byKey))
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
	a.init()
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
	return len(gone)
}

func actorOf(u User) string {
	switch {
	case u.Sub != "" && u.Login != "":
		return u.Sub + "/" + u.Login
	case u.Sub != "":
		return u.Sub
	}
	return u.Login
}

type accessUser struct {
	Login    string    `json:"login"`
	Sub      string    `json:"sub,omitempty"`
	Email    string    `json:"email,omitempty"`
	Provider string    `json:"provider"`
	Roles    []string  `json:"roles"`
	Grants   []Grant   `json:"grants"`
	Since    time.Time `json:"since"`
	Expires  time.Time `json:"expires"`
}

func (s *Server) userOf(sess *session) User {
	return User{Login: sess.login, Sub: sess.sub, Email: sess.email, Groups: sess.groups, Claims: sess.claims, Grants: sess.grants, token: sess.token}
}
