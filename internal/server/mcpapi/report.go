package mcpapi

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// Report accepts a stdio client session report authenticated by the ingest token.
func (s *Handlers) Report(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.Allow(httpx.ClientIP(r, s.opt.TrustedProxies)) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	if !s.G.IngestTokenOK(r) {
		s.G.Denied(r, "anonymous", "mcp.report.denied", "", "reason=invalid_token")
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "invalid token")
		return
	}
	var sess mcp.Session
	if !httpx.DecodeJSON(w, r, maxMCPBody, false, &sess, "invalid session") {
		return
	}
	if !s.clients.Put(sess) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "session rejected")
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}
