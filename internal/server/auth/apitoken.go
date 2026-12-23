package auth

import (
	"context"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// ServiceProvider is the session provider of a service account, whose actor is ServiceActor.
const ServiceProvider = "service-account"

// ServiceActor is the audit actor of a service account; the colon keeps it apart from any GitHub login.
func ServiceActor(name string) string { return "sa:" + name }

// TokenIdentity is what a verified API token acts as: its owner, scopes and repository limits, plus the role grants of a service account.
type TokenIdentity struct {
	ID        string
	Name      string
	OwnerKind string
	Owner     string
	Scopes    []string
	Repos     []string
	Grants    []rbac.Grant
	Secret    string
}

// HasScope reports whether the token carries scope.
func (t TokenIdentity) HasScope(scope string) bool { return slices.Contains(t.Scopes, scope) }

// Via is the audit label that marks a request made with this token.
func (t TokenIdentity) Via() string { return "via=token token=" + t.ID }

// AllowsAction reports whether the scopes reach action: read covers reading, exporting and AI use, admin covers everything except acting on GitHub, ingest covers no session action.
func (t TokenIdentity) AllowsAction(a rbac.Action) bool {
	switch a {
	case rbac.ActionActGitHub:
		return false
	case rbac.ActionReadRuns, rbac.ActionReadSamples, rbac.ActionReadAnalysis, rbac.ActionExport, rbac.ActionUseAI:
		return t.HasScope(model.ScopeRead) || t.HasScope(model.ScopeAdmin)
	}
	return t.HasScope(model.ScopeAdmin)
}

// AllowsRepo reports whether repo is inside the token's repository limits; no limits allow every repository.
func (t TokenIdentity) AllowsRepo(repo string) bool {
	if len(t.Repos) == 0 {
		return true
	}
	repo = strings.ToLower(repo)
	for _, g := range t.Repos {
		if ok, err := path.Match(g, repo); err == nil && ok {
			return true
		}
	}
	return false
}

// AllowsRequest reports whether the scopes reach the method and path before any handler runs.
// Token and service account management is never reachable with a token, so a leaked token cannot mint another; read never writes and never enters /api/admin/.
func (t TokenIdentity) AllowsRequest(method, p string) bool {
	switch {
	case tokenManagement(p):
		return false
	case t.HasScope(model.ScopeAdmin):
		return true
	case p == "/metrics" && (t.HasScope(model.ScopeMetrics) || t.HasScope(model.ScopeIngest)):
		return true
	case t.HasScope(model.ScopeRead):
		return !strings.HasPrefix(p, "/api/admin/") && (method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions)
	}
	return false
}

func tokenManagement(p string) bool {
	return p == "/api/tokens" || strings.HasPrefix(p, "/api/tokens/") ||
		p == "/api/admin/tokens" || strings.HasPrefix(p, "/api/admin/tokens/") ||
		p == "/api/admin/service-accounts" || strings.HasPrefix(p, "/api/admin/service-accounts/")
}

// TokenDenied is the error of a token that could not be verified; Reason is a short stable word for the audit trail.
// TokenID, OwnerKind and Owner are set when the token row was found, so the audit trail can name it.
type TokenDenied struct {
	Reason    string
	TokenID   string
	OwnerKind string
	Owner     string
}

// Error reports the denial reason.
func (e *TokenDenied) Error() string { return "api token denied: " + e.Reason }

// TokenAuthority verifies an API token secret and returns the identity it acts as.
type TokenAuthority interface {
	Authenticate(ctx context.Context, secret string) (TokenIdentity, error)
}

type tokenCtxKey struct{}

// WithTokenIdentity stores the verified token identity in ctx for LiveSession.
func WithTokenIdentity(ctx context.Context, id TokenIdentity) context.Context {
	return context.WithValue(ctx, tokenCtxKey{}, id)
}

// TokenIdentityFrom returns the identity stored by WithTokenIdentity.
func TokenIdentityFrom(ctx context.Context) (TokenIdentity, bool) {
	id, ok := ctx.Value(tokenCtxKey{}).(TokenIdentity)
	return id, ok
}

// APIToken is the token the session acts through, or nil for a person signed in with a cookie or a device session.
func (s *Session) APIToken() *TokenIdentity { return s.api }

// IssueTokenSession stores a copy of from, keyed by secret, that lives until exp and is refreshed like any session.
// The copy carries the owner's own GitHub token and grants, so a user token never outlives the owner's access; a sign-out at the provider does not end it.
func (a *Auth) IssueTokenSession(ctx context.Context, from *Session, secret string, exp time.Time) error {
	s := *from
	s.sid, s.exp, s.cap, s.api = secret, exp, time.Time{}, nil
	s.idpSID, s.hint, s.authAt, s.attached = "", "", time.Time{}, false
	_, _, err := a.persist(ctx, &s)
	return err
}

// DropTokenSession removes the session stored for a token secret.
func (a *Auth) DropTokenSession(ctx context.Context, secret string) {
	a.Init()
	_, _, _ = a.State.Sessions.Delete(ctx, secret)
}

func (h *Handlers) tokenSession(ctx context.Context, id TokenIdentity) (*Session, bool) {
	var sess *Session
	if id.OwnerKind == model.OwnerService {
		now := h.Auth.now()
		sess = &Session{login: ServiceActor(id.Owner), linked: true, provider: ServiceProvider, grants: id.Grants, since: now, seen: now, exp: now.Add(time.Minute)}
	} else {
		live, ok := h.liveBySID(ctx, id.Secret)
		if !ok {
			return nil, false
		}
		sess = live
	}
	sess.api = &id
	return sess, true
}

// TokenOwnerLive reports whether the signed-in person who owns a user token still holds a live session.
func (h *Handlers) TokenOwnerLive(ctx context.Context, id TokenIdentity) bool {
	_, ok := h.tokenSession(ctx, id)
	return ok
}

func (h *Handlers) liveBySID(ctx context.Context, sid string) (*Session, bool) {
	a := h.Auth
	a.Init()
	sctx, cancel := a.stateCtx(ctx)
	s, ok := a.load(sctx, sid)
	cancel()
	if !ok || !a.refreshDue(s) {
		return s, ok
	}
	if ahead.Miss(ctx) {
		return nil, false
	}
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	sctx, cancel = a.stateCtx(ctx)
	s, ok = a.load(sctx, sid)
	cancel()
	if !ok || !a.refreshDue(s) {
		return s, ok
	}
	cur, alive, reason := a.refresh(ctx, sid, false)
	if !alive {
		h.Audit.Audit(ctx, ActorOf(s.User()), "session.revoked", "", reason)
		return nil, false
	}
	return cur, true
}
