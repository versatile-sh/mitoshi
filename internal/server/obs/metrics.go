package obs

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
)

// WebhookCounts returns a copy of the webhook delivery counts keyed by result.
func (m *Metrics) WebhookCounts() map[string]uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]uint64, len(m.hooks))
	for k, v := range m.hooks {
		out[k] = v
	}
	return out
}

type reqKey struct {
	route string
	code  int
}

// Metrics holds the counters and gauges exposed in Prometheus text format.
type Metrics struct {
	mu           sync.Mutex
	reqs         map[reqKey]uint64
	hooks        map[string]uint64
	refused      map[string]uint64
	Streams      atomic.Int64
	Samples      atomic.Uint64
	AuditDropped atomic.Uint64
	AuditFailed  atomic.Uint64
	OutOfReach   atomic.Uint64
}

// NewMetrics returns a Metrics with no samples recorded.
func NewMetrics() *Metrics {
	return &Metrics{reqs: map[reqKey]uint64{}, hooks: map[string]uint64{}, refused: map[string]uint64{}}
}

// Request counts one HTTP request by route and status code.
func (m *Metrics) Request(route string, code int) {
	m.mu.Lock()
	m.reqs[reqKey{route, code}]++
	m.mu.Unlock()
}

// Webhook counts one webhook delivery by result.
func (m *Metrics) Webhook(result string) {
	m.mu.Lock()
	m.hooks[result]++
	m.mu.Unlock()
}

// Refused counts one request that the limits of the server refused, by reason.
func (m *Metrics) Refused(reason string) {
	m.mu.Lock()
	m.refused[reason]++
	m.mu.Unlock()
}

// Write writes every metric to w, with rate as the last seen GitHub rate remaining (-1 when unknown).
func (m *Metrics) Write(w io.Writer, rate int) {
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
	fmt.Fprintln(bw, "# HELP mitoshi_requests_refused_total Requests refused by the limits of the server, by reason.")
	fmt.Fprintln(bw, "# TYPE mitoshi_requests_refused_total counter")
	for _, k := range slices.Sorted(maps.Keys(m.refused)) {
		fmt.Fprintf(bw, "mitoshi_requests_refused_total{reason=%q} %d\n", k, m.refused[k])
	}
	m.mu.Unlock()
	fmt.Fprintln(bw, "# HELP mitoshi_sse_clients Open SSE streams.")
	fmt.Fprintln(bw, "# TYPE mitoshi_sse_clients gauge")
	fmt.Fprintf(bw, "mitoshi_sse_clients %d\n", m.Streams.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_ingest_samples_total Samples accepted by ingest.")
	fmt.Fprintln(bw, "# TYPE mitoshi_ingest_samples_total counter")
	fmt.Fprintf(bw, "mitoshi_ingest_samples_total %d\n", m.Samples.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_audit_denials_dropped_total Denial audit events dropped by the rate limit.")
	fmt.Fprintln(bw, "# TYPE mitoshi_audit_denials_dropped_total counter")
	fmt.Fprintf(bw, "mitoshi_audit_denials_dropped_total %d\n", m.AuditDropped.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_audit_write_failures_total Admin and policy changes refused because the audit write failed.")
	fmt.Fprintln(bw, "# TYPE mitoshi_audit_write_failures_total counter")
	fmt.Fprintf(bw, "mitoshi_audit_write_failures_total %d\n", m.AuditFailed.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_out_of_reach_total Reads and writes of a request that were stopped because no check had allowed the repository or tenant; anything above 0 is a defect.")
	fmt.Fprintln(bw, "# TYPE mitoshi_out_of_reach_total counter")
	fmt.Fprintf(bw, "mitoshi_out_of_reach_total %d\n", m.OutOfReach.Load())
	fmt.Fprintln(bw, "# HELP mitoshi_github_rate_remaining Last seen GitHub API rate limit remaining, -1 when unknown.")
	fmt.Fprintln(bw, "# TYPE mitoshi_github_rate_remaining gauge")
	fmt.Fprintf(bw, "mitoshi_github_rate_remaining %d\n", rate)
}

// Recorder wraps a ResponseWriter and records the first status code written through it.
type Recorder struct {
	http.ResponseWriter
	Code int
}

// WriteHeader records code when no status was recorded yet, then forwards it.
func (r *Recorder) WriteHeader(code int) {
	if r.Code == 0 {
		r.Code = code
	}
	r.ResponseWriter.WriteHeader(code)
}

// Write records 200 when no status was recorded yet, then forwards p.
func (r *Recorder) Write(p []byte) (int, error) {
	if r.Code == 0 {
		r.Code = http.StatusOK
	}
	return r.ResponseWriter.Write(p)
}

// Unwrap returns the wrapped ResponseWriter.
func (r *Recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
