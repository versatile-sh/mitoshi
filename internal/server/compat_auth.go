package server

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
)

type session = auth.Session

func (s *Server) userOf(sess *session) auth.User { return s.guard.UserOf(sess) }

func (s *Server) liveSession(r *http.Request) (*session, bool) { return s.authH.LiveSession(r) }

func (s *Server) csrfOK(r *http.Request) bool { return s.authH.CSRFOK(r) }

func (s *Server) originOK(r *http.Request) bool { return s.authH.OriginOK(r) }

func pkceChallenge(verifier string) string { return auth.PKCEChallenge(verifier) }
