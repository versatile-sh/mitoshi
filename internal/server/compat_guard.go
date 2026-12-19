package server

import (
	"context"
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
)

type (
	ActionAuthorizer = guard.ActionAuthorizer
	PolicyAuthorizer = guard.PolicyAuthorizer
)

const (
	msgLinkRequired       = guard.MsgLinkRequired
	contentSecurityPolicy = guard.ContentSecurityPolicy
	hstsValue             = guard.HSTSValue
	maxRequestBody        = guard.MaxRequestBody
	authRate              = guard.AuthRate
	authBurst             = guard.AuthBurst
	denyAuditRate         = guard.DenyAuditRate
	denyAuditBurst        = guard.DenyAuditBurst
)

var errAuditFailed = guard.ErrAuditFailed

func subjectOf(u auth.User) Subject { return guard.SubjectOf(u) }

func withActor(ctx context.Context, actor string) context.Context { return guard.WithActor(ctx, actor) }

func actorFrom(ctx context.Context) string { return guard.ActorFrom(ctx) }

func (s *Server) auditDecision(ctx context.Context, u auth.User, action Action, target string, d Decision) {
	s.guard.AuditDecision(ctx, u, action, target, d)
}

func (s *Server) check(r *http.Request, repo string, actions ...Action) (int, string) {
	return s.guard.Check(r, repo, actions...)
}

func (s *Server) checkWith(r *http.Request, repo string, audit bool, actions ...Action) (int, string) {
	return s.guard.CheckWith(r, repo, audit, actions...)
}

func (s *Server) handleSCIMDelete(w http.ResponseWriter, r *http.Request) { s.guard.SCIMDelete(w, r) }

func (s *Server) adminDecision(r *http.Request, action Action, target string) (string, int) {
	return s.guard.AdminDecision(r, action, target)
}

func (s *Server) systemDecision(u auth.User, action Action) Decision {
	return s.guard.SystemDecision(u, action)
}

func (s *Server) sessionActor(w http.ResponseWriter, r *http.Request, action Action, target string) (string, bool) {
	return s.guard.SessionActor(w, r, action, target)
}

func (s *Server) secureHeaders(next http.Handler) http.Handler { return s.guard.SecureHeaders(next) }

func (s *Server) limitAuth(next http.Handler) http.Handler { return s.guard.LimitAuth(next) }

func (s *Server) csrfGuard(next http.Handler) http.Handler { return s.guard.CSRFGuard(next) }

func (s *Server) withRequestMeta(next http.Handler) http.Handler {
	return s.guard.WithRequestMeta(next)
}

func (s *Server) rolesOf(sess *session) []string { return s.guard.RolesOf(sess) }

func (s *Server) auditTenants() []string { return s.guard.AuditTenants() }

func (s *Server) ingestToken() string { return s.guard.IngestToken() }

func (s *Server) ingestTokenOK(r *http.Request) bool { return s.guard.IngestTokenOK(r) }

func (s *Server) rotateIngestToken(publish func(string) (string, error)) bool {
	return s.guard.RotateIngestToken(publish)
}

func (s *Server) settingsActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	return s.guard.SettingsActor(w, r)
}

func (s *Server) mutationAllowed(w http.ResponseWriter, r *http.Request) bool {
	return s.guard.MutationAllowed(w, r)
}
