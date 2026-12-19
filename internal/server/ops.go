package server

import (
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
)

func (s *Server) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := s.now()
		rec := &obs.Recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.Code == 0 {
			rec.Code = http.StatusOK
		}
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		s.metrics.Request(route, rec.Code)
		s.log.Info("request", "route", route, "status", strconv.Itoa(rec.Code), "ms", s.now().Sub(start).Milliseconds())
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) metricsAllowed(r *http.Request) bool {
	if s.opt.Auth == nil || s.ingestTokenOK(r) {
		return true
	}
	_, status := s.adminDecision(r, ActionAdminSettings, "metrics")
	return status == 0
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.metricsAllowed(r) {
		s.auditDenied(r, "anonymous", "authz.metrics", "metrics", "")
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "token or admin session required")
		return
	}
	rate := -1
	if s.deps.RateRemaining != nil {
		rate = s.deps.RateRemaining()
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	s.metrics.Write(w, rate)
	s.deps.Platform.writeMetrics(w)
	s.deps.Export.WritePrometheus(w)
	if s.deps.PlatformMetrics != nil {
		s.deps.PlatformMetrics(w)
	}
}
