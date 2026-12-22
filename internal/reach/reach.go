// Package reach holds what one request may touch: it starts empty, and only the checks that allowed the request add to it.
package reach

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
)

// ErrOutside reports a repository or a tenant that no check of the request had allowed.
var ErrOutside = errors.New("reach: no check of this request allowed this repository or tenant")

type key struct{}

// Reach is what one request may touch; it only grows, and it is safe for concurrent use.
type Reach struct {
	mu      sync.RWMutex
	repos   map[string]bool
	owners  map[string]bool
	tenants map[string]bool
	all     bool
	refused atomic.Int64
}

// Bind gives ctx an empty reach: every repository and every tenant is refused until a check adds it.
// A context without a reach belongs to the work of the server itself and is refused nothing.
func Bind(ctx context.Context) (context.Context, *Reach) {
	r := &Reach{repos: map[string]bool{}, owners: map[string]bool{}, tenants: map[string]bool{}}
	return context.WithValue(ctx, key{}, r), r
}

// Refused counts the calls this reach stopped; a handler that checks before it reads leaves it at zero.
func (r *Reach) Refused() int64 { return r.refused.Load() }

func of(ctx context.Context) *Reach {
	r, _ := ctx.Value(key{}).(*Reach)
	return r
}

func fold(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (r *Reach) add(fn func()) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	fn()
}

// AddRepo lets ctx touch one repository.
func AddRepo(ctx context.Context, repo string) {
	r := of(ctx)
	r.add(func() {
		repo = fold(repo)
		owner, _, _ := strings.Cut(repo, "/")
		r.repos[repo], r.owners[owner] = true, true
	})
}

// AddTenant lets ctx touch the rows that belong to a tenant as a whole, such as its audit chain, and none of its repositories.
func AddTenant(ctx context.Context, tenant string) {
	r := of(ctx)
	r.add(func() { r.tenants[fold(tenant)] = true })
}

// AddAll lets ctx touch everything, for a route that works across tenants after a check on the whole server.
func AddAll(ctx context.Context) {
	r := of(ctx)
	r.add(func() { r.all = true })
}

func (r *Reach) ask(ok func() bool) error {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.all || ok() {
		return nil
	}
	r.refused.Add(1)
	return ErrOutside
}

// Repo returns ErrOutside when no check allowed ctx to touch repo.
func Repo(ctx context.Context, repo string) error {
	r := of(ctx)
	return r.ask(func() bool { return r.repos[fold(repo)] })
}

// Tenant returns ErrOutside when no check allowed ctx to touch the rows of tenant as a whole.
func Tenant(ctx context.Context, tenant string) error {
	r := of(ctx)
	return r.ask(func() bool { return r.tenants[fold(tenant)] })
}

// Part returns ErrOutside when ctx may touch neither tenant nor any repository of it.
func Part(ctx context.Context, tenant string) error {
	r := of(ctx)
	return r.ask(func() bool { return r.tenants[fold(tenant)] || r.owners[fold(tenant)] })
}

// All returns ErrOutside when ctx is bound to less than everything.
func All(ctx context.Context) error {
	r := of(ctx)
	return r.ask(func() bool { return false })
}
