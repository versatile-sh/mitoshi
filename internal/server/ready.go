package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	readyTimeout = time.Second
	readyFor     = time.Second
)

type pinger interface {
	Ping(ctx context.Context) error
}

// handleReady answers 200 when the store is reachable within one second and 503 otherwise or while the server drains.
// All the probes of one second share one question to the store.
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
	if err := s.readiness.ask(r.Context(), p); err != nil {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

type readiness struct {
	mu  sync.Mutex
	at  time.Time
	err error
}

func (d *readiness) ask(ctx context.Context, p pinger) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if time.Since(d.at) < readyFor {
		return d.err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readyTimeout)
	defer cancel()
	d.err = p.Ping(ctx)
	d.at = time.Now()
	return d.err
}

// Drain makes /readyz answer 503 so a load balancer stops routing here before the listener closes.
func (s *Server) Drain() { s.draining.Store(true) }
