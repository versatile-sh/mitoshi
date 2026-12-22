package guard

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/reach"
)

// BindReach gives each request an empty reach, so the store and the GitHub App answer for a repository only after a check of this guard allowed it.
// A refused call is a defect of the handler that made it: it is logged and counted.
func (g *Guard) BindReach(next http.Handler) http.Handler {
	if g.cfg.Auth == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, held := reach.Bind(r.Context())
		r = r.WithContext(ctx)
		defer func() {
			if n := held.Refused(); n > 0 {
				g.cfg.Metrics.OutOfReach.Add(uint64(n))
				g.cfg.Log.Error("a route asked for a repository or a tenant that no check had allowed; it got nothing", "route", r.Pattern, "calls", n)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
