// Package notify delivers run notifications to webhooks, Slack and Microsoft Teams without ever blocking the analysis that raised them.
// Sink URLs and secrets are read from environment variables only and never appear in errors or logs.
package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/httpretry"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

// Sink types.
const (
	TypeWebhook = "webhook"
	TypeSlack   = "slack"
	TypeTeams   = "teams"
	TypeGeneric = "generic"

	TypeIncidentIO = "incident_io"
	TypePagerDuty  = "pagerduty"
	TypeOpsgenie   = "opsgenie"
)

// Event kinds.
const (
	EventFailure    = "failure"
	EventRegression = "regression"
	EventFinding    = "finding"
)

// Schema is the value of Payload.Schema.
const Schema = "mitoshi/notify/1"

// Header names of a signed delivery.
const (
	HeaderSignature = "X-Versatile-Signature"
	HeaderTimestamp = "X-Versatile-Timestamp"
	HeaderEvent     = "X-Versatile-Event"
	HeaderDelivery  = "X-Versatile-Delivery"
)

var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// Spec declares one sink; the URL and the signing secret live in the environment variables it names.
type Spec struct {
	Type          string
	URLEnv        string
	SecretEnv     string
	TokenEnv      string
	RoutingKeyEnv string
	On            []string
	Name          string
	Repos         []string
}

// Validate checks the shape of s without reading the environment.
func (s Spec) Validate() error {
	switch s.Type {
	case TypeWebhook, TypeSlack, TypeTeams, TypeGeneric, TypeIncidentIO, TypePagerDuty, TypeOpsgenie:
	default:
		return fmt.Errorf("type %q must be webhook, slack, teams, generic, incident_io, pagerduty or opsgenie", s.Type)
	}
	if (s.URLEnv != "" || !s.urlOptional()) && !envName.MatchString(s.URLEnv) {
		return errors.New("url_env must name an environment variable such as MITOSHI_HOOK_URL")
	}
	if s.SecretEnv != "" {
		if s.Type != TypeWebhook {
			return errors.New("secret_env only applies to webhook sinks")
		}
		if !envName.MatchString(s.SecretEnv) {
			return errors.New("secret_env must name an environment variable")
		}
	}
	if err := s.validateCredentials(); err != nil {
		return err
	}
	for _, o := range s.On {
		if _, _, err := parseOn(o); err != nil {
			return err
		}
	}
	return s.validateRepos()
}

func parseOn(o string) (kind, limit string, err error) {
	switch {
	case o == EventFailure || o == EventRegression || o == EventBrokenTest:
		return o, "", nil
	case strings.HasPrefix(o, "finding:"):
		limit = strings.TrimPrefix(o, "finding:")
		if model.SeverityRank(limit) > 0 {
			return EventFinding, limit, nil
		}
	case strings.HasPrefix(o, "flaky_rate:"):
		limit = strings.TrimPrefix(o, "flaky_rate:")
		if flakyLimit.MatchString(limit) {
			return EventFlakyRate, limit, nil
		}
	}
	return "", "", fmt.Errorf("on %q must be failure, regression, finding:<critical|high|medium|low|info>, broken_test or flaky_rate:<0-99>", o)
}

func wider(kind, a, b string) bool {
	if kind == EventFlakyRate {
		return number(a) < number(b)
	}
	return model.SeverityRank(a) < model.SeverityRank(b)
}

func (s Spec) secretName() string {
	if s.SecretEnv != "" {
		return s.SecretEnv
	}
	return s.URLEnv + "_SECRET"
}

// RunInfo is the run part of a Payload.
type RunInfo struct {
	Repo       string `json:"repo"`
	ID         int64  `json:"id"`
	Attempt    int    `json:"attempt"`
	Workflow   string `json:"workflow"`
	Branch     string `json:"branch,omitempty"`
	Title      string `json:"title,omitempty"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"url,omitempty"`
}

// FindingInfo is one finding of a Payload.
type FindingInfo struct {
	ID       string `json:"id"`
	Detector string `json:"detector"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Target   string `json:"target"`
}

// Payload is the JSON body of a webhook or generic delivery. FindingsUnread says no detector looked at the run, so Findings is empty for want of data.
// BrokenTests and FlakyRate come only with their own event.
type Payload struct {
	Schema         string        `json:"schema"`
	Event          string        `json:"event"`
	SentAt         time.Time     `json:"sent_at"`
	Run            RunInfo       `json:"run"`
	Findings       []FindingInfo `json:"findings"`
	FindingsUnread bool          `json:"findings_unread,omitempty"`
	BrokenTests    *BrokenTests  `json:"broken_tests,omitempty"`
	FlakyRate      *FlakyRate    `json:"flaky_rate,omitempty"`
}

const (
	maxFindings     = 20
	requestTimeout  = 10 * time.Second
	clientTimeout   = 10 * time.Second
	maxBackoff      = 30 * time.Second
	drainTimeout    = 5 * time.Second
	errorBodyCap    = 4096
	maxSlackFinding = 5
	unreadNote      = "Mitoshi did not read the findings of this run"
	contentJSON     = "application/json"
)

// Sign returns the signature header value for a delivery: "sha256=" and the hex HMAC of "<timestamp>.<body>".
func Sign(secret []byte, timestamp string, body []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(timestamp))
	m.Write([]byte{'.'})
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

// Verify reports whether signature matches the delivery, comparing in constant time; it does not check freshness, use VerifyAt.
func Verify(secret []byte, timestamp string, body []byte, signature string) bool {
	return hmac.Equal([]byte(Sign(secret, timestamp, body)), []byte(signature))
}

// VerifyAt is Verify plus a replay window: the timestamp must be within maxSkew of now.
func VerifyAt(secret []byte, timestamp string, body []byte, signature string, now time.Time, maxSkew time.Duration) bool {
	secs, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	if skew := now.Sub(time.Unix(secs, 0)); skew > maxSkew || skew < -maxSkew {
		return false
	}
	return Verify(secret, timestamp, body, signature)
}

// Options tune a Notifier; the zero value is production behaviour.
type Options struct {
	Getenv   func(string) string
	Client   *http.Client
	Now      func() time.Time
	Sleep    func(ctx context.Context, d time.Duration) error
	Logger   *slog.Logger
	Backoff  time.Duration
	Attempts int
	Queue    int
}

type job struct {
	key     string
	kind    string
	payload Payload
	alert   alert
}

type sink struct {
	spec   Spec
	name   string
	url    string
	secret []byte
	kinds  map[string]string
	queue  chan job
	token  string
	route  string
	open   map[string]openAlert
	green  map[string]time.Time
	tests  map[string]map[string]time.Time
}

// Notifier fans completed runs out to its sinks; Observe never blocks and never fails.
type Notifier struct {
	sinks   []*sink
	opt     Options
	started time.Time

	mu    sync.Mutex
	seen  map[string]struct{}
	order []string

	cancel   context.CancelFunc
	wg       sync.WaitGroup
	stop     chan struct{}
	stopOnce sync.Once
}

const seenCap = 8192

// New validates specs against the environment and starts one delivery goroutine per sink; they stop with ctx or Close.
// It fails when a named URL variable is empty or not an https URL, or a webhook secret is missing.
func New(ctx context.Context, specs []Spec, o Options) (*Notifier, error) {
	if o.Getenv == nil {
		o.Getenv = func(string) string { return "" }
	}
	if o.Now == nil {
		return nil, errors.New("notify: Options.Now is required")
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
		o.Queue = 256
	}
	if o.Client == nil {
		o.Client = &http.Client{
			Timeout:       clientTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	n := &Notifier{opt: o, started: o.Now(), seen: map[string]struct{}{}, stop: make(chan struct{})}
	for i, sp := range specs {
		if err := sp.Validate(); err != nil {
			return nil, fmt.Errorf("sink %d: %w", i+1, err)
		}
		s, err := newSink(i, sp, o)
		if err != nil {
			return nil, err
		}
		n.sinks = append(n.sinks, s)
	}
	ctx, cancel := context.WithCancel(ctx)
	n.cancel = cancel
	for _, s := range n.sinks {
		n.wg.Add(1)
		go func() {
			defer n.wg.Done()
			n.deliver(ctx, s)
		}()
	}
	return n, nil
}

func newSink(i int, sp Spec, o Options) (*sink, error) {
	name := sp.Name
	if name == "" {
		name = sp.Type + "-" + strconv.Itoa(i+1)
	}
	raw := defaultURL(sp.Type)
	if sp.URLEnv != "" {
		raw = o.Getenv(sp.URLEnv)
		if raw == "" {
			return nil, fmt.Errorf("sink %s: environment variable %s is empty", name, sp.URLEnv)
		}
		if err := sp.checkURL(raw); err != nil {
			return nil, fmt.Errorf("sink %s: %s: %w", name, sp.URLEnv, err)
		}
	}
	s := &sink{spec: sp, name: name, url: raw, kinds: map[string]string{}, queue: make(chan job, o.Queue), open: map[string]openAlert{}, green: map[string]time.Time{}, tests: map[string]map[string]time.Time{}}
	if err := s.loadCredentials(o.Getenv); err != nil {
		return nil, fmt.Errorf("sink %s: %w", name, err)
	}
	on := sp.On
	if len(on) == 0 {
		on = []string{EventFailure}
	}
	for _, e := range on {
		k, limit, _ := parseOn(e)
		if cur, ok := s.kinds[k]; !ok || wider(k, limit, cur) {
			s.kinds[k] = limit
		}
	}
	if sp.Type == TypeWebhook {
		sec := o.Getenv(sp.secretName())
		if sec == "" {
			return nil, fmt.Errorf("sink %s: webhook sinks are signed; set the secret in %s", name, sp.secretName())
		}
		s.secret = []byte(sec)
	}
	return s, nil
}

// CheckURL accepts an https URL without credentials, or http only for loopback.
func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return errors.New("is not a usable URL")
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" {
		h := u.Hostname()
		if ip := net.ParseIP(h); h == "localhost" || (ip != nil && ip.IsLoopback()) {
			return nil
		}
	}
	return errors.New("must be https (http is accepted only for loopback)")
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

func (n *Notifier) forget(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.seen, key)
	if i := slices.Index(n.order, key); i >= 0 {
		n.order = slices.Delete(n.order, i, i+1)
	}
}

func (n *Notifier) markSeen(key string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, ok := n.seen[key]; ok {
		return false
	}
	if len(n.order) >= seenCap {
		delete(n.seen, n.order[0])
		n.order = n.order[1:]
	}
	n.seen[key] = struct{}{}
	n.order = append(n.order, key)
	return true
}

func completedAt(r model.Run) time.Time {
	if r.CompletedAt != nil {
		return *r.CompletedAt
	}
	return r.UpdatedAt
}

func payloadOf(kind string, v model.RunView, fs []model.Finding, at time.Time) Payload {
	p := Payload{
		Schema: Schema, Event: kind, SentAt: at.UTC(),
		Run: RunInfo{
			Repo: v.Run.Repo, ID: v.Run.ID, Attempt: v.Run.Attempt, Workflow: v.Run.Workflow, Branch: v.Run.Branch,
			Title: v.Run.Title, Conclusion: string(v.Run.Conclusion), URL: v.Run.URL,
		},
		Findings: []FindingInfo{}, FindingsUnread: v.Analysis.Unread(),
	}
	for _, f := range fs {
		if len(p.Findings) == maxFindings {
			break
		}
		p.Findings = append(p.Findings, FindingInfo{ID: f.ID, Detector: f.Detector, Severity: f.Severity, Title: f.Title, Target: f.Target})
	}
	return p
}

// Wants reports whether a sink needs what the detectors say of run: any completed run for a regression or finding sink, a failed one for a failure sink.
func (n *Notifier) Wants(run model.Run) bool {
	if n == nil || run.Status != model.StatusCompleted || completedAt(run).Before(n.started) {
		return false
	}
	for _, s := range n.sinks {
		if !s.spec.Takes(run.Repo) {
			continue
		}
		for kind := range s.kinds {
			if kind == EventRegression || kind == EventFinding || kind == EventFailure && failed(run) {
				return true
			}
		}
	}
	return false
}

func failed(run model.Run) bool {
	return run.Conclusion == model.ConclusionFailure || run.Conclusion == model.ConclusionTimedOut
}

// Observe queues the notifications a view raises; only a run that completed after the notifier started can raise one, and each (run, event, sink) is sent once.
func (n *Notifier) Observe(v model.RunView) {
	if n == nil || v.Run.Status != model.StatusCompleted || completedAt(v.Run).Before(n.started) {
		return
	}
	now := n.opt.Now()
	for _, s := range n.sinks {
		if !s.spec.Takes(v.Run.Repo) {
			continue
		}
		if s.incident() {
			n.enqueueAll(s, n.incidentJobs(s, v, now))
			continue
		}
		for kind, sev := range s.kinds {
			fs, ok := raised(kind, sev, v)
			if !ok {
				continue
			}
			n.offer(s, job{key: jobKey(s, v, kind, sev), kind: kind, payload: payloadOf(kind, v, fs, now)}, eventName(kind, sev))
		}
	}
}

func (n *Notifier) offer(s *sink, j job, event string) {
	if !n.markSeen(j.key) {
		return
	}
	select {
	case s.queue <- j:
	default:
		n.forget(j.key)
		n.opt.Logger.Warn("notification dropped: queue full", "sink", s.name, "event", event)
	}
}

// Send delivers the notifications v raises to every sink before it returns, for a one-off analysis of a finished run; failures are logged, never returned.
func (n *Notifier) Send(ctx context.Context, v model.RunView) {
	if n == nil {
		return
	}
	now := n.opt.Now()
	for _, s := range n.sinks {
		if !s.spec.Takes(v.Run.Repo) {
			continue
		}
		if s.incident() {
			for _, j := range n.incidentJobs(s, v, now) {
				if err := n.send(ctx, s, j); err != nil {
					n.opt.Logger.WarnContext(ctx, "notification not delivered", "sink", s.name, "event", j.kind, "error", err.Error())
				}
			}
			continue
		}
		for kind, sev := range s.kinds {
			fs, ok := raised(kind, sev, v)
			if !ok {
				continue
			}
			j := job{key: jobKey(s, v, kind, sev), kind: kind, payload: payloadOf(kind, v, fs, now)}
			if err := n.send(ctx, s, j); err != nil {
				n.opt.Logger.WarnContext(ctx, "notification not delivered", "sink", s.name, "event", eventName(kind, sev), "error", err.Error())
			}
		}
	}
}

func eventName(kind, sev string) string {
	if kind == EventFinding {
		return kind + ":" + sev
	}
	return kind
}

func jobKey(s *sink, v model.RunView, kind, sev string) string {
	return fmt.Sprintf("%s|%s|%d|%d|%s", s.name, v.Run.Repo, v.Run.ID, v.Run.Attempt, eventName(kind, sev))
}

func raised(kind, sev string, v model.RunView) ([]model.Finding, bool) {
	fs := v.Analysis.Findings
	switch kind {
	case EventFailure:
		return fs, failed(v.Run)
	case EventRegression:
		var out []model.Finding
		for _, f := range fs {
			if f.Detector == detect.RegressionID {
				out = append(out, f)
			}
		}
		return out, len(out) > 0
	case EventBrokenTest, EventFlakyRate:
		return nil, false
	default:
		var out []model.Finding
		for _, f := range fs {
			if r := model.SeverityRank(f.Severity); r > 0 && r >= model.SeverityRank(sev) {
				out = append(out, f)
			}
		}
		return out, len(out) > 0
	}
}

func (n *Notifier) deliver(ctx context.Context, s *sink) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.stop:
			n.drain(ctx, s)
			return
		case j := <-s.queue:
			n.deliverOne(ctx, s, j)
		}
	}
}

func (n *Notifier) drain(ctx context.Context, s *sink) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-s.queue:
			n.deliverOne(ctx, s, j)
		default:
			return
		}
	}
}

func (n *Notifier) deliverOne(ctx context.Context, s *sink, j job) {
	if err := n.send(ctx, s, j); err != nil && ctx.Err() == nil {
		if j.alert.key == "" {
			n.forget(j.key)
		}
		n.opt.Logger.WarnContext(ctx, "notification not delivered", "sink", s.name, "event", j.kind, "error", err.Error())
	}
}

func deliveryBody(s *sink, j job) ([]byte, error) {
	switch {
	case s.incident():
		return incidentBody(s, j), nil
	case s.spec.Type == TypeSlack:
		return json.Marshal(map[string]string{"text": slackText(j.payload)})
	case s.spec.Type == TypeTeams:
		return teamsBody(j.payload)
	}
	return json.Marshal(j.payload)
}

type httpStatusError struct{ code int }

func (e httpStatusError) Error() string { return "endpoint answered HTTP " + strconv.Itoa(e.code) }

var errNotRetryable = errors.New("not retryable")

func retryable(err error) bool {
	if errors.Is(err, errNotRetryable) {
		return false
	}
	var he httpStatusError
	if errors.As(err, &he) {
		return he.code == http.StatusRequestTimeout || he.code == http.StatusTooEarly || he.code == http.StatusTooManyRequests || he.code >= http.StatusInternalServerError
	}
	return true
}

func (n *Notifier) send(ctx context.Context, s *sink, j job) error {
	body, err := deliveryBody(s, j)
	if err != nil {
		return fmt.Errorf("%w: %w", errNotRetryable, err)
	}
	delivery := sha256.Sum256([]byte(j.key))
	wait := n.opt.Backoff
	for attempt := 1; attempt <= n.opt.Attempts; attempt++ {
		var after time.Duration
		after, err = n.post(ctx, s, j, body, hex.EncodeToString(delivery[:8]))
		if err == nil {
			return nil
		}
		if !retryable(err) || attempt == n.opt.Attempts || ctx.Err() != nil {
			break
		}
		d := wait
		if after > d {
			d = after
		}
		if d > maxBackoff {
			d = maxBackoff
		}
		if n.opt.Sleep(ctx, d) != nil {
			break
		}
		wait *= 2
	}
	return err
}

func (n *Notifier) post(ctx context.Context, s *sink, j job, body []byte, delivery string) (time.Duration, error) {
	rctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPost, s.target(j), bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("%w: request could not be built", errNotRetryable)
	}
	req.Header.Set("Content-Type", contentJSON)
	req.Header.Set("User-Agent", "mitoshi")
	if s.spec.Type == TypeWebhook || s.spec.Type == TypeGeneric {
		req.Header.Set(HeaderEvent, j.kind)
		req.Header.Set(HeaderDelivery, delivery)
	}
	if name, value := s.auth(); name != "" {
		req.Header.Set(name, value)
	}
	if s.secret != nil {
		ts := strconv.FormatInt(n.opt.Now().Unix(), 10)
		req.Header.Set(HeaderTimestamp, ts)
		req.Header.Set(HeaderSignature, Sign(s.secret, ts, body))
	}
	resp, err := n.opt.Client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, errorBodyCap))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return 0, nil
	}
	return httpretry.After(resp.Header, n.opt.Now()), httpStatusError{resp.StatusCode}
}

var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func slackClean(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	s = textx.Clip(s, max)
	return slackEscaper.Replace(s)
}

func slackText(p Payload) string {
	head := fmt.Sprintf("*%s* %s #%d", slackClean(p.Event, 40), slackClean(p.Run.Repo, 140), p.Run.ID)
	if p.Run.Workflow != "" {
		head += " " + slackClean(p.Run.Workflow, 100)
	}
	if p.Run.Conclusion != "" {
		head += " (" + slackClean(p.Run.Conclusion, 30) + ")"
	}
	if strings.HasPrefix(p.Run.URL, "https://") && !strings.ContainsAny(p.Run.URL, "|<>\n ") {
		head += " <" + p.Run.URL + "|open>"
	}
	lines := []string{head}
	for i, f := range p.Findings {
		if i == maxSlackFinding {
			lines = append(lines, fmt.Sprintf("and %d more", len(p.Findings)-maxSlackFinding))
			break
		}
		lines = append(lines, fmt.Sprintf("- %s %s: %s", slackClean(f.Severity, 20), slackClean(f.Detector, 40), slackClean(f.Title, 200)))
	}
	if p.FindingsUnread {
		lines = append(lines, unreadNote)
	}
	return strings.Join(append(lines, slackTests(p)...), "\n")
}

// Close stops accepting work, delivers what is queued for at most five seconds, then stops the delivery goroutines.
func (n *Notifier) Close() {
	if n == nil {
		return
	}
	n.stopOnce.Do(func() { close(n.stop) })
	done := make(chan struct{})
	go func() {
		n.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(drainTimeout):
	}
	n.cancel()
	n.wg.Wait()
}
