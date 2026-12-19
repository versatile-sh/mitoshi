package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/retrieval"
)

const maxAIBody = 16 << 10

// AIOptions carries the operator `ai` block, the per-tenant settings store and, when the assistant is on, its providers and conversation store.
type AIOptions struct {
	Operator  policy.Operator
	Store     policy.Store
	Providers *provider.Set
	Chats     conv.Store
	Retrieval *retrieval.Searcher
}

func (a AIOptions) assistant() bool {
	return a.Operator.Enabled && a.Providers != nil && a.Chats != nil
}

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

type aiPut struct {
	Version int            `json:"version"`
	Setting policy.Setting `json:"setting"`
}

func (s *Server) mountAI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/ai", s.handleAIGet)
	mux.HandleFunc("PUT /api/admin/ai", s.handleAIPut)
}

func (s *Server) aiStore() policy.Store { return s.opt.AI.Store }

func (s *Server) aiTenant(w http.ResponseWriter, r *http.Request) (actor, tenant string, ok bool) {
	sess, live := s.liveSession(r)
	switch {
	case !live:
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return "", "", false
	case s.opt.Policy == nil || !sess.linked:
		writeProblem(w, r, http.StatusNotFound, "not found")
		return "", "", false
	}
	user := s.userOf(sess)
	var tenants []string
	for _, t := range s.auditTenants() {
		if t != systemTenant {
			tenants = append(tenants, t)
		}
	}
	if want := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("tenant"))); want != "" {
		tenants = slices.DeleteFunc(tenants, func(t string) bool { return t != want })
	}
	var allowed []string
	for _, t := range tenants {
		d := s.opt.Policy.Decide(subjectOf(user), Resource{Owner: t, Complete: true}, ActionAdminAI)
		if d.Allow {
			allowed = append(allowed, t)
			s.auditDecision(r.Context(), user, ActionAdminAI, t, d)
		}
	}
	switch len(allowed) {
	case 0:
		s.auditDecision(r.Context(), user, ActionAdminAI, "ai", Decision{Rule: "default-deny", Reason: "no rule allows this"})
		writeProblem(w, r, http.StatusNotFound, "not found")
		return "", "", false
	case 1:
		return actorOf(user), allowed[0], true
	}
	writeProblem(w, r, http.StatusBadRequest, "tenant is required")
	return "", "", false
}

func (s *Server) aiViewOf(tenant string, v policy.Versioned) aiView {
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

func (s *Server) handleAIGet(w http.ResponseWriter, r *http.Request) {
	_, tenant, ok := s.aiTenant(w, r)
	if !ok {
		return
	}
	v, err := s.aiStore().Get(r.Context(), tenant)
	if err != nil {
		writeProblem(w, r, http.StatusInternalServerError, "the AI setting could not be read")
		return
	}
	writeJSON(w, http.StatusOK, s.aiViewOf(tenant, v))
}

func (s *Server) handleAIPut(w http.ResponseWriter, r *http.Request) {
	actor, tenant, ok := s.aiTenant(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	var body aiPut
	if !decodeJSON(w, r, maxAIBody, true, &body, "the body is not a valid AI setting") {
		return
	}
	op := s.opt.AI.Operator
	if !op.Enabled {
		writeProblem(w, r, http.StatusConflict, "the operator has not enabled the assistant")
		return
	}
	next := body.Setting.Normalized()
	if errs := next.Validate(op); len(errs) > 0 {
		res := applyResult{detail: "the AI setting is not valid"}
		for _, e := range errs {
			res.errs = append(res.errs, fieldError{Field: e.Field, Message: e.Message})
		}
		s.writeValidation(w, r, res)
		return
	}
	ctx := withActor(context.WithoutCancel(r.Context()), actor)
	var auditFailed bool
	saved, err := s.aiStore().Put(ctx, tenant, body.Version, next, func(v policy.Setting) string { return digestOf(v) },
		func(before, after policy.Versioned) error {
			detail := "tenant=" + tenant + " version=" + strconv.Itoa(after.Version) +
				" before_digest=" + digestOf(before.Setting.Normalized()) + " after_digest=" + after.Digest
			if err := s.auditErr(ctx, actor, "ai.settings.update", tenant, detail); err != nil {
				auditFailed = true
				return err
			}
			return nil
		})
	switch {
	case errors.Is(err, policy.ErrConflict):
		writeProblem(w, r, http.StatusConflict, "the setting changed since you loaded it; reload and retry")
	case auditFailed:
		s.metrics.auditFailed.Add(1)
		writeProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	case err != nil:
		writeProblem(w, r, http.StatusInternalServerError, "the AI setting could not be saved")
	default:
		writeJSON(w, http.StatusOK, s.aiViewOf(tenant, saved))
	}
}
