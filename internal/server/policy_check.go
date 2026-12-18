package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
)

const (
	maxCheckBody   = 64 << 10
	maxCheckItems  = 100
	maxCheckString = 200
	systemTenant   = "_system"
)

type checkSubject struct {
	Login  string            `json:"login"`
	Email  string            `json:"email"`
	Groups []string          `json:"groups"`
	Claims map[string]string `json:"claims"`
}

type checkResource struct {
	Owner      string   `json:"owner"`
	Name       string   `json:"name"`
	Topics     []string `json:"topics"`
	Visibility string   `json:"visibility"`
	Complete   *bool    `json:"complete"`
}

type policyCheckRequest struct {
	Subject  checkSubject  `json:"subject"`
	Action   Action        `json:"action"`
	Resource checkResource `json:"resource"`
}

type policyCheckResult struct {
	Allow   bool     `json:"allow"`
	Rule    string   `json:"rule"`
	Reason  string   `json:"reason"`
	Roles   []string `json:"roles"`
	Matched *Rule    `json:"matched,omitempty"`
}

var errCheckInput = errors.New("invalid policy check")

func shortStrings(in []string) bool {
	return len(in) <= maxCheckItems && !slices.ContainsFunc(in, func(s string) bool { return len(s) > maxCheckString })
}

func (q policyCheckRequest) valid() bool {
	if !validAction(q.Action) || len(q.Subject.Claims) > maxCheckItems || !shortStrings(q.Subject.Groups) || !shortStrings(q.Resource.Topics) {
		return false
	}
	for k, v := range q.Subject.Claims {
		if len(k) > maxCheckString || len(v) > maxCheckString {
			return false
		}
	}
	return shortStrings([]string{q.Subject.Login, q.Subject.Email, q.Resource.Owner, q.Resource.Name, q.Resource.Visibility})
}

func (q policyCheckRequest) decide(p *Policy) policyCheckResult {
	resource := Resource{
		Owner: q.Resource.Owner, Name: q.Resource.Name, Topics: q.Resource.Topics, Visibility: q.Resource.Visibility,
		Complete: q.Resource.Complete == nil || *q.Resource.Complete,
	}
	subject := Subject{Login: q.Subject.Login, Email: q.Subject.Email, Groups: q.Subject.Groups, Claims: q.Subject.Claims}
	d := p.Decide(subject, resource, q.Action)
	out := policyCheckResult{Allow: d.Allow, Rule: d.Rule, Reason: d.Reason, Roles: p.RolesOf(q.Subject.Groups)}
	if i := slices.IndexFunc(p.Rules, func(r Rule) bool { return r.ID == d.Rule }); i >= 0 {
		out.Matched = &p.Rules[i]
	}
	return out
}

func decodeCheck(w http.ResponseWriter, r *http.Request) (policyCheckRequest, error) {
	var q policyCheckRequest
	dec := json.NewDecoder(io.LimitReader(http.MaxBytesReader(w, r.Body, maxCheckBody), maxCheckBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil || !q.valid() {
		return q, errCheckInput
	}
	return q, nil
}

func (s *Server) adminGate(w http.ResponseWriter, r *http.Request, action Action) (User, bool) {
	sess, ok := s.opt.Auth.session(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return User{}, false
	}
	if s.opt.Policy == nil {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return User{}, false
	}
	user := s.userOf(sess)
	var last Decision
	for _, t := range s.auditTenants() {
		last = s.opt.Policy.Decide(subjectOf(user), Resource{Owner: t, Complete: true}, action)
		if last.Allow {
			s.auditDecision(r.Context(), user, action, t, last)
			return user, true
		}
	}
	s.auditDecision(r.Context(), user, action, systemTenant, last)
	writeProblem(w, r, http.StatusNotFound, "not found")
	return User{}, false
}

func (s *Server) handlePolicyCheck(w http.ResponseWriter, r *http.Request) {
	if !s.originOK(r) {
		writeProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	user, ok := s.adminGate(w, r, ActionAdminAudit)
	if !ok {
		return
	}
	q, err := decodeCheck(w, r)
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "invalid policy check")
		return
	}
	s.audit(r.Context(), actorOf(user), "policy.check", systemTenant, "action="+string(q.Action))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, q.decide(s.opt.Policy))
}

type policyRulesView struct {
	Version int                 `json:"version"`
	Roles   map[string][]string `json:"roles"`
	Grants  map[string][]Action `json:"grants"`
	Rules   []Rule              `json:"rules"`
}

func (s *Server) handlePolicyRules(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminGate(w, r, ActionAdminAudit); !ok {
		return
	}
	v := policyRulesView{Version: s.opt.Policy.Version, Roles: s.opt.Policy.Roles, Grants: map[string][]Action{}, Rules: s.opt.Policy.Rules}
	for name, actions := range roleActions {
		v.Grants[name] = actions
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, v)
}
