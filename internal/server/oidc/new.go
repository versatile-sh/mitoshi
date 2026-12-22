package oidc

import (
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

// CallbackPath is where the provider with this id sends the browser back to; the identity section keeps the short path.
func CallbackPath(id string) string {
	if id == auth.LegacyIDPID {
		return "/auth/callback"
	}
	return "/auth/callback/" + id
}

// BackchannelPath is where the provider with this id reports the sessions that it ended.
func BackchannelPath(id string) string { return "/auth/backchannel-logout/" + id }

// New is the client of one configured provider, with what its preset knows.
func New(p auth.ProviderConfig, secret *secrets.Value, publicURL string) *IDP {
	known := p.Preset()
	return &IDP{
		Issuer: p.Issuer, ClientID: p.ClientID, ClientSecret: secret, PublicURL: publicURL, GroupsClaim: p.GroupsClaim, GroupKeys: known.GroupKeys,
		Scopes: p.Scopes, CallbackPath: CallbackPath(p.ID), Require: p.Require.Level(), AskClaims: known.Claims,
		EndSession: p.Logout == auth.LogoutProvider, LogoutReturn: known.LogoutReturn,
	}
}
