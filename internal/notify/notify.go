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
	"github.com/versatile-sh/mitoshi/internal/secret"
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

	TypeHTTP = "http"
)

// Event kinds.
const (
	EventFailure    = "failure"
	EventRegression = "regression"
	EventFinding    = "finding"
	EventTest       = "test"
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

// Spec declares one sink; the address and the secrets live in the variables or the files that it names.
// HTTP is the request of a sink of type http and Extension the extension that brought the sink.
type Spec struct {
	Name          string   `json:"name,omitempty"`
	Type          string   `json:"type"`
	URLEnv        string   `json:"url_env,omitempty"`
	SecretEnv     string   `json:"secret_env,omitempty"`
	TokenEnv      string   `json:"token_env,omitempty"`
	RoutingKeyEnv string   `json:"routing_key_env,omitempty"`
	On            []string `json:"on,omitempty"`
	Repos         []string `json:"repos,omitempty"`

	URLFile        string `json:"url_file,omitempty"`
	SecretFile     string `json:"secret_file,omitempty"`
	TokenFile      string `json:"token_file,omitempty"`
	RoutingKeyFile string `json:"routing_key_file,omitempty"`

	HTTP      *HTTP  `json:"-"`
	Extension string `json:"-"`
}

// Types lists the types of a sink that a configuration may name.
func Types() []string {
	return []string{TypeSlack, TypeTeams, TypeWebhook, TypeGeneric, TypeIncidentIO, TypePagerDuty, TypeOpsgenie}
}

// CheckEvents refuses each of on that is no event a sink can ask for.
func CheckEvents(on []string) error {
	var wrong []error
	for _, o := range on {
		_, _, err := parseOn(o)
		wrong = append(wrong, err)
	}
	return errors.Join(wrong...)
}

// Validate checks the shape of s without reading the environment; a mistake of its address hides none of its events or repositories.
func (s Spec) Validate() error {
	return errors.Join(s.validateAddress(), CheckEvents(s.On), CheckRepos(s.Repos))
}

func (s Spec) validateAddress() error {
	switch s.Type {
	case TypeWebhook, TypeSlack, TypeTeams, TypeGeneric, TypeIncidentIO, TypePagerDuty, TypeOpsgenie:
	default:
		if s.Type != TypeHTTP || s.HTTP == nil {
			return fmt.Errorf("type %q must be webhook, slack, teams, generic, incident_io, pagerduty or opsgenie", s.Type)
		}
	}
	if s.URLFile == "" && (s.URLEnv != "" || !s.urlOptional()) && !envName.MatchString(s.URLEnv) {
		return errors.New("url_env must name an environment variable such as MITOSHI_HOOK_URL, or url_file a file")
	}
	if s.SecretEnv != "" || s.SecretFile != "" {
		if s.Type != TypeWebhook {
			return errors.New("secret_env only applies to webhook sinks")
		}
	}
	for _, r := range []struct {
		key string
		ref secret.Ref
	}{{"url", s.url()}, {"secret", secret.Ref{Env: s.SecretEnv, File: s.SecretFile}}, {"token", s.token()}, {"routing_key", s.routingKey()}} {
		if err := r.ref.Check(r.key); err != nil {
			return err
		}
	}
	if err := s.validateCredentials(); err != nil {
		return err
	}
	if s.HTTP != nil {
		return s.HTTP.validate()
	}
	return nil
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
	Happened string `json:"happened,omitempty"`
	Place    string `json:"place,omitempty"`
	Target   string `json:"target"`
}

func infoOf(f model.Finding) FindingInfo {
	return FindingInfo{ID: f.ID, Detector: f.Detector, Severity: f.Severity, Title: f.Title, Happened: f.Happened, Place: detect.Place(f), Target: f.Target}
}

func (f FindingInfo) said() (what, happened string) {
	what = f.Title
	if f.Place != "" {
		what += ": " + f.Place
	}
	if detect.DescribeOne(f.Detector).Category == detect.CategoryFailures {
		return what, ""
	}
	return what, f.Happened
}

func (f FindingInfo) line() string {
	what, happened := f.said()
	return strings.TrimSpace(strings.TrimSuffix(what, ".") + ". " + happened)
}

// Payload is the JSON body of a webhook or generic delivery. FindingsUnread says no detector looked at the run, so Findings is empty for want of data.
// BrokenTests, FlakyRate and Followed come only with their own event.
type Payload struct {
	Schema         string        `json:"schema"`
	Event          string        `json:"event"`
	SentAt         time.Time     `json:"sent_at"`
	Run            RunInfo       `json:"run"`
	Findings       []FindingInfo `json:"findings"`
	FindingsUnread bool          `json:"findings_unread,omitempty"`
	BrokenTests    *BrokenTests  `json:"broken_tests,omitempty"`
	FlakyRate      *FlakyRate    `json:"flaky_rate,omitempty"`
	Followed       *FollowedRun  `json:"followed,omitempty"`
}

const (
	maxFindings     = 20
	requestTimeout  = 10 * time.Second
	clientTimeout   = 10 * time.Second
	maxBackoff      = 30 * time.Second
	drainTimeout    = 5 * time.Second
	errorBodyCap    = 4096
	maxSlackFinding = 5
	maxSlackLine    = 500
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

// Options tune a Notifier; the zero value is production behaviour. OnDelivery hears of every message, delivered or not, and must not block.
type Options struct {
	Getenv   func(string) string
	Client   *http.Client
	Now      func() time.Time
	Sleep    func(ctx context.Context, d time.Duration) error
	Logger   *slog.Logger
	Backoff  time.Duration
	Attempts int
	Queue    int

	OnDelivery func(Delivery)
}

type job struct {
	key     string
	kind    string
	payload Payload
	alert   alert
}

// Notifier fans completed runs out to its sinks; Observe never blocks and never fails.
type Notifier struct {
	opt  Options
	ctx  context.Context
	list sync.RWMutex

	sinks []*sink

	mu    sync.Mutex
	seen  map[string]struct{}
	order []string
	log   []Delivery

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
			Transport:     ownConnections(),
		}
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	n := &Notifier{opt: o, seen: map[string]struct{}{}, stop: make(chan struct{})}
	n.ctx, n.cancel = context.WithCancel(ctx)
	if err := n.Reconfigure(specs); err != nil {
		n.cancel()
		return nil, err
	}
	return n, nil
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

func inWords(r model.Run) model.Run {
	r.Workflow, r.Title = model.WorkflowInWords(r.Workflow), model.TitleOf(r.Title)
	return r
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
		p.Findings = append(p.Findings, infoOf(f))
	}
	return p
}

// Wants reports whether a sink needs what the detectors say of run: any completed run for a regression or finding sink, a failed one for a failure sink.
func (n *Notifier) Wants(run model.Run) bool {
	if n == nil || run.Status != model.StatusCompleted {
		return false
	}
	n.list.RLock()
	defer n.list.RUnlock()
	for _, s := range n.sinks {
		if !s.spec.Takes(run.Repo) {
			continue
		}
		for kind := range s.kinds {
			if s.hears(kind, run) && (kind == EventRegression || kind == EventFinding || kind == EventFailure && failed(run)) {
				return true
			}
		}
	}
	return false
}

func failed(run model.Run) bool {
	return run.Conclusion == model.ConclusionFailure || run.Conclusion == model.ConclusionTimedOut
}

// Observe queues the notifications a view raises; only a run that completed after the sink was there can raise one, and each (run, event, sink) is sent once.
func (n *Notifier) Observe(v model.RunView) {
	if n == nil || v.Run.Status != model.StatusCompleted {
		return
	}
	v.Run = inWords(v.Run)
	now := n.opt.Now()
	n.list.RLock()
	defer n.list.RUnlock()
	for _, s := range n.sinks {
		if !s.spec.Takes(v.Run.Repo) {
			continue
		}
		if s.incident() {
			if s.hearsAny(v.Run) {
				n.enqueueAll(s, n.incidentJobs(s, v, now, false))
			}
			continue
		}
		for kind, sev := range s.kinds {
			fs, ok := raised(kind, sev, v)
			if !ok || !s.hears(kind, v.Run) {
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
		n.dropped(s, j, event)
	}
}

// Send delivers the notifications v raises to every sink before it returns, for a one-off analysis of a finished run; failures are logged, never returned.
// It cannot know which alerts are open, so a run that passed closes the failure alert of its workflow in each incident tool that hears of failures.
func (n *Notifier) Send(ctx context.Context, v model.RunView) {
	if n == nil {
		return
	}
	v.Run = inWords(v.Run)
	now := n.opt.Now()
	for _, s := range n.current() {
		if !s.spec.Takes(v.Run.Repo) {
			continue
		}
		if s.incident() {
			for _, j := range n.incidentJobs(s, v, now, true) {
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

// Raises counts the specs that Send would tell about v; it reads no secret.
func Raises(specs []Spec, v model.RunView) int {
	told := 0
	for i, sp := range specs {
		if sp.Takes(v.Run.Repo) && newSink(i, sp, Options{}).raises(v) {
			told++
		}
	}
	return told
}

func (s *sink) raises(v model.RunView) bool {
	if s.closesFailure(v.Run) {
		return true
	}
	for kind, sev := range s.kinds {
		if _, ok := raised(kind, sev, v); ok {
			return true
		}
	}
	return false
}

func eventName(kind, sev string) string {
	if kind == EventFinding {
		return kind + ":" + sev
	}
	return kind
}

func jobKey(s *sink, v model.RunView, kind, sev string) string {
	return fmt.Sprintf("%s|%s|%d|%d|%s", s.id, v.Run.Repo, v.Run.ID, v.Run.Attempt, eventName(kind, sev))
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

func ownConnections() http.RoundTripper {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		return t.Clone()
	}
	return nil
}

func (n *Notifier) deliverOne(ctx context.Context, s *sink, j job) {
	if err := n.send(ctx, s, j); err != nil && ctx.Err() == nil {
		if j.alert.key == "" {
			n.forget(j.key)
		}
		n.opt.Logger.WarnContext(ctx, "notification not delivered", "sink", s.name, "event", j.kind, "error", err.Error())
	}
}

func deliveryBody(s *sink, c credentials, j job) ([]byte, error) {
	switch {
	case s.incident():
		return incidentBody(s.spec.Type, c.route, j), nil
	case s.spec.Type == TypeSlack:
		return json.Marshal(map[string]string{"text": slackText(j.payload)})
	case s.spec.Type == TypeTeams:
		return teamsBody(j.payload)
	case s.spec.HTTP != nil && s.spec.HTTP.Body != nil:
		return s.spec.HTTP.Body(j.payload)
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
	_, err := n.try(ctx, s, j, n.opt.Attempts)
	return err
}

func (n *Notifier) try(ctx context.Context, s *sink, j job, attempts int) (Delivery, error) {
	began := n.opt.Now()
	var a answer
	tries := 0
	c, err := s.spec.credentials(n.opt.Getenv)
	if err != nil {
		err = fmt.Errorf("%w: %w", ErrUnusable, err)
	} else {
		var body []byte
		if body, err = deliveryBody(s, c, j); err != nil {
			err = fmt.Errorf("%w: %w", ErrBody, err)
		} else {
			a, tries, err = n.attempts(ctx, s, c, j, body, attempts)
		}
	}
	return n.record(s, j, a.status, tries, n.opt.Now().Sub(began), err), err
}

type answer struct {
	status int
	after  time.Duration
}

func (n *Notifier) attempts(ctx context.Context, s *sink, c credentials, j job, body []byte, most int) (answer, int, error) {
	delivery := sha256.Sum256([]byte(j.key))
	wait := n.opt.Backoff
	for attempt := 1; ; attempt++ {
		a, err := n.post(ctx, s, c, j, body, hex.EncodeToString(delivery[:8]))
		if err == nil || !retryable(err) || attempt >= most || ctx.Err() != nil {
			return a, attempt, err
		}
		if n.opt.Sleep(ctx, min(max(wait, a.after), maxBackoff)) != nil {
			return a, attempt, err
		}
		wait *= 2
	}
}

func (n *Notifier) post(ctx context.Context, s *sink, c credentials, j job, body []byte, delivery string) (answer, error) {
	rctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	method := http.MethodPost
	if s.spec.HTTP != nil && s.spec.HTTP.Method != "" {
		method = s.spec.HTTP.Method
	}
	req, err := http.NewRequestWithContext(rctx, method, c.target(s.spec.Type, j), bytes.NewReader(body))
	if err != nil {
		return answer{}, fmt.Errorf("%w: request could not be built", errNotRetryable)
	}
	req.Header.Set("Content-Type", contentJSON)
	req.Header.Set("User-Agent", "mitoshi")
	if s.spec.Type == TypeWebhook || s.spec.Type == TypeGeneric {
		req.Header.Set(HeaderEvent, j.kind)
		req.Header.Set(HeaderDelivery, delivery)
	}
	for k, v := range c.headers {
		req.Header[k] = v
	}
	if c.secret != nil {
		ts := strconv.FormatInt(n.opt.Now().Unix(), 10)
		req.Header.Set(HeaderTimestamp, ts)
		req.Header.Set(HeaderSignature, Sign(c.secret, ts, body))
	}
	resp, err := n.opt.Client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return answer{}, fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, errorBodyCap))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return answer{status: resp.StatusCode}, nil
	}
	return answer{resp.StatusCode, httpretry.After(resp.Header, n.opt.Now())}, httpStatusError{resp.StatusCode}
}

var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func slackClean(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	s = textx.Clip(s, max)
	return slackEscaper.Replace(s)
}

func slackText(p Payload) string {
	switch {
	case p.Event == EventTest:
		return testNote
	case p.Followed != nil:
		return slackEnd(p)
	}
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
		lines = append(lines, fmt.Sprintf("- %s %s: %s", slackClean(f.Severity, 20), slackClean(f.Detector, 40), slackClean(f.line(), maxSlackLine)))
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
