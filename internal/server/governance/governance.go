// Package governance serves the admin audit, compliance and policy-check endpoints.
package governance

import (
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auditstream"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// Config carries what the governance handlers read from the composition root.
type Config struct {
	Guard    *guard.Guard
	Sessions *auth.Handlers
	Policy   *rbac.Policy
	Store    model.Store
	Streams  *auditstream.Streamer
}

// Handlers serves the admin governance endpoints.
type Handlers struct {
	G        *guard.Guard
	sessions *auth.Handlers
	policy   *rbac.Policy
	store    model.Store
	streams  *auditstream.Streamer
}

// New builds Handlers from cfg.
func New(cfg Config) *Handlers {
	return &Handlers{G: cfg.Guard, sessions: cfg.Sessions, policy: cfg.Policy, store: cfg.Store, streams: cfg.Streams}
}

// Mount registers the governance routes in their fixed order.
func (s *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("GET /api/admin/audit", s.handleAdminAudit)
	mux.HandleFunc("GET /api/admin/audit/verify", s.handleAdminAuditVerify)
	mux.HandleFunc("GET /api/admin/audit/export", s.handleAdminAuditExport)
	mux.HandleFunc("GET /api/admin/audit/streams", s.handleAdminAuditStreams)
	mux.HandleFunc("GET /api/admin/policy/rules", s.handlePolicyRules)
	mux.HandleFunc("POST /api/admin/policy/check", s.handlePolicyCheck)
	mux.HandleFunc("GET /api/admin/compliance", s.handleCompliance)
}
