package guard

import (
	"context"
	"net/http"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const actionTokenDenied = "token.denied"

func (g *Guard) tokenDenied(r *http.Request, actor, target, detail string) {
	g.Denied(r, actor, actionTokenDenied, target, detail)
}

func (g *Guard) authenticateToken(r *http.Request, secret string) (auth.TokenIdentity, bool) {
	id, err := g.cfg.Tokens.Authenticate(r.Context(), secret)
	if err != nil {
		reason := "invalid"
		if d, ok := err.(*auth.TokenDenied); ok {
			reason = d.Reason
		}
		g.tokenDenied(r, "anonymous", "", "reason="+reason)
		return auth.TokenIdentity{}, false
	}
	return id, true
}

// TokenAuth verifies an API token bearer on session endpoints and puts the identity in the request context.
// A token that is unknown, revoked, expired or out of scope for the request is refused with 401 or 403 and audited.
func (g *Guard) TokenAuth(next http.Handler) http.Handler {
	if g.cfg.Tokens == nil || g.cfg.Auth == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret := httpx.Bearer(r)
		if !strings.HasPrefix(secret, model.TokenPrefix) || hasSessionCookie(r) || tokenAuthPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		id, ok := g.authenticateToken(r, secret)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="mitoshi"`)
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "invalid token")
			return
		}
		if !id.AllowsRequest(r.Method, r.URL.Path) {
			g.tokenDenied(r, tokenActor(id), r.URL.Path, "reason=scope")
			httpx.WriteProblem(w, r, http.StatusForbidden, "token scope does not allow this request")
			return
		}
		ctx := auth.WithTokenIdentity(r.Context(), id)
		ctx = context.WithValue(ctx, httpx.ViaKey{}, id.Via())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func hasSessionCookie(r *http.Request) bool {
	_, err := r.Cookie(auth.SessionCookie)
	return err == nil
}

func tokenActor(id auth.TokenIdentity) string {
	if id.OwnerKind == model.OwnerService {
		return auth.ServiceActor(id.Owner)
	}
	return id.Owner
}

// IngestAuthorize accepts the shared ingest token, which has no limits, or an API token with the ingest scope, whose identity it returns.
func (g *Guard) IngestAuthorize(r *http.Request) (auth.TokenIdentity, bool) {
	if g.sharedIngestOK(r) {
		return auth.TokenIdentity{}, true
	}
	secret := httpx.Bearer(r)
	if g.cfg.Tokens == nil || !strings.HasPrefix(secret, model.TokenPrefix) {
		return auth.TokenIdentity{}, false
	}
	id, ok := g.authenticateToken(r, secret)
	if !ok {
		return auth.TokenIdentity{}, false
	}
	if !id.HasScope(model.ScopeIngest) {
		g.tokenDenied(r, tokenActor(id), "", "reason=scope")
		return auth.TokenIdentity{}, false
	}
	return id, true
}

// IngestRepoAllowed reports whether an ingest identity may write repo, and audits the refusal.
func (g *Guard) IngestRepoAllowed(r *http.Request, id auth.TokenIdentity, repo string) bool {
	if id.AllowsRepo(repo) {
		return true
	}
	g.tokenDenied(r, tokenActor(id), repo, "reason=repo_not_allowed")
	return false
}

func (g *Guard) tokenAllows(r *http.Request, sess *auth.Session, repo string, action rbac.Action) bool {
	id := sess.APIToken()
	if id == nil {
		return true
	}
	if !id.AllowsAction(action) {
		g.tokenDenied(r, tokenActor(*id), repo, "reason=scope action="+string(action))
		return false
	}
	if repo != "" && !id.AllowsRepo(repo) {
		g.tokenDenied(r, tokenActor(*id), repo, "reason=repo_not_allowed")
		return false
	}
	return true
}

func (g *Guard) tokenAllowsAll(r *http.Request, sess *auth.Session, repo string, actions []rbac.Action) bool {
	if len(actions) == 0 {
		actions = []rbac.Action{rbac.ActionReadRuns}
	}
	for _, a := range actions {
		if !g.tokenAllows(r, sess, repo, a) {
			return false
		}
	}
	return true
}
