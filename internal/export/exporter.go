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
	"github.com/versatile-sh/mitoshi/internal/secret"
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

// OTLPSpec declares the OTLP/HTTP export; the endpoint and the headers live in the environment variables or the files it names.
type OTLPSpec struct {
	EndpointEnv string
	HeadersEnv  string
	Traces      bool
	Metrics     bool
	Batch       int
	FlushS      int

	EndpointFile string
	HeadersFile  string
}

func (s OTLPSpec) endpoint() secret.Ref { return secret.Ref{Env: s.EndpointEnv, File: s.EndpointFile} }
func (s OTLPSpec) headers() secret.Ref  { return secret.Ref{Env: s.HeadersEnv, File: s.HeadersFile} }

// In returns s with its relative files resolved from dir.
func (s Spec) In(dir string) Spec {
	if s.OTLP != nil {
		o := *s.OTLP
		o.EndpointFile, o.HeadersFile = secret.Resolve(dir, o.EndpointFile), secret.Resolve(dir, o.HeadersFile)
		s.OTLP = &o
	}
	return s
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
	if s.EndpointFile == "" && !envName.MatchString(s.EndpointEnv) {
		return errors.New("otlp endpoint_env must name an environment variable such as MITOSHI_OTLP_ENDPOINT, or endpoint_file a file")
	}
	if err := errors.Join(s.endpoint().Check("otlp endpoint"), s.headers().Check("otlp headers")); err != nil {
		return err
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
// DefaultBranch must never block, Prices prices the runner series, and Live keeps an exporter that exports nothing, for a server that may turn one on.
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
	Live          bool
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
	opt     Options
	ctx     context.Context
	dropped atomic.Uint64

	swap sync.RWMutex
	on   *exporting

	mu     sync.Mutex
	seen   map[string]struct{}
	order  []string
	rates  func() map[string]int
	flight func() []InFlight
}

type exporting struct {
	spec     Spec
	ci       *CI
	started  time.Time
	observed *atomic.Uint64
	pipe     *pipe
}

type pipe struct {
	spec   OTLPSpec
	queue  chan []Span
	cancel context.CancelFunc
	done   chan struct{}
}

const seenCap = 8192

func (s Spec) idle() bool { return !s.Prometheus && s.OTLP == nil }

// New validates spec against the environment and starts the OTLP worker when it is enabled; it returns nil when spec exports nothing, unless Options.Live asks for one.
// It fails when the endpoint variable is empty or not an https URL, or the headers are malformed.
func New(ctx context.Context, spec Spec, o Options) (*Exporter, error) {
	if spec.idle() && !o.Live {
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
	x := &Exporter{opt: o, ctx: ctx, seen: map[string]struct{}{}}
	put, err := x.Prepare(spec, o.Prices)
	if err != nil {
		return nil, err
	}
	put()
	return x, nil
}

// Ready reports whether the address and the headers that s names can be read and used now.
func (s Spec) Ready(getenv func(string) string) error {
	if s.OTLP == nil {
		return nil
	}
	_, _, err := s.OTLP.target(getenv)
	return err
}

func (s OTLPSpec) target(getenv func(string) string) (string, http.Header, error) {
	raw, err := s.endpoint().Read(getenv)
	if err != nil {
		return "", nil, fmt.Errorf("otlp: %w", err)
	}
	raw = strings.TrimRight(raw, "/")
	if err := notify.CheckURL(raw); err != nil {
		return "", nil, fmt.Errorf("otlp: %s: %w", s.endpoint().Name(), err)
	}
	if !s.headers().Set() {
		return raw, nil, nil
	}
	v := ""
	if s.HeadersFile == "" {
		v = getenv(s.HeadersEnv)
	} else if v, err = s.headers().Read(getenv); err != nil {
		return "", nil, fmt.Errorf("otlp: %w", err)
	}
	h, err := ParseHeaders(v)
	if err != nil {
		return "", nil, fmt.Errorf("otlp: %s: %w", s.headers().Name(), err)
	}
	return raw, h, nil
}

// Prepare checks spec and returns the function that puts it to work with prices. The series go on while an export stays on, and what an OTLP worker held is sent before it ends.
func (x *Exporter) Prepare(spec Spec, prices cost.Table) (put func(), err error) {
	if spec.OTLP != nil {
		if err := spec.OTLP.Validate(); err != nil {
			return nil, err
		}
		if on := x.current(); on == nil || on.pipe == nil || on.pipe.spec != *spec.OTLP {
			if _, _, err := spec.OTLP.target(x.opt.Getenv); err != nil {
				return nil, err
			}
		}
	}
	return func() { x.replace(spec, prices) }, nil
}

func (x *Exporter) replace(spec Spec, prices cost.Table) {
	x.swap.Lock()
	defer x.swap.Unlock()
	old := x.on
	if spec.idle() {
		x.on = nil
		old.end()
		return
	}
	next := &exporting{spec: spec, started: x.opt.Now(), observed: &atomic.Uint64{}}
	if old != nil {
		next.ci, next.started, next.observed = old.ci, old.started, old.observed
	} else {
		next.ci = NewCI(next.started)
		next.ci.SetDefaultBranch(x.opt.DefaultBranch)
	}
	next.ci.SetPrices(prices)
	x.on = next
	switch {
	case spec.OTLP == nil:
		old.end()
	case old != nil && old.pipe != nil && old.pipe.spec == *spec.OTLP:
		next.pipe = old.pipe
	default:
		old.end()
		ctx, cancel := context.WithCancel(x.ctx)
		p := &pipe{spec: *spec.OTLP, queue: make(chan []Span, x.opt.Queue), cancel: cancel, done: make(chan struct{})}
		next.pipe = p
		go func() {
			defer close(p.done)
			x.run(ctx, next, p)
		}()
	}
}

func (e *exporting) end() {
	if e != nil && e.pipe != nil {
		e.pipe.cancel()
	}
}

func (x *Exporter) current() *exporting {
	x.swap.RLock()
	defer x.swap.RUnlock()
	return x.on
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

func (x *Exporter) snapshot(on *exporting) Snapshot {
	s := on.ci.Snapshot()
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
	on := x.current()
	if on == nil {
		return Status{}
	}
	return Status{
		Prometheus: on.spec.Prometheus,
		OTLP:       on.spec.OTLP != nil,
		Since:      on.started,
		Observed:   on.observed.Load(),
	}
}

// PrometheusEnabled reports whether the CI series are part of /metrics.
func (x *Exporter) PrometheusEnabled() bool { return x.Status().Prometheus }

// WritePrometheus appends the CI series to a /metrics response; it writes nothing unless Prometheus export is on.
func (x *Exporter) WritePrometheus(w io.Writer) {
	if x == nil {
		return
	}
	if on := x.current(); on != nil && on.spec.Prometheus {
		WritePrometheus(w, x.snapshot(on), x.currentRates())
	}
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

func (e *exporting) wants(run model.Run) bool {
	return e != nil && run.Status == model.StatusCompleted && !completedAt(run).Before(e.started)
}

// Wants reports whether run is one Observe counts, so its findings and footprints are worth reading.
func (x *Exporter) Wants(run model.Run) bool { return x != nil && x.current().wants(run) }

// Observe records a view; only a run that completed after the exporter started counts, and each run attempt counts once.
// costUSD is the run price in dollars, nil when unpriced.
func (x *Exporter) Observe(v model.RunView, costUSD *float64) {
	if x == nil {
		return
	}
	x.swap.RLock()
	defer x.swap.RUnlock()
	on := x.on
	if !on.wants(v.Run) {
		return
	}
	if !x.markSeen(v.Run.Repo + "|" + strconv.FormatInt(v.Run.ID, 10) + "|" + strconv.Itoa(v.Run.Attempt)) {
		return
	}
	on.ci.Observe(v, costUSD)
	on.observed.Add(1)
	if on.pipe == nil || !on.pipe.spec.Traces {
		return
	}
	select {
	case on.pipe.queue <- Spans(v, costUSD):
	default:
		x.dropped.Add(1)
		x.opt.Logger.Warn("trace export dropped: queue full")
	}
}

func (x *Exporter) run(ctx context.Context, on *exporting, p *pipe) {
	spec := p.spec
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
			if err := x.post(ctx, spec, "/v1/traces", TracesBody(spans), attempts); err != nil && ctx.Err() == nil {
				x.opt.Logger.Warn("trace export failed", "runs", len(batch), "error", err.Error())
			}
			batch = batch[:0]
		}
		if spec.Metrics {
			if n := on.observed.Load(); n != pushed || x.hasInFlight() {
				body := MetricsBody(x.snapshot(on), x.currentRates(), x.opt.Now())
				if err := x.post(ctx, spec, "/v1/metrics", body, attempts); err != nil {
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
				case s := <-p.queue:
					batch = append(batch, s)
				default:
					drained = true
				}
			}
			flush(fctx, 1)
			cancel()
			return
		case s := <-p.queue:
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

func (x *Exporter) post(ctx context.Context, spec OTLPSpec, path string, body []byte, attempts int) error {
	endpoint, headers, err := spec.target(x.opt.Getenv)
	if err != nil {
		return err
	}
	wait := x.opt.Backoff
	for attempt := 1; attempt <= attempts; attempt++ {
		var after time.Duration
		after, err = x.once(ctx, endpoint+path, headers, body)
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

func (x *Exporter) once(ctx context.Context, address string, headers http.Header, body []byte) (time.Duration, error) {
	rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("request could not be built")
	}
	for k, vs := range headers {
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
	if x == nil {
		return
	}
	if on := x.current(); on != nil && on.pipe != nil {
		on.pipe.cancel()
		<-on.pipe.done
	}
}
