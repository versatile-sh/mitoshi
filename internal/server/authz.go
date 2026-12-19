package server

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strconv"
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
	} else if !s.denyLimiter.allow(actorOf(u) + "\x00" + string(action)) {
		s.metrics.auditDropped.Add(1)
		return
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
		if audit {
			s.auditDenied(r, "anonymous", "authz.unauthenticated", repo, "")
		}
		return http.StatusUnauthorized, "login required"
	}
	if !sess.linked {
		return http.StatusForbidden, msgLinkRequired
	}
	if !s.repos.allows(repo) {
		if audit {
			s.auditDenied(r, actorOf(s.userOf(sess)), "authz.repo-not-allowed", repo, "")
		}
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
	if len(actions) == 0 {
		return http.StatusNotFound, "not found"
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

func (s *Server) handleSCIMDelete(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "1")
		writeProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	tok := bearer(r)
	if s.opt.SCIMToken == "" || tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.opt.SCIMToken)) != 1 {
		s.auditDenied(r, "anonymous", "scim.denied", "", "reason=invalid_token")
		writeProblem(w, r, http.StatusUnauthorized, "invalid token")
		return
	}
	id := r.PathValue("id")
	if id == "" || len(id) > maxClaimLen {
		writeProblem(w, r, http.StatusBadRequest, "invalid id")
		return
	}
	n := s.opt.Auth.DeprovisionSubject(id)
	if !s.auditRequired(w, r, r.Context(), "scim", "scim.deprovision", id, "sessions="+strconv.Itoa(n)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminDecision(r *http.Request, action Action, target string) (actor string, status int) {
	if s.opt.Auth == nil {
		return "local", 0
	}
	sess, ok := s.liveSession(r)
	switch {
	case !ok:
		return "", http.StatusUnauthorized
	case s.opt.Policy == nil || !sess.linked:
		return "", http.StatusNotFound
	}
	user := s.userOf(sess)
	d := s.systemDecision(user, action)
	s.auditDecision(r.Context(), user, action, target, d)
	if !d.Allow {
		return "", http.StatusNotFound
	}
	return actorOf(user), 0
}

// systemDecision decides a global action (bindings, revoke, settings, metrics): only an allow on the system scope counts, never an allow on one organization.
func (s *Server) systemDecision(u User, action Action) Decision {
	return s.opt.Policy.Decide(subjectOf(u), Resource{Owner: systemTenant, Complete: true}, action)
}

func (s *Server) sessionActor(w http.ResponseWriter, r *http.Request, action Action, target string) (string, bool) {
	actor, status := s.adminDecision(r, action, target)
	switch status {
	case 0:
		return actor, true
	case http.StatusUnauthorized:
		writeProblem(w, r, status, "login required")
	default:
		writeProblem(w, r, http.StatusNotFound, "not found")
	}
	return "", false
}
