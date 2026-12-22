package governance

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	maxCheckBody   = 64 << 10
	maxCheckItems  = 100
	maxCheckString = 200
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
	Action   rbac.Action   `json:"action"`
	Resource checkResource `json:"resource"`
}

// PolicyCheckResult is the answer of a policy check.
type PolicyCheckResult struct {
	Allow   bool       `json:"allow"`
	Rule    string     `json:"rule"`
	Reason  string     `json:"reason"`
	Roles   []string   `json:"roles"`
	Matched *rbac.Rule `json:"matched,omitempty"`
}

var errCheckInput = errors.New("invalid policy check")

func shortStrings(in []string) bool {
	return len(in) <= maxCheckItems && !slices.ContainsFunc(in, func(s string) bool { return len(s) > maxCheckString })
}

func (q policyCheckRequest) valid() bool {
	if !rbac.ValidAction(q.Action) || len(q.Subject.Claims) > maxCheckItems || !shortStrings(q.Subject.Groups) || !shortStrings(q.Resource.Topics) {
		return false
	}
	for k, v := range q.Subject.Claims {
		if len(k) > maxCheckString || len(v) > maxCheckString {
			return false
		}
	}
	return shortStrings([]string{q.Subject.Login, q.Subject.Email, q.Resource.Owner, q.Resource.Name, q.Resource.Visibility})
}

func (q policyCheckRequest) decide(p *rbac.Policy) PolicyCheckResult {
	resource := rbac.Resource{
		Owner: q.Resource.Owner, Name: q.Resource.Name, Topics: q.Resource.Topics, Visibility: q.Resource.Visibility,
		Complete: q.Resource.Complete == nil || *q.Resource.Complete,
	}
	subject := rbac.Subject{Login: q.Subject.Login, Email: q.Subject.Email, Groups: q.Subject.Groups, Claims: q.Subject.Claims}
	d := p.Decide(subject, resource, q.Action)
	out := PolicyCheckResult{Allow: d.Allow, Rule: d.Rule, Reason: d.Reason, Roles: p.RolesOf(q.Subject.Groups)}
	if i := slices.IndexFunc(p.Rules, func(r rbac.Rule) bool { return r.ID == d.Rule }); i >= 0 {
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

func (s *Handlers) linkedSession(w http.ResponseWriter, r *http.Request) (*auth.Session, bool) {
	sess, ok := s.sessions.LiveSession(r)
	switch {
	case !ok:
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
	case !sess.Admitted():
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	default:
		return sess, true
	}
	return nil, false
}

func (s *Handlers) adminGate(w http.ResponseWriter, r *http.Request, action rbac.Action) (auth.User, bool) {
	sess, ok := s.linkedSession(w, r)
	if !ok {
		return auth.User{}, false
	}
	if s.policy == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return auth.User{}, false
	}
	user := s.G.UserOf(sess)
	d := s.G.SystemDecision(user, action)
	s.G.AuditDecision(r.Context(), user, action, rbac.SystemTenant, d)
	if d.Allow {
		return user, true
	}
	httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	return auth.User{}, false
}

func (s *Handlers) handlePolicyCheck(w http.ResponseWriter, r *http.Request) {
	if !s.sessions.OriginOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	user, ok := s.adminGate(w, r, rbac.ActionAdminAudit)
	if !ok {
		return
	}
	q, err := decodeCheck(w, r)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid policy check")
		return
	}
	s.G.Audit(r.Context(), auth.ActorOf(user), "policy.check", rbac.SystemTenant, "action="+string(q.Action))
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, q.decide(s.policy))
}

// PolicyRulesView is the policy rules document.
type PolicyRulesView struct {
	Version int                      `json:"version"`
	Roles   map[string][]string      `json:"roles"`
	Grants  map[string][]rbac.Action `json:"grants"`
	Rules   []rbac.Rule              `json:"rules"`
}

func (s *Handlers) handlePolicyRules(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminGate(w, r, rbac.ActionAdminAudit); !ok {
		return
	}
	v := PolicyRulesView{Version: s.policy.Version, Roles: s.policy.Roles, Grants: map[string][]rbac.Action{}, Rules: s.policy.Rules}
	for name, actions := range rbac.RoleActions {
		v.Grants[name] = actions
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, v)
}
