package server

import (
	"context"
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
)

type session = auth.Session

type idpAdapter struct{ *IDP }

func (a idpAdapter) Exchange(ctx context.Context, code, verifier, nonce string) (auth.Identity, error) {
	id, err := a.IDP.Exchange(ctx, code, verifier, nonce)
	return auth.Identity{Subject: id.Subject, Email: id.Email, Groups: id.Groups, Claims: id.Claims, AuthTime: id.AuthTime}, err
}

func (s *Server) userOf(sess *session) auth.User { return s.guard.UserOf(sess) }

func (s *Server) liveSession(r *http.Request) (*session, bool) { return s.authH.LiveSession(r) }

func (s *Server) csrfOK(r *http.Request) bool { return s.authH.CSRFOK(r) }

func (s *Server) originOK(r *http.Request) bool { return s.authH.OriginOK(r) }

// ProviderConfig keeps the legacy spelling for files that move later.
type ProviderConfig = auth.ProviderConfig

const (
	legacyIDPID    = auth.LegacyIDPID
	githubProvider = auth.GitHubProvider
)

// ExpandProviders keeps the legacy spelling for files that move later.
func ExpandProviders(in []ProviderConfig) ([]ProviderConfig, error) { return auth.ExpandProviders(in) }

func pkceChallenge(verifier string) string { return auth.PKCEChallenge(verifier) }
