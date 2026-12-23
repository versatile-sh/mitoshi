package aiapi

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const maxAIBody = 16 << 10

type aiProviderView struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Locality string   `json:"locality"`
	Models   []string `json:"models"`
}

type aiOperatorView struct {
	Enabled   bool             `json:"enabled"`
	Providers []aiProviderView `json:"providers"`
	Default   policy.Default   `json:"default"`
	Budgets   policy.Budgets   `json:"budgets"`
	Limits    policy.Limits    `json:"limits"`
}

type aiView struct {
	Tenant   string         `json:"tenant"`
	Version  int            `json:"version"`
	Digest   string         `json:"digest"`
	Setting  policy.Setting `json:"setting"`
	Operator aiOperatorView `json:"operator"`
	Classes  []policy.Class `json:"classes"`
	Retain   map[string]int `json:"retention_days"`
}

// AIPut is the body of an AI setting update.
type AIPut struct {
	Version int            `json:"version"`
	Setting policy.Setting `json:"setting"`
}

// MountAI registers the AI settings endpoints.
func (s *Handlers) MountAI(mux httpx.Router) {
	mux.HandleFunc("GET /api/admin/ai", s.handleAIGet)
	mux.HandleFunc("PUT /api/admin/ai", s.handleAIPut)
}

// AIStore returns the store of per-tenant AI settings.
func (s *Handlers) AIStore() policy.Store { return s.opt.AI.Store }

func (s *Handlers) aiTenant(w http.ResponseWriter, r *http.Request) (actor, tenant string, ok bool) {
	sess, live := s.sessions.LiveSession(r)
	switch {
	case !live:
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return "", "", false
	case s.opt.Policy == nil || !sess.Linked():
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return "", "", false
	}
	user := s.G.UserOf(sess)
	var tenants []string
	for _, t := range s.G.AuditTenants() {
		if t != rbac.SystemTenant {
			tenants = append(tenants, t)
		}
	}
	if want := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("tenant"))); want != "" {
		tenants = slices.DeleteFunc(tenants, func(t string) bool { return t != want })
	}
	var allowed []string
	for _, t := range tenants {
		d := s.opt.Policy.Decide(guard.SubjectOf(user), rbac.Resource{Owner: t, Complete: true}, rbac.ActionAdminAI)
		if d.Allow {
			allowed = append(allowed, t)
			s.G.AuditDecision(r.Context(), user, rbac.ActionAdminAI, t, d)
		}
	}
	switch len(allowed) {
	case 0:
		s.G.AuditDecision(r.Context(), user, rbac.ActionAdminAI, "ai", rbac.Decision{Rule: "default-deny", Reason: "no rule allows this"})
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return "", "", false
	case 1:
		return auth.ActorOf(user), allowed[0], true
	}
	httpx.WriteProblem(w, r, http.StatusBadRequest, "tenant is required")
	return "", "", false
}

func (s *Handlers) aiViewOf(tenant string, v policy.Versioned) aiView {
	op := s.opt.AI.Operator
	ov := aiOperatorView{Enabled: op.Enabled, Providers: []aiProviderView{}, Default: op.Default, Budgets: op.Budgets, Limits: op.Limits}
	for _, p := range op.Providers {
		ov.Providers = append(ov.Providers, aiProviderView{ID: p.ID, Kind: p.Kind, Locality: string(p.Locality), Models: p.Models})
	}
	set := v.Setting.Normalized()
	return aiView{
		Tenant: tenant, Version: v.Version, Digest: v.Digest, Setting: set, Operator: ov, Classes: policy.AllClasses,
		Retain: map[string]int{"default": policy.DefaultRetentionDays, "max": policy.MaxRetentionDays},
	}
}

func (s *Handlers) handleAIGet(w http.ResponseWriter, r *http.Request) {
	_, tenant, ok := s.aiTenant(w, r)
	if !ok {
		return
	}
	v, err := s.AIStore().Get(r.Context(), tenant)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the AI setting could not be read")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.aiViewOf(tenant, v))
}

func (s *Handlers) handleAIPut(w http.ResponseWriter, r *http.Request) {
	actor, tenant, ok := s.aiTenant(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	var body AIPut
	if !httpx.DecodeJSON(w, r, maxAIBody, true, &body, "the body is not a valid AI setting") {
		return
	}
	op := s.opt.AI.Operator
	if !op.Enabled {
		httpx.WriteProblem(w, r, http.StatusConflict, "the operator has not enabled the assistant")
		return
	}
	next := body.Setting.Normalized()
	if errs := next.Validate(op); len(errs) > 0 {
		var fes []httpx.FieldError
		for _, e := range errs {
			fes = append(fes, httpx.FieldError{Field: e.Field, Message: e.Message})
		}
		httpx.WriteValidation(w, r, "the AI setting is not valid", fes)
		return
	}
	ctx, done := httpx.Finish(guard.WithActor(r.Context(), actor))
	defer done()
	var auditFailed bool
	saved, err := s.AIStore().Put(ctx, tenant, body.Version, next, func(v policy.Setting) string { return httpx.DigestOf(v) },
		func(before, after policy.Versioned) error {
			detail := "tenant=" + tenant + " version=" + strconv.Itoa(after.Version) +
				" before_digest=" + httpx.DigestOf(before.Setting.Normalized()) + " after_digest=" + after.Digest
			if err := s.G.Err(ctx, actor, "ai.settings.update", tenant, detail); err != nil {
				auditFailed = true
				return err
			}
			return nil
		})
	switch {
	case errors.Is(err, policy.ErrConflict):
		httpx.WriteProblem(w, r, http.StatusConflict, "the setting changed since you loaded it; reload and retry")
	case auditFailed:
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	case err != nil:
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the AI setting could not be saved")
	default:
		httpx.WriteJSON(w, http.StatusOK, s.aiViewOf(tenant, saved))
	}
}
