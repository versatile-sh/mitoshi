package scim

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const markEvery = 5 * time.Second

// Grants turns SCIM group membership into role grants for a verified sign-in; it implements auth.GrantSource.
type Grants struct {
	dir      state.Directory
	roles    []rbac.GroupRole
	provider string
	notify   state.Notifier

	mu   sync.Mutex
	gen  uint64
	read time.Time
}

// NewGrants maps the groups in dir to roles for the sign-ins of provider, or of every provider when it is empty; with no roles it grants nothing.
// With a notifier, a change made by one replica is seen by the others at once.
func NewGrants(dir state.Directory, roles []rbac.GroupRole, provider string, notify state.Notifier) *Grants {
	g := &Grants{dir: dir, roles: roles, provider: provider, notify: notify}
	if notify != nil {
		notify.Subscribe(state.TopicDirectory, func(string) { g.forget() })
	}
	return g
}

func (g *Grants) forget() {
	g.mu.Lock()
	g.read = time.Time{}
	g.mu.Unlock()
}

// Bump makes the next request of every session, on every replica, resolve its grants again when the directory changed.
func (g *Grants) Bump() {
	g.forget()
	if g.notify != nil {
		g.notify.Publish(state.TopicDirectory, state.AllIDs)
	}
}

// Gen changes with every directory write, and is the same number on every replica; a directory that cannot be read keeps the last one.
func (g *Grants) Gen() uint64 {
	g.mu.Lock()
	gen, due := g.gen, time.Since(g.read) >= markEvery
	if due {
		g.read = time.Now()
	}
	g.mu.Unlock()
	if !due {
		return gen
	}
	ctx, cancel := context.WithTimeout(context.Background(), core.StateTimeout)
	defer cancel()
	mark, err := g.dir.Mark(ctx)
	if err != nil {
		return gen
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.gen = mark
	return mark
}

// GrantsFor returns the grants of every active SCIM user whose user name or email is the principal's verified email.
func (g *Grants) GrantsFor(ctx context.Context, p rbac.Principal) ([]rbac.Grant, error) {
	if len(g.roles) == 0 || !p.EmailVerified || strings.TrimSpace(p.Email) == "" || (g.provider != "" && p.Provider != g.provider) {
		return nil, nil
	}
	names, err := g.dir.GroupNamesOf(ctx, []string{p.Email})
	if err != nil {
		return nil, err
	}
	return rbac.GroupGrants(g.roles, names), nil
}
