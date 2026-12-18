package server

import (
	"context"
	"crypto/subtle"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

// ActionAuthorizer decides one action on one repository and explains the decision.
type ActionAuthorizer interface {
	Authorize(ctx context.Context, user User, repo string, action Action) (Decision, error)
}

// PolicyAuthorizer allows an action only when GitHub lets the user's own token read the repository and the policy allows it.
type PolicyAuthorizer struct {
	Auth   *Auth
	Policy *Policy
}

func subjectOf(u User) Subject {
	return Subject{Login: u.Login, Email: u.Email, Groups: u.Groups, Claims: u.Claims, Grants: u.Grants}
}

// Authorize applies the live GitHub permission first, then the policy; both must allow.
func (p *PolicyAuthorizer) Authorize(ctx context.Context, u User, repo string, action Action) (Decision, error) {
	meta, ok := p.Auth.RepoInfo(ctx, u, repo)
	if !ok {
		return Decision{Rule: "github-permission", Reason: "repository not readable with the user token"}, nil
	}
	return p.Policy.Decide(subjectOf(u), Resource(meta), action), nil
}

// CanRead reports whether the user may read the runs of repo.
func (p *PolicyAuthorizer) CanRead(ctx context.Context, u User, repo string) (bool, error) {
	d, err := p.Authorize(ctx, u, repo, ActionReadRuns)
	return d.Allow, err
}

func actorOf(u User) string {
	switch {
	case u.Sub != "" && u.Login != "":
		return u.Sub + "/" + u.Login
	case u.Sub != "":
		return u.Sub
	}
	return u.Login
}

func (s *Server) auditDecision(ctx context.Context, u User, action Action, target string, d Decision) {
	verdict := "deny"
	if d.Allow {
		verdict = "allow"
	}
	s.audit(ctx, actorOf(u), string(action), target, verdict+" rule="+d.Rule+" reason="+d.Reason)
}

func (s *Server) userOf(sess *session) User {
	return User{Login: sess.login, Sub: sess.sub, Email: sess.email, Groups: sess.groups, Claims: sess.claims, Grants: sess.grants, token: sess.token}
}

func (s *Server) check(r *http.Request, repo string, actions ...Action) (int, string) {
	return s.checkWith(r, repo, true, actions...)
}

func (s *Server) checkWith(r *http.Request, repo string, audit bool, actions ...Action) (int, string) {
	sess, ok := s.liveSession(r)
	if !ok {
		return http.StatusUnauthorized, "login required"
	}
	if !sess.linked {
		return http.StatusForbidden, msgLinkRequired
	}
	if !s.repos.allows(repo) {
		return http.StatusNotFound, "not found"
	}
	az := s.opt.Authz
	if az == nil {
		az = s.opt.Auth
	}
	user := s.userOf(sess)
	aa, ok := az.(ActionAuthorizer)
	if !ok {
		allowed, err := az.CanRead(r.Context(), user, repo)
		if err != nil || !allowed {
			return http.StatusNotFound, "not found"
		}
		return 0, ""
	}
	for _, a := range actions {
		d, err := aa.Authorize(r.Context(), user, repo, a)
		if err != nil {
			d = Decision{Rule: "authorizer-error", Reason: "authorizer failed"}
		}
		if audit {
			s.auditDecision(r.Context(), user, a, repo, d)
		}
		if !d.Allow {
			return http.StatusNotFound, "not found"
		}
	}
	return 0, ""
}

const msgLinkRequired = "account link required"

var tenantPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

const maxAuditRows = 1000

func (s *Server) auditTenants() []string {
	seen := map[string]bool{"_system": true}
	for _, p := range s.opt.Repos {
		owner, _, _ := strings.Cut(strings.ToLower(p), "/")
		seen[owner] = true
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func (s *Server) handleAdminAudit(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.liveSession(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return
	}
	reader, canRead := s.deps.Store.(store.Reader)
	if s.opt.Policy == nil || s.deps.Store == nil || !canRead {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	user := s.userOf(sess)
	tenants := s.auditTenants()
	if t := r.URL.Query().Get("tenant"); t != "" {
		if !tenantPattern.MatchString(t) {
			writeProblem(w, r, http.StatusBadRequest, "invalid tenant")
			return
		}
		tenants = []string{strings.ToLower(t)}
	}
	limit := intParam(r, "limit", 200, 1, maxAuditRows)
	out := []model.AuditEntry{}
	allowedAny := false
	for _, t := range tenants {
		d := s.opt.Policy.Decide(subjectOf(user), Resource{Owner: t, Complete: true}, ActionAdminAudit)
		s.auditDecision(r.Context(), user, ActionAdminAudit, t, d)
		if !d.Allow {
			continue
		}
		allowedAny = true
		rows, err := reader.AuditEntries(r.Context(), t)
		if err != nil {
			writeProblem(w, r, http.StatusBadGateway, "audit unavailable")
			return
		}
		out = append(out, rows...)
	}
	if !allowedAny {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T.Before(out[j].T) })
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSCIMDelete(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "1")
		writeProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	tok := bearer(r)
	if s.opt.SCIMToken == "" || tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.opt.SCIMToken)) != 1 {
		writeProblem(w, r, http.StatusUnauthorized, "invalid token")
		return
	}
	id := r.PathValue("id")
	if id == "" || len(id) > maxClaimLen {
		writeProblem(w, r, http.StatusBadRequest, "invalid id")
		return
	}
	n := s.opt.Auth.RevokeSubject(id)
	s.audit(r.Context(), "scim", "scim.deprovision", id, "sessions="+strconv.Itoa(n))
	w.WriteHeader(http.StatusNoContent)
}
