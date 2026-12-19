package guard

import (
	"context"
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// WithRequestMeta stores the request id and client address in the request context.
func (g *Guard) WithRequestMeta(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := httpx.ReqMeta{ID: w.Header().Get(httpx.RequestIDHeader), IP: httpx.ClientIP(r, g.cfg.TrustedProxies)}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), httpx.ReqMetaKey{}, m)))
	})
}
