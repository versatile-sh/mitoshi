package guard

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	readableWorkers = 4
	auditedEach     = 20
)

// Readable returns those of repos whose runs the caller may read, in their order. With audit each refusal is recorded on its own, and so is what was allowed for up to 20 repositories;
// for more of them one entry for each organization says which page read how many, so that opening a page is never a thousand entries.
func (g *Guard) Readable(r *http.Request, repos []string, audit bool) []string {
	sess, ok := g.cfg.Sessions.LiveSession(r)
	if !ok || !sess.Admitted() {
		return nil
	}
	allowed := make([]bool, len(repos))
	decided := make([]rbac.Decision, len(repos))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(readableWorkers, len(repos)) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(repos); i = int(next.Add(1)) - 1 {
				if !httpx.ValidRepo(repos[i]) || !g.cfg.Repos.Allows(repos[i]) {
					continue
				}
				code, _ := g.decide(r, sess, repos[i], []rbac.Action{rbac.ActionReadRuns}, func(_ rbac.Action, d rbac.Decision) { decided[i] = d })
				allowed[i] = code == 0
			}
		})
	}
	wg.Wait()
	if audit {
		g.auditMany(r, g.UserOf(sess), repos, decided)
	}
	out := make([]string, 0, len(repos))
	for i, repo := range repos {
		if allowed[i] {
			out = append(out, repo)
		}
	}
	return out
}

func (g *Guard) auditMany(r *http.Request, u auth.User, repos []string, decided []rbac.Decision) {
	type alike struct {
		owner string
		d     rbac.Decision
	}
	count := 0
	for _, d := range decided {
		if d.Allow {
			count++
		}
	}
	together := map[alike]int{}
	var order []alike
	for i, d := range decided {
		switch {
		case d == rbac.Decision{}:
		case !d.Allow || count <= auditedEach:
			g.AuditDecision(r.Context(), u, rbac.ActionReadRuns, repos[i], d)
		default:
			owner, _, _ := strings.Cut(strings.ToLower(repos[i]), "/")
			k := alike{owner, d}
			if together[k]++; together[k] == 1 {
				order = append(order, k)
			}
		}
	}
	for _, k := range order {
		n := together[k]
		k.d.Reason += " repos=" + strconv.Itoa(n) + " page=" + strings.TrimPrefix(r.URL.Path, "/api/")
		g.AuditDecision(store.WithTenant(r.Context(), k.owner), u, rbac.ActionReadRuns, k.owner+"/*", k.d)
	}
}
