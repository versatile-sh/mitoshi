package guard

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// ActionAuthorizer decides one action on one repository and explains the decision.
type ActionAuthorizer interface {
	Authorize(ctx context.Context, user auth.User, repo string, action rbac.Action) (rbac.Decision, error)
}

// PolicyAuthorizer allows an action only when GitHub lets the user's own token read the repository and the policy allows it.
type PolicyAuthorizer struct {
	Auth   *auth.Auth
	Policy *rbac.Policy
}

// SubjectOf maps a signed-in user to the policy subject.
func SubjectOf(u auth.User) rbac.Subject {
	return rbac.Subject{Login: u.Login, Email: u.Email, Groups: u.Groups, Claims: u.Claims, Grants: u.Grants}
}

// Authorize applies the live GitHub permission first, then the policy; both must allow.
// A service account has no GitHub identity, so only the policy and its role binding decide.
func (p *PolicyAuthorizer) Authorize(ctx context.Context, u auth.User, repo string, action rbac.Action) (rbac.Decision, error) {
	if u.Service {
		owner, name, _ := strings.Cut(repo, "/")
		return p.Policy.Decide(SubjectOf(u), rbac.Resource{Owner: strings.ToLower(owner), Name: name}, action), nil
	}
	meta, ok := p.Auth.RepoInfo(ctx, u, repo)
	if !ok {
		return rbac.Decision{Rule: "github-permission", Reason: "repository not readable with the user token"}, nil
	}
	return p.Policy.Decide(SubjectOf(u), rbac.Resource(meta), action), nil
}

// CanRead reports whether the user may read the runs of repo.
func (p *PolicyAuthorizer) CanRead(ctx context.Context, u auth.User, repo string) (bool, error) {
	d, err := p.Authorize(ctx, u, repo, rbac.ActionReadRuns)
	return d.Allow, err
}

// AuditDecision records an authorization decision; denials are rate limited.
func (g *Guard) AuditDecision(ctx context.Context, u auth.User, action rbac.Action, target string, d rbac.Decision) {
	verdict := "deny"
	if d.Allow {
		verdict = "allow"
	} else if !g.cfg.DenyLimit.Allow(auth.ActorOf(u) + "\x00" + string(action)) {
		g.cfg.Metrics.AuditDropped.Add(1)
		return
	}
	g.Audit(ctx, auth.ActorOf(u), string(action), target, verdict+" rule="+d.Rule+" reason="+d.Reason)
}

// UserOf returns the user of a session.
func (g *Guard) UserOf(sess *auth.Session) auth.User { return sess.User() }

// Check authorizes the request for repo and audits the decision; it returns a non-zero status on denial.
func (g *Guard) Check(r *http.Request, repo string, actions ...rbac.Action) (int, string) {
	return g.CheckWith(r, repo, true, actions...)
}

// CheckWith is Check with the audit trail switchable.
func (g *Guard) CheckWith(r *http.Request, repo string, audit bool, actions ...rbac.Action) (int, string) {
	sess, ok := g.cfg.Sessions.LiveSession(r)
	if !ok {
		if audit {
			g.Denied(r, "anonymous", "authz.unauthenticated", repo, "")
		}
		return http.StatusUnauthorized, "login required"
	}
	if !sess.Linked() {
		return http.StatusForbidden, MsgLinkRequired
	}
	if !g.cfg.Repos.Allows(repo) {
		if audit {
			g.Denied(r, auth.ActorOf(g.UserOf(sess)), "authz.repo-not-allowed", repo, "")
		}
		return http.StatusNotFound, "not found"
	}
	az := g.cfg.Authz
	if az == nil {
		az = g.cfg.Auth
	}
	user := g.UserOf(sess)
	if sess.APIToken() != nil && !g.tokenAllowsAll(r, sess, repo, actions) {
		return http.StatusNotFound, "not found"
	}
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
			d = rbac.Decision{Rule: "authorizer-error", Reason: "authorizer failed"}
		}
		if audit {
			g.AuditDecision(r.Context(), user, a, repo, d)
		}
		if !d.Allow {
			return http.StatusNotFound, "not found"
		}
	}
	return 0, ""
}

// MsgLinkRequired is the problem detail for a session without a linked account.
const MsgLinkRequired = "account link required"

// SCIMDelete deprovisions a subject through the SCIM bearer token.
func (g *Guard) SCIMDelete(w http.ResponseWriter, r *http.Request) {
	if !g.cfg.Limiter.Allow(httpx.ClientIP(r, g.cfg.TrustedProxies)) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	tok := httpx.Bearer(r)
	if g.cfg.SCIMToken == "" || tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(g.cfg.SCIMToken)) != 1 {
		g.Denied(r, "anonymous", "scim.denied", "", "reason=invalid_token")
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "invalid token")
		return
	}
	id := r.PathValue("id")
	if id == "" || len(id) > core.MaxClaimLen {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid id")
		return
	}
	n := g.cfg.Auth.DeprovisionSubject(id)
	if !g.Required(w, r, r.Context(), "scim", "scim.deprovision", id, "sessions="+strconv.Itoa(n)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AdminDecision decides a global admin action for the request's session; local mode (no Auth) is always allowed.
func (g *Guard) AdminDecision(r *http.Request, action rbac.Action, target string) (actor string, status int) {
	if g.cfg.Auth == nil {
		return "local", 0
	}
	sess, ok := g.cfg.Sessions.LiveSession(r)
	switch {
	case !ok:
		return "", http.StatusUnauthorized
	case g.cfg.Policy == nil || !sess.Linked():
		return "", http.StatusNotFound
	}
	if !g.tokenAllows(r, sess, "", action) {
		return "", http.StatusNotFound
	}
	user := g.UserOf(sess)
	d := g.SystemDecision(user, action)
	g.AuditDecision(r.Context(), user, action, target, d)
	if !d.Allow {
		return "", http.StatusNotFound
	}
	return auth.ActorOf(user), 0
}

// SystemDecision decides a global action (bindings, revoke, settings, metrics): only an allow on the system scope counts, never an allow on one organization.
func (g *Guard) SystemDecision(u auth.User, action rbac.Action) rbac.Decision {
	return g.cfg.Policy.Decide(SubjectOf(u), rbac.Resource{Owner: rbac.SystemTenant, Complete: true}, action)
}

// SessionActor runs AdminDecision and writes the problem response on denial.
func (g *Guard) SessionActor(w http.ResponseWriter, r *http.Request, action rbac.Action, target string) (string, bool) {
	actor, status := g.AdminDecision(r, action, target)
	switch status {
	case 0:
		return actor, true
	case http.StatusUnauthorized:
		httpx.WriteProblem(w, r, status, "login required")
	default:
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	}
	return "", false
}
