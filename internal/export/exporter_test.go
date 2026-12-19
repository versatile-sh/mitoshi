package export_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type call struct {
	path   string
	header http.Header
	body   []byte
}

type collector struct {
	srv    *httptest.Server
	mu     sync.Mutex
	calls  []call
	status []int
	got    chan call
}

func newCollector(t *testing.T, status ...int) *collector {
	t.Helper()
	c := &collector{status: status, got: make(chan call, 64)}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		n := len(c.calls)
		c.calls = append(c.calls, call{r.URL.Path, r.Header.Clone(), b})
		code := http.StatusOK
		if n < len(c.status) {
			code = c.status[n]
		}
		c.mu.Unlock()
		w.WriteHeader(code)
		c.got <- call{r.URL.Path, r.Header.Clone(), b}
	}))
	t.Cleanup(c.srv.Close)
	return c
}

func (c *collector) next(t *testing.T) call {
	t.Helper()
	select {
	case v := <-c.got:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("no request within 5 s")
		return call{}
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newExporter(t *testing.T, spec export.Spec, vars map[string]string, o export.Options) *export.Exporter {
	t.Helper()
	o.Getenv = func(k string) string { return vars[k] }
	o.Now = func() time.Time { return t0 }
	if o.Sleep == nil {
		o.Sleep = func(context.Context, time.Duration) error { return nil }
	}
	x, err := export.New(context.Background(), spec, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	return x
}

func otlpSpec() export.Spec {
	return export.Spec{OTLP: &export.OTLPSpec{EndpointEnv: "OTLP_URL", HeadersEnv: "OTLP_HEADERS", Traces: true, Metrics: true, Batch: 2, FlushS: 3600}}
}

func TestNothingEnabledStartsNothing(t *testing.T) {
	t.Parallel()
	x, err := export.New(context.Background(), export.Spec{}, export.Options{Now: time.Now})
	if x != nil || err != nil {
		t.Fatalf("New = %v, %v", x, err)
	}
	x.Observe(fixtureView(1, 1, model.ConclusionFailure), nil)
	x.Close()
}

func TestOTLPBatchesRunsAndSendsTheConfiguredHeaders(t *testing.T) {
	t.Parallel()
	col := newCollector(t)
	x := newExporter(t, otlpSpec(), map[string]string{"OTLP_URL": col.srv.URL, "OTLP_HEADERS": "authorization=Bearer%20tok-1, x-scope=acme"}, export.Options{})

	x.Observe(fixtureView(1, 1, model.ConclusionFailure), costOf(0.016))
	x.Observe(fixtureView(2, 1, model.ConclusionSuccess), nil)

	traces := col.next(t)
	if traces.path != "/v1/traces" || traces.header.Get("Authorization") != "Bearer tok-1" || traces.header.Get("X-Scope") != "acme" {
		t.Fatalf("traces request = %s %v", traces.path, traces.header)
	}
	if traces.header.Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type = %q", traces.header.Get("Content-Type"))
	}
	var body struct {
		ResourceSpans []struct {
			ScopeSpans []struct {
				Spans []json.RawMessage `json:"spans"`
			} `json:"scopeSpans"`
		} `json:"resourceSpans"`
	}
	if err := json.Unmarshal(traces.body, &body); err != nil {
		t.Fatal(err)
	}
	if got := len(body.ResourceSpans[0].ScopeSpans[0].Spans); got != 10 {
		t.Fatalf("spans in the batch = %d, want 10 (two runs of five)", got)
	}
	metrics := col.next(t)
	if metrics.path != "/v1/metrics" || !strings.Contains(string(metrics.body), "mitoshi_ci_runs_total") {
		t.Fatalf("metrics request = %s %s", metrics.path, metrics.body)
	}
}

func TestOTLPRetriesWithBackoffOnServerErrors(t *testing.T) {
	t.Parallel()
	col := newCollector(t, 503, 429, 200)
	var mu sync.Mutex
	var slept []time.Duration
	spec := export.Spec{OTLP: &export.OTLPSpec{EndpointEnv: "OTLP_URL", Traces: true, Batch: 1, FlushS: 3600}}
	x := newExporter(t, spec, map[string]string{"OTLP_URL": col.srv.URL}, export.Options{Sleep: func(_ context.Context, d time.Duration) error {
		mu.Lock()
		slept = append(slept, d)
		mu.Unlock()
		return nil
	}})
	x.Observe(fixtureView(1, 1, model.ConclusionFailure), nil)
	for range 3 {
		col.next(t)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(slept) != 2 || slept[0] != time.Second || slept[1] != 2*time.Second {
		t.Fatalf("backoff = %v, want 1s then 2s", slept)
	}
}

func TestOTLPDoesNotRetryClientErrors(t *testing.T) {
	t.Parallel()
	col := newCollector(t, 400, 200)
	spec := export.Spec{OTLP: &export.OTLPSpec{EndpointEnv: "OTLP_URL", Traces: true, Batch: 1, FlushS: 3600}}
	x := newExporter(t, spec, map[string]string{"OTLP_URL": col.srv.URL}, export.Options{})
	x.Observe(fixtureView(1, 1, model.ConclusionFailure), nil)
	col.next(t)
	x.Observe(fixtureView(2, 1, model.ConclusionFailure), nil)
	second := col.next(t)
	if want := export.Spans(fixtureView(2, 1, model.ConclusionFailure), nil)[0].TraceID; !strings.Contains(string(second.body), want) {
		t.Fatalf("the second request must carry the second run, not a retry of the first: %s", second.body)
	}
}

func TestObserveNeverBlocksWhenTheCollectorIsGone(t *testing.T) {
	t.Parallel()
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	t.Cleanup(func() { close(block); srv.Close() })
	spec := export.Spec{OTLP: &export.OTLPSpec{EndpointEnv: "OTLP_URL", Traces: true, Batch: 1, FlushS: 3600}}
	x := newExporter(t, spec, map[string]string{"OTLP_URL": srv.URL}, export.Options{Queue: 2, Client: &http.Client{Timeout: 50 * time.Millisecond}})

	done := make(chan struct{})
	go func() {
		for i := range 200 {
			x.Observe(fixtureView(int64(i), 1, model.ConclusionFailure), nil)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Observe blocked on a stuck collector")
	}
}

func TestOnlyRunsCompletedAfterStartAreCountedOnce(t *testing.T) {
	t.Parallel()
	x := newExporter(t, export.Spec{Prometheus: true}, nil, export.Options{})
	old := fixtureView(1, 1, model.ConclusionFailure)
	before := t0.Add(-time.Hour)
	old.Run.CompletedAt = &before
	x.Observe(old, nil)
	running := fixtureView(2, 1, model.ConclusionFailure)
	running.Run.Status = model.StatusInProgress
	x.Observe(running, nil)
	x.Observe(fixtureView(3, 1, model.ConclusionFailure), nil)
	x.Observe(fixtureView(3, 1, model.ConclusionFailure), nil)

	var b bytes.Buffer
	x.WritePrometheus(&b)
	if !strings.Contains(b.String(), `conclusion="failure"} 1`+"\n") {
		t.Fatalf("expected exactly one counted run:\n%s", b.String())
	}
}

func TestPrometheusOffWritesNothing(t *testing.T) {
	t.Parallel()
	col := newCollector(t)
	x := newExporter(t, otlpSpec(), map[string]string{"OTLP_URL": col.srv.URL}, export.Options{})
	var b bytes.Buffer
	x.WritePrometheus(&b)
	if b.Len() != 0 {
		t.Fatalf("Prometheus is off but /metrics grew: %s", b.String())
	}
	var none *export.Exporter
	none.WritePrometheus(&b)
}

func TestRatesFeedThePrometheusOutput(t *testing.T) {
	t.Parallel()
	x := newExporter(t, export.Spec{Prometheus: true}, nil, export.Options{})
	x.SetRates(func() map[string]int { return map[string]int{"acme-app (7)": 12} })
	var b bytes.Buffer
	x.WritePrometheus(&b)
	if !strings.Contains(b.String(), `mitoshi_ci_rate_limit_remaining{identity="acme-app (7)"} 12`) {
		t.Fatalf("missing the rate series:\n%s", b.String())
	}
}

func TestStartFailsWithoutLeakingTheSecrets(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]string{
		"an empty endpoint":       {"OTLP_HEADERS": "authorization=Bearer tok-secret"},
		"a plain http endpoint":   {"OTLP_URL": "http://collector.example.com", "OTLP_HEADERS": "authorization=tok-secret"},
		"credentials in the url":  {"OTLP_URL": "https://user:tok-secret@collector.example.com"},
		"a malformed header list": {"OTLP_URL": "https://collector.example.com", "OTLP_HEADERS": "tok-secret"},
		"a header with a newline": {"OTLP_URL": "https://collector.example.com", "OTLP_HEADERS": "a=tok-secret\r\nb=c"},
	}
	for name, vars := range cases {
		_, err := export.New(context.Background(), otlpSpec(), export.Options{Getenv: func(k string) string { return vars[k] }, Now: time.Now})
		if err == nil {
			t.Errorf("%s: New succeeded", name)
			continue
		}
		if strings.Contains(err.Error(), "tok-secret") {
			t.Errorf("%s: the error leaks a secret: %v", name, err)
		}
	}
}

func TestDeliveryFailuresNeverLogTheHeaders(t *testing.T) {
	t.Parallel()
	col := newCollector(t, 500, 500)
	logs := &syncBuf{}
	spec := export.Spec{OTLP: &export.OTLPSpec{EndpointEnv: "OTLP_URL", HeadersEnv: "OTLP_HEADERS", Traces: true, Batch: 1, FlushS: 3600}}
	x := newExporter(t, spec, map[string]string{"OTLP_URL": col.srv.URL, "OTLP_HEADERS": "authorization=tok-secret-7"}, export.Options{
		Attempts: 2, Logger: slog.New(slog.NewTextHandler(logs, nil)),
	})
	x.Observe(fixtureView(1, 1, model.ConclusionFailure), nil)
	col.next(t)
	col.next(t)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(logs.String(), "export failed") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	out := logs.String()
	if !strings.Contains(out, "export failed") {
		t.Fatal("the failed delivery was not logged")
	}
	for _, secret := range []string{"tok-secret-7", col.srv.URL} {
		if strings.Contains(out, secret) {
			t.Fatalf("log leaks %q: %s", secret, out)
		}
	}
}

func TestOTLPSpecValidation(t *testing.T) {
	t.Parallel()
	good := export.OTLPSpec{EndpointEnv: "OTLP_URL", Traces: true, Batch: 64, FlushS: 15}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]export.OTLPSpec{
		"lowercase endpoint": {EndpointEnv: "otlp", Traces: true, Batch: 1, FlushS: 1},
		"neither signal":     {EndpointEnv: "OTLP_URL", Batch: 1, FlushS: 1},
		"batch zero":         {EndpointEnv: "OTLP_URL", Traces: true, FlushS: 1},
		"batch too large":    {EndpointEnv: "OTLP_URL", Traces: true, Batch: 1001, FlushS: 1},
		"flush too long":     {EndpointEnv: "OTLP_URL", Traces: true, Batch: 1, FlushS: 3601},
		"bad headers env":    {EndpointEnv: "OTLP_URL", HeadersEnv: "h", Traces: true, Batch: 1, FlushS: 1},
	}
	for name, s := range bad {
		if s.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestOTLPPushesTheInFlightGaugeEvenWhenNoRunSettled(t *testing.T) {
	t.Parallel()
	col := newCollector(t)
	spec := export.Spec{OTLP: &export.OTLPSpec{EndpointEnv: "OTLP_URL", Metrics: true, Batch: 1, FlushS: 3600}}
	x := newExporter(t, spec, map[string]string{"OTLP_URL": col.srv.URL}, export.Options{})
	x.SetInFlight(func() []export.InFlight { return []export.InFlight{{Repo: "acme/app", Queued: 3, Running: 1}} })
	x.Close()
	req := col.next(t)
	if req.path != "/v1/metrics" || !strings.Contains(string(req.body), export.MetricInFlight) || !strings.Contains(string(req.body), `"asInt":"3"`) {
		t.Fatalf("metrics request = %s %s", req.path, req.body)
	}
}

func TestStatusReportsWhatIsOnAndHowManyRunsAreHeld(t *testing.T) {
	t.Parallel()
	x := newExporter(t, export.Spec{Prometheus: true}, nil, export.Options{})
	if st := x.Status(); !st.Prometheus || st.OTLP || st.Observed != 0 || !st.Since.Equal(t0) {
		t.Fatalf("status = %+v", st)
	}
	x.Observe(fixtureView(1, 1, model.ConclusionSuccess), nil)
	x.Observe(fixtureView(1, 1, model.ConclusionSuccess), nil)
	if st := x.Status(); st.Observed != 1 {
		t.Fatalf("a run attempt counts once: %+v", st)
	}
	var none *export.Exporter
	if st := none.Status(); st.Prometheus || st.OTLP || st.Observed != 0 {
		t.Fatalf("nil status = %+v", st)
	}
}

func TestCheckGrafanaURLAcceptsOnlyPlainHTTPAddresses(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"https://grafana.example.com/d/mitoshi-ci-fleet", "http://localhost:3000"} {
		if err := export.CheckGrafanaURL(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "grafana.example.com", "ftp://grafana.example.com", "https://", "https://u:p@grafana.example.com", "https://grafana.example.com/" + strings.Repeat("a", 600)} {
		if err := export.CheckGrafanaURL(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}
