package server

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
)

type reqKey struct {
	route string
	code  int
}

type metrics struct {
	mu           sync.Mutex
	reqs         map[reqKey]uint64
	hooks        map[string]uint64
	streams      atomic.Int64
	samples      atomic.Uint64
	auditDropped atomic.Uint64
	auditFailed  atomic.Uint64
}

func newMetrics() *metrics {
	return &metrics{reqs: map[reqKey]uint64{}, hooks: map[string]uint64{}}
}

func (m *metrics) request(route string, code int) {
	m.mu.Lock()
	m.reqs[reqKey{route, code}]++
	m.mu.Unlock()
}

func (m *metrics) webhook(result string) {
	m.mu.Lock()
	m.hooks[result]++
	m.mu.Unlock()
}

func (m *metrics) write(w io.Writer, rate int) {
	bw := &bytes.Buffer{}
	defer func() { _, _ = w.Write(bw.Bytes()) }()
	m.mu.Lock()
	keys := make([]reqKey, 0, len(m.reqs))
	for k := range m.reqs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].route != keys[j].route {
			return keys[i].route < keys[j].route
		}
		return keys[i].code < keys[j].code
	})
	fmt.Fprintln(bw, "# HELP mitoshi_http_requests_total HTTP requests by route and status code.")
	fmt.Fprintln(bw, "# TYPE mitoshi_http_requests_total counter")
	for _, k := range keys {
		fmt.Fprintf(bw, "mitoshi_http_requests_total{route=%q,code=\"%d\"} %d\n", k.route, k.code, m.reqs[k])
	}
	results := make([]string, 0, len(m.hooks))
	for k := range m.hooks {
		results = append(results, k)
	}
	sort.Strings(results)
	fmt.Fprintln(bw, "# HELP mitoshi_webhook_deliveries_total Webhook deliveries by result.")
	fmt.Fprintln(bw, "# TYPE mitoshi_webhook_deliveries_total counter")
	for _, k := range results {
		fmt.Fprintf(bw, "mitoshi_webhook_deliveries_total{result=%q} %d\n", k, m.hooks[k])
	}
	m.mu.Unlock()
	fmt.Fprintln(bw, "# HELP mitoshi_sse_clients Open SSE streams.")
	fmt.Fprintln(bw, "# TYPE mitoshi_sse_clients gauge")
	fmt.Fprintf(bw, "mitoshi_sse_clients %d\n", m.streams.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_ingest_samples_total Samples accepted by ingest.")
	fmt.Fprintln(bw, "# TYPE mitoshi_ingest_samples_total counter")
	fmt.Fprintf(bw, "mitoshi_ingest_samples_total %d\n", m.samples.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_audit_denials_dropped_total Denial audit events dropped by the rate limit.")
	fmt.Fprintln(bw, "# TYPE mitoshi_audit_denials_dropped_total counter")
	fmt.Fprintf(bw, "mitoshi_audit_denials_dropped_total %d\n", m.auditDropped.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_audit_write_failures_total Admin and policy changes refused because the audit write failed.")
	fmt.Fprintln(bw, "# TYPE mitoshi_audit_write_failures_total counter")
	fmt.Fprintf(bw, "mitoshi_audit_write_failures_total %d\n", m.auditFailed.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_github_rate_remaining Last seen GitHub API rate limit remaining, -1 when unknown.")
	fmt.Fprintln(bw, "# TYPE mitoshi_github_rate_remaining gauge")
	fmt.Fprintf(bw, "mitoshi_github_rate_remaining %d\n", rate)
}

type recorder struct {
	http.ResponseWriter
	code int
}

func (r *recorder) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(p []byte) (int, error) {
	if r.code == 0 {
		r.code = http.StatusOK
	}
	return r.ResponseWriter.Write(p)
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := s.now()
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.code == 0 {
			rec.code = http.StatusOK
		}
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		s.metrics.request(route, rec.code)
		s.log.Info("request", "route", route, "status", strconv.Itoa(rec.code), "ms", s.now().Sub(start).Milliseconds())
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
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
		writeProblem(w, r, http.StatusUnauthorized, "token or admin session required")
		return
	}
	rate := -1
	if s.deps.RateRemaining != nil {
		rate = s.deps.RateRemaining()
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	s.metrics.write(w, rate)
	s.deps.Platform.writeMetrics(w)
	s.deps.Export.WritePrometheus(w)
	if s.deps.PlatformMetrics != nil {
		s.deps.PlatformMetrics(w)
	}
}
