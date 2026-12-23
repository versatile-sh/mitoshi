package guard

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// ReadSource is what a route asks for, after read_runs, when it returns source text or a discussion of the repository.
// No policy names it: it holds when read_runs does and the person's own GitHub account reads the repository.
const ReadSource rbac.Action = "read_source"

const viaApp = "github-app"

// ActionAuthorizer decides one action on one repository and explains the decision.
type ActionAuthorizer interface {
	Authorize(ctx context.Context, user auth.User, repo string, action rbac.Action) (rbac.Decision, error)
}

// PolicyAuthorizer allows an action only when GitHub lets the user's own token read the repository and the policy allows it.
// A repository that a binding opens without a GitHub account is the one exception: the binding and the read of the GitHub App take the place of the token.
type PolicyAuthorizer struct {
	Auth   *auth.Auth
	Policy *rbac.Policy
}

// SubjectOf maps a signed-in user to the policy subject.
func SubjectOf(u auth.User) rbac.Subject {
	return rbac.Subject{Login: u.Login, Email: u.Email, Groups: u.Groups, Claims: u.Claims, Grants: u.Grants, WithoutGitHub: u.WithoutGitHub}
}

// Authorize applies the live GitHub permission first, then the policy; both must allow.
// A service account has no GitHub identity, so only the policy and its role binding decide.
func (p *PolicyAuthorizer) Authorize(ctx context.Context, u auth.User, repo string, action rbac.Action) (rbac.Decision, error) {
	owner, name, _ := strings.Cut(repo, "/")
	if u.Service {
		return p.Policy.Decide(SubjectOf(u), rbac.Resource{Owner: strings.ToLower(owner), Name: name}, inPolicy(action)), nil
	}
	if meta, ok := p.Auth.RepoInfo(ctx, u, repo); ok {
		return p.Policy.Decide(SubjectOf(u), rbac.Resource(meta), inPolicy(action)), nil
	}
	if by := rbac.OpenedBy(u.Grants, owner, name); by != "" {
		return p.withoutGitHub(ctx, u, repo, action, by), nil
	}
	if u.WithoutGitHub {
		return rbac.Decision{Rule: rbac.RuleWithoutGitHub, Reason: "no binding opens this repository without a GitHub account"}, nil
	}
	return rbac.Decision{Rule: "github-permission", Reason: "repository not readable with the user token"}, nil
}

func (p *PolicyAuthorizer) withoutGitHub(ctx context.Context, u auth.User, repo string, action rbac.Action, by string) rbac.Decision {
	meta, ok := p.Auth.AppRepoInfo(ctx, repo)
	if !ok {
		return rbac.Decision{Rule: "github-permission", Reason: "repository not readable with the GitHub App", Via: viaApp}
	}
	s := SubjectOf(u)
	s.WithoutGitHub = true
	d := p.Policy.Decide(s, rbac.Resource(meta), action)
	d.Reason, d.Via = d.Reason+", opened by "+by, viaApp
	return d
}

func inPolicy(a rbac.Action) rbac.Action {
	if a == ReadSource {
		return rbac.ActionReadRuns
	}
	return a
}

// CanRead reports whether the user may read the runs of repo.
func (p *PolicyAuthorizer) CanRead(ctx context.Context, u auth.User, repo string) (bool, error) {
	d, err := p.Authorize(ctx, u, repo, rbac.ActionReadRuns)
	return d.Allow, err
}

// AuditDecision records an authorization decision; denials are rate limited, and a read ahead that ended because something is not held is none.
func (g *Guard) AuditDecision(ctx context.Context, u auth.User, action rbac.Action, target string, d rbac.Decision) {
	verdict := "deny"
	switch {
	case d.Allow:
		verdict = "allow"
	case ahead.Missed(ctx):
		return
	case !g.cfg.DenyLimit.Allow(auth.ActorOf(u) + "\x00" + string(action)):
		g.cfg.Metrics.AuditDropped.Add(1)
		return
	}
	if d.Via != "" {
		verdict += " via=" + d.Via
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
	if !sess.Admitted() {
		return http.StatusForbidden, MsgLinkRequired
	}
	if !g.cfg.Repos.Allows(repo) {
		if audit {
			g.Denied(r, auth.ActorOf(g.UserOf(sess)), "authz.repo-not-allowed", repo, "")
		}
		return http.StatusNotFound, "not found"
	}
	return g.decide(r, sess, repo, actions, func(a rbac.Action, d rbac.Decision) {
		if audit {
			g.AuditDecision(r.Context(), g.UserOf(sess), a, repo, d)
		}
	})
}

func (g *Guard) decide(r *http.Request, sess *auth.Session, repo string, actions []rbac.Action, note func(rbac.Action, rbac.Decision)) (int, string) {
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
		reach.AddRepo(r.Context(), repo)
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
		note(a, d)
		if !d.Allow && a == ReadSource && sess.WithoutGitHub() {
			return http.StatusForbidden, MsgLinkRequired
		}
		if !d.Allow {
			return http.StatusNotFound, "not found"
		}
	}
	reach.AddRepo(r.Context(), repo)
	return 0, ""
}

// MsgLinkRequired is the problem detail for a session without a linked account.
const MsgLinkRequired = "account link required"

func oneOf(got string, want []string) bool {
	hit := 0
	for _, w := range want {
		hit |= subtle.ConstantTimeCompare([]byte(got), []byte(w))
	}
	return got != "" && hit == 1
}

// SCIMAuthorize rate limits the caller and checks the SCIM bearer token; on failure it has already answered and returns false.
func (g *Guard) SCIMAuthorize(w http.ResponseWriter, r *http.Request, problem func(http.ResponseWriter, *http.Request, int, string)) bool {
	if !g.cfg.Limiter.Allow(httpx.ClientIP(r, g.cfg.TrustedProxies)) {
		w.Header().Set("Retry-After", "1")
		problem(w, r, http.StatusTooManyRequests, "rate limited")
		return false
	}
	if !oneOf(httpx.Bearer(r), g.cfg.SCIMToken.Lines()) {
		g.Denied(r, "anonymous", "scim.denied", "", "reason=invalid_token")
		problem(w, r, http.StatusUnauthorized, "invalid token")
		return false
	}
	return true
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
	case g.cfg.Policy == nil || !sess.Admitted():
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

// RequestActor names the identity behind a request for the audit trail: "local" without auth, the session actor, or "anonymous".
func (g *Guard) RequestActor(r *http.Request) string {
	if g.cfg.Auth == nil {
		return "local"
	}
	if sess, ok := g.cfg.Sessions.LiveSession(r); ok {
		return auth.ActorOf(g.UserOf(sess))
	}
	return "anonymous"
}

// RepoGate decides action on one repository without writing a response: the actor on success, else an HTTP status and message.
// With auth on it needs a loaded policy, so no role-less deployment can act; audit controls whether the decision is recorded.
func (g *Guard) RepoGate(r *http.Request, repo string, action rbac.Action, audit bool) (actor string, status int, msg string) {
	if !httpx.ValidRepo(repo) {
		return "", http.StatusBadRequest, "repo must be owner/name"
	}
	if g.cfg.Auth == nil {
		if !g.cfg.Repos.Allows(repo) {
			return "", http.StatusNotFound, "not found"
		}
		return "local", 0, ""
	}
	az := g.cfg.Authz
	if az == nil {
		az = g.cfg.Auth
	}
	if _, ok := az.(ActionAuthorizer); !ok || g.cfg.Policy == nil {
		return "", http.StatusNotFound, "not found"
	}
	if code, msg := g.CheckWith(r, repo, audit, rbac.ActionReadRuns, action); code != 0 {
		return "", code, msg
	}
	return g.RequestActor(r), 0, ""
}

// RepoActor is RepoGate that records the decision and writes the problem response on denial.
func (g *Guard) RepoActor(w http.ResponseWriter, r *http.Request, repo string, action rbac.Action) (string, bool) {
	actor, status, msg := g.RepoGate(r, repo, action, true)
	if status != 0 {
		httpx.WriteProblem(w, r, status, msg)
		return "", false
	}
	return actor, true
}

// UserToken returns the GitHub login and OAuth user token of the request's session, both empty without a signed-in person.
func (g *Guard) UserToken(r *http.Request) (login, token string) {
	if g.cfg.Auth == nil {
		return "", ""
	}
	sess, ok := g.cfg.Sessions.LiveSession(r)
	if !ok || sess.APIToken() != nil {
		return "", ""
	}
	return sess.Login(), sess.Token()
}
