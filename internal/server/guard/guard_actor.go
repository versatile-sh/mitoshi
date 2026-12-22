package guard

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// RolesOf lists the roles of a session from its grants and the policy group roles; never nil.
func (g *Guard) RolesOf(sess *auth.Session) []string {
	if sess.WithoutGitHub() {
		return rbac.RoleSummary(rbac.OnlyWithoutGitHub(sess.Grants()))
	}
	roles := rbac.RoleSummary(sess.Grants())
	if g.cfg.Policy != nil {
		for _, r := range g.cfg.Policy.RolesOf(sess.Groups()) {
			if !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
	}
	if roles == nil {
		return []string{}
	}
	return roles
}

// ErrAuditFailed marks a change rolled back because its audit entry could not be written.
var ErrAuditFailed = errors.New("audit write failed")

// AuditTenants lists the system tenant and every configured repository owner, sorted.
func (g *Guard) AuditTenants() []string {
	seen := map[string]bool{rbac.SystemTenant: true}
	for _, p := range g.cfg.RepoPatterns {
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

type actorCtxKey struct{}

// WithActor stores the acting identity in ctx for store-level audit.
func WithActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

// ActorFrom returns the actor stored by WithActor, or "system".
func ActorFrom(ctx context.Context) string {
	if a, ok := ctx.Value(actorCtxKey{}).(string); ok && a != "" {
		return a
	}
	return "system"
}
