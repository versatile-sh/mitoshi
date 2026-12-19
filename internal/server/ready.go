package server

import (
	"context"
	"net/http"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const readyTimeout = time.Second

type pinger interface {
	Ping(ctx context.Context) error
}

// handleReady answers 200 when the store is reachable within one second and 503 otherwise or while the server drains.
func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	if s.draining.Load() {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "draining"})
		return
	}
	p, ok := s.deps.Store.(pinger)
	if !ok {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()
	if err := p.Ping(ctx); err != nil {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// Drain makes /readyz answer 503 so a load balancer stops routing here before the listener closes.
func (s *Server) Drain() { s.draining.Store(true) }
