package server

import (
	"context"
	"net/http"
)

func (s *Server) auditDenied(r *http.Request, actor, action, target, detail string) {
	s.auditW.Denied(r, actor, action, target, detail)
}

func (s *Server) audit(ctx context.Context, actor, action, target, detail string) {
	s.auditW.Audit(ctx, actor, action, target, detail)
}

func (s *Server) auditErr(ctx context.Context, actor, action, target, detail string) error {
	return s.auditW.Err(ctx, actor, action, target, detail)
}

func (s *Server) auditRequired(w http.ResponseWriter, r *http.Request, ctx context.Context, actor, action, target, detail string) bool {
	return s.auditW.Required(w, r, ctx, actor, action, target, detail)
}
