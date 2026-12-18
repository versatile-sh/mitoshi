package server

import (
	"context"
	"net/http"
	"time"
)

const readyTimeout = time.Second

type pinger interface {
	Ping(ctx context.Context) error
}

// handleReady answers 200 when the store is reachable within one second and 503 otherwise.
func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	p, ok := s.deps.Store.(pinger)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()
	if err := p.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
