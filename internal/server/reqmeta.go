package server

import (
	"context"
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func (s *Server) withRequestMeta(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := httpx.ReqMeta{ID: w.Header().Get(httpx.RequestIDHeader), IP: httpx.ClientIP(r, s.opt.TrustedProxies)}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), httpx.ReqMetaKey{}, m)))
	})
}
