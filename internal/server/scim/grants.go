package scim

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// Grants turns SCIM group membership into role grants for a verified sign-in; it implements auth.GrantSource.
type Grants struct {
	dir   state.Directory
	roles []rbac.GroupRole
	gen   atomic.Uint64
}

// NewGrants maps the groups in dir to roles; with no roles it grants nothing.
func NewGrants(dir state.Directory, roles []rbac.GroupRole) *Grants {
	g := &Grants{dir: dir, roles: roles}
	g.gen.Store(1)
	return g
}

// Bump invalidates every session's resolved grants so the next request resolves them again.
func (g *Grants) Bump() { g.gen.Add(1) }

// Gen changes whenever a directory write may have changed someone's grants.
func (g *Grants) Gen() uint64 { return g.gen.Load() }

// GrantsFor returns the grants of every active SCIM user whose user name or email is the principal's verified email.
func (g *Grants) GrantsFor(ctx context.Context, p rbac.Principal) ([]rbac.Grant, error) {
	if len(g.roles) == 0 || !p.EmailVerified || strings.TrimSpace(p.Email) == "" {
		return nil, nil
	}
	names, err := g.dir.GroupNamesOf(ctx, []string{p.Email})
	if err != nil {
		return nil, err
	}
	return rbac.GroupGrants(g.roles, names), nil
}
