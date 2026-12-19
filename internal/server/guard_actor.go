package server

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
)

func (s *Server) rolesOf(sess *session) []string {
	roles := RoleSummary(sess.Grants())
	if s.opt.Policy != nil {
		for _, r := range s.opt.Policy.RolesOf(sess.Groups()) {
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

var errAuditFailed = errors.New("audit write failed")

func (s *Server) auditTenants() []string {
	seen := map[string]bool{systemTenant: true}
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

type actorCtxKey struct{}

func withActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

func actorFrom(ctx context.Context) string {
	if a, ok := ctx.Value(actorCtxKey{}).(string); ok && a != "" {
		return a
	}
	return "system"
}
