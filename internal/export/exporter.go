package export

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

var (
	envName    = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
	headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
)

// Defaults and limits of the OTLP exporter.
const (
	DefaultBatch  = 64
	MaxBatch      = 1000
	DefaultFlushS = 15
	MaxFlushS     = 3600
)

// OTLPSpec declares the OTLP/HTTP export; the endpoint and the headers live in the environment variables it names.
type OTLPSpec struct {
	EndpointEnv string
	HeadersEnv  string
	Traces      bool
	Metrics     bool
	Batch       int
	FlushS      int
}

// Spec declares every opt-in export; the zero value exports nothing.
// GrafanaURL is the address of the Grafana dashboard that the portal links to; it is not a secret and sends nothing.
type Spec struct {
	Prometheus bool
	OTLP       *OTLPSpec
	GrafanaURL string
}

const maxGrafanaURL = 512

// CheckGrafanaURL accepts an absolute http or https URL without credentials.
func CheckGrafanaURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || len(raw) > maxGrafanaURL {
		return errors.New("grafana_url must be an http or https URL of at most 512 characters, without credentials")
	}
	return nil
}

// Validate checks the shape of s without reading the environment.
func (s OTLPSpec) Validate() error {
	if !envName.MatchString(s.EndpointEnv) {
		return errors.New("otlp endpoint_env must name an environment variable such as MITOSHI_OTLP_ENDPOINT")
	}
	if s.HeadersEnv != "" && !envName.MatchString(s.HeadersEnv) {
		return errors.New("otlp headers_env must name an environment variable")
	}
	if !s.Traces && !s.Metrics {
		return errors.New("otlp needs traces or metrics turned on")
	}
	if s.Batch < 1 || s.Batch > MaxBatch {
		return fmt.Errorf("otlp batch must be between 1 and %d", MaxBatch)
	}
	if s.FlushS < 1 || s.FlushS > MaxFlushS {
		return fmt.Errorf("otlp flush_s must be between 1 and %d", MaxFlushS)
	}
	return nil
}

// ParseHeaders reads the OTEL_EXPORTER_OTLP_HEADERS format: comma-separated name=value pairs. Errors never quote a value.
func ParseHeaders(raw string) (http.Header, error) {
	h := http.Header{}
	for _, pair := range strings.Split(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		k, v, ok := strings.Cut(pair, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if dec, err := url.PathUnescape(v); err == nil {
			v = dec
		}
		if !ok || !headerName.MatchString(k) || strings.ContainsAny(v, "\r\n") {
			return nil, errors.New("headers must be name=value pairs separated by commas")
		}
		h.Add(k, v)
	}
	return h, nil
}

// Options tune an Exporter; the zero value is production behaviour apart from Now, which is required.
// DefaultBranch names the default branch of a repository for the ref class and must never block; Prices prices the runner series.
type Options struct {
	Getenv        func(string) string
	Client        *http.Client
	Now           func() time.Time
	Sleep         func(ctx context.Context, d time.Duration) error
	Logger        *slog.Logger
	Backoff       time.Duration
	Attempts      int
	Queue         int
	DefaultBranch func(repo string) string
	Prices        cost.Table
}

// InFlight is how many runs of one repository are queued and running now.
type InFlight struct {
	Repo            string
	Queued, Running int
}

// Status says what the exporter is doing, for the portal banner.
type Status struct {
	Prometheus bool
	OTLP       bool
	Since      time.Time
	Observed   uint64
}

// Exporter turns completed runs into Prometheus series and OTLP traces and metrics; Observe never blocks and never fails.
type Exporter struct {
	spec    Spec
	opt     Options
	ci      *CI
	started time.Time

	endpoint string
	headers  http.Header
	queue    chan []Span
	observed atomic.Uint64
	dropped  atomic.Uint64

	mu     sync.Mutex
	seen   map[string]struct{}
	order  []string
	rates  func() map[string]int
	flight func() []InFlight

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

const seenCap = 8192

// New validates spec against the environment and starts the OTLP worker when it is enabled; it returns nil when spec exports nothing.
// It fails when the endpoint variable is empty or not an https URL, or the headers are malformed.
func New(ctx context.Context, spec Spec, o Options) (*Exporter, error) {
	if !spec.Prometheus && spec.OTLP == nil {
		return nil, nil
	}
	if o.Now == nil {
		return nil, errors.New("export: Options.Now is required")
	}
	if o.Getenv == nil {
		o.Getenv = func(string) string { return "" }
	}
	if o.Sleep == nil {
		o.Sleep = sleep
	}
	if o.Backoff <= 0 {
		o.Backoff = time.Second
	}
	if o.Attempts <= 0 {
		o.Attempts = 4
	}
	if o.Queue <= 0 {
		o.Queue = 512
	}
	if o.Client == nil {
		o.Client = &http.Client{
			Timeout:       15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	x := &Exporter{spec: spec, opt: o, started: o.Now(), seen: map[string]struct{}{}}
	x.ci = NewCI(x.started)
	x.ci.SetDefaultBranch(o.DefaultBranch)
	x.ci.SetPrices(o.Prices)
	if spec.OTLP == nil {
		return x, nil
	}
	if err := spec.OTLP.Validate(); err != nil {
		return nil, err
	}
	x.endpoint = strings.TrimRight(o.Getenv(spec.OTLP.EndpointEnv), "/")
	if x.endpoint == "" {
		return nil, fmt.Errorf("otlp: environment variable %s is empty", spec.OTLP.EndpointEnv)
	}
	if err := notify.CheckURL(x.endpoint); err != nil {
		return nil, fmt.Errorf("otlp: %s: %w", spec.OTLP.EndpointEnv, err)
	}
	if spec.OTLP.HeadersEnv != "" {
		h, err := ParseHeaders(o.Getenv(spec.OTLP.HeadersEnv))
		if err != nil {
			return nil, fmt.Errorf("otlp: %s: %w", spec.OTLP.HeadersEnv, err)
		}
		x.headers = h
	}
	x.queue = make(chan []Span, o.Queue)
	wctx, cancel := context.WithCancel(ctx)
	x.cancel = cancel
	x.wg.Add(1)
	go func() {
		defer x.wg.Done()
		x.run(wctx)
	}()
	return x, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SetRates installs the source of the per-identity GitHub quota that the rate-limit series report.
func (x *Exporter) SetRates(f func() map[string]int) {
	if x == nil {
		return
	}
	x.mu.Lock()
	x.rates = f
	x.mu.Unlock()
}

func (x *Exporter) currentRates() map[string]int {
	x.mu.Lock()
	f := x.rates
	x.mu.Unlock()
	if f == nil {
		return nil
	}
	return f()
}

// SetInFlight installs the source of the queued and running run counts that the in-flight series report.
func (x *Exporter) SetInFlight(f func() []InFlight) {
	if x == nil {
		return
	}
	x.mu.Lock()
	x.flight = f
	x.mu.Unlock()
}

func (x *Exporter) hasInFlight() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.flight != nil
}

func (x *Exporter) snapshot() Snapshot {
	s := x.ci.Snapshot()
	x.mu.Lock()
	f := x.flight
	x.mu.Unlock()
	if f == nil {
		return s
	}
	for _, r := range f() {
		org, repo := splitRepo(r.Repo)
		s.InFlight = append(s.InFlight,
			CountPoint{lab("org", org, "repo", repo, "state", stateQueued), uint64(max(0, r.Queued))},
			CountPoint{lab("org", org, "repo", repo, "state", stateRunning), uint64(max(0, r.Running))},
		)
	}
	sortCounts(s.InFlight)
	return s
}

// Status reports which exports are on, when the counters started and how many runs they hold.
func (x *Exporter) Status() Status {
	if x == nil {
		return Status{}
	}
	return Status{
		Prometheus: x.spec.Prometheus,
		OTLP:       x.spec.OTLP != nil,
		Since:      x.started,
		Observed:   x.observed.Load(),
	}
}

// PrometheusEnabled reports whether the CI series are part of /metrics.
func (x *Exporter) PrometheusEnabled() bool { return x != nil && x.spec.Prometheus }

// WritePrometheus appends the CI series to a /metrics response; it writes nothing unless Prometheus export is on.
func (x *Exporter) WritePrometheus(w io.Writer) {
	if !x.PrometheusEnabled() {
		return
	}
	WritePrometheus(w, x.snapshot(), x.currentRates())
}

func (x *Exporter) markSeen(key string) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	if _, ok := x.seen[key]; ok {
		return false
	}
	if len(x.order) >= seenCap {
		delete(x.seen, x.order[0])
		x.order = x.order[1:]
	}
	x.seen[key] = struct{}{}
	x.order = append(x.order, key)
	return true
}

func completedAt(r model.Run) time.Time {
	if r.CompletedAt != nil {
		return *r.CompletedAt
	}
	return r.UpdatedAt
}

// Wants reports whether run is one Observe counts, so its findings and footprints are worth reading.
func (x *Exporter) Wants(run model.Run) bool {
	return x != nil && run.Status == model.StatusCompleted && !completedAt(run).Before(x.started)
}

// Observe records a view; only a run that completed after the exporter started counts, and each run attempt counts once.
// costUSD is the run price in dollars, nil when unpriced.
func (x *Exporter) Observe(v model.RunView, costUSD *float64) {
	if !x.Wants(v.Run) {
		return
	}
	if !x.markSeen(v.Run.Repo + "|" + strconv.FormatInt(v.Run.ID, 10) + "|" + strconv.Itoa(v.Run.Attempt)) {
		return
	}
	x.ci.Observe(v, costUSD)
	x.observed.Add(1)
	if x.spec.OTLP == nil || !x.spec.OTLP.Traces {
		return
	}
	select {
	case x.queue <- Spans(v, costUSD):
	default:
		x.dropped.Add(1)
		x.opt.Logger.Warn("trace export dropped: queue full")
	}
}

func (x *Exporter) run(ctx context.Context) {
	spec := x.spec.OTLP
	tick := time.NewTicker(time.Duration(spec.FlushS) * time.Second)
	defer tick.Stop()
	var batch [][]Span
	var pushed uint64
	flush := func(ctx context.Context, attempts int) {
		if len(batch) > 0 {
			var spans []Span
			for _, b := range batch {
				spans = append(spans, b...)
			}
			if err := x.post(ctx, "/v1/traces", TracesBody(spans), attempts); err != nil && ctx.Err() == nil {
				x.opt.Logger.Warn("trace export failed", "runs", len(batch), "error", err.Error())
			}
			batch = batch[:0]
		}
		if spec.Metrics {
			if n := x.observed.Load(); n != pushed || x.hasInFlight() {
				body := MetricsBody(x.snapshot(), x.currentRates(), x.opt.Now())
				if err := x.post(ctx, "/v1/metrics", body, attempts); err != nil {
					if ctx.Err() == nil {
						x.opt.Logger.Warn("metric export failed", "error", err.Error())
					}
				} else {
					pushed = n
				}
			}
		}
	}
	for {
		select {
		case <-ctx.Done():
			fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			for drained := false; !drained; {
				select {
				case s := <-x.queue:
					batch = append(batch, s)
				default:
					drained = true
				}
			}
			flush(fctx, 1)
			cancel()
			return
		case s := <-x.queue:
			batch = append(batch, s)
			if len(batch) >= spec.Batch {
				flush(ctx, x.opt.Attempts)
			}
		case <-tick.C:
			flush(ctx, x.opt.Attempts)
		}
	}
}

type httpError struct{ code int }

func (e httpError) Error() string { return "endpoint answered HTTP " + strconv.Itoa(e.code) }

func retryable(err error) bool {
	var se httpError
	if errors.As(err, &se) {
		return se.code == 408 || se.code == 425 || se.code == 429 || se.code >= 500
	}
	return true
}

func (x *Exporter) post(ctx context.Context, path string, body []byte, attempts int) error {
	var err error
	wait := x.opt.Backoff
	for attempt := 1; attempt <= attempts; attempt++ {
		var after time.Duration
		after, err = x.once(ctx, path, body)
		if err == nil {
			return nil
		}
		if !retryable(err) || attempt == attempts || ctx.Err() != nil {
			break
		}
		d := max(wait, after)
		if d > 30*time.Second {
			d = 30 * time.Second
		}
		if x.opt.Sleep(ctx, d) != nil {
			break
		}
		wait *= 2
	}
	return err
}

func (x *Exporter) once(ctx context.Context, path string, body []byte) (time.Duration, error) {
	rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPost, x.endpoint+path, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("request could not be built")
	}
	for k, vs := range x.headers {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "mitoshi")
	resp, err := x.opt.Client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return 0, nil
	}
	var after time.Duration
	if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
		after = time.Duration(secs) * time.Second
	}
	return after, httpError{resp.StatusCode}
}

// Close stops the OTLP worker after one last delivery attempt of what is buffered.
func (x *Exporter) Close() {
	if x == nil || x.cancel == nil {
		return
	}
	x.cancel()
	x.wg.Wait()
}
