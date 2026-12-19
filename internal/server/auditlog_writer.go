package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func (s *Server) auditDenied(r *http.Request, actor, action, target, detail string) {
	if !s.denyLimiter.Allow(httpx.ClientIP(r, s.opt.TrustedProxies) + "\x00" + action) {
		s.metrics.AuditDropped.Add(1)
		return
	}
	s.audit(r.Context(), actor, action, target, strings.TrimSpace(detail))
}

func (s *Server) audit(ctx context.Context, actor, action, target, detail string) {
	_ = s.auditErr(ctx, actor, action, target, detail)
}

func (s *Server) auditErr(ctx context.Context, actor, action, target, detail string) error {
	if s.deps.Store == nil {
		return nil
	}
	e := model.AuditEntry{T: s.now(), Actor: actor, Action: action, Target: target, Detail: httpx.JoinDetail(detail, httpx.MetaSuffix(ctx))}
	err := s.deps.Store.Audit(ctx, e)
	if err != nil {
		s.log.Warn("audit failed", "action", action, "err", err.Error())
	}
	return err
}

// auditRequired records an admin or policy change and answers 500 when the audit write fails.
func (s *Server) auditRequired(w http.ResponseWriter, r *http.Request, ctx context.Context, actor, action, target, detail string) bool {
	if s.auditErr(ctx, actor, action, target, detail) == nil {
		return true
	}
	s.metrics.AuditFailed.Add(1)
	httpx.WriteProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	return false
}
