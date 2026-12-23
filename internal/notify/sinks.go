package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/secret"
)

const maxHeaders = 20

// HTTP is the request of a sink of type http. Digest tells one version of it from the next, and a nil Body sends the Payload.
type HTTP struct {
	Digest  string
	Method  string
	Headers []Header
	Body    func(Payload) ([]byte, error)
}

// Header is one header of an HTTP sink: Prefix and then Value, or what the variable or the file holds.
type Header struct {
	Name, Prefix, Value string
	Env, File           string
}

func (h Header) ref() secret.Ref { return secret.Ref{Env: h.Env, File: h.File} }

var ownHeaders = []string{"Host", "Content-Length", "Transfer-Encoding", "Connection", "Upgrade", "Te", "Trailer", "Keep-Alive", "Proxy-Authorization", "Proxy-Connection"}

func (h *HTTP) validate() error {
	switch h.Method {
	case "", http.MethodPost, http.MethodPut, http.MethodPatch:
	default:
		return errors.New("method must be POST, PUT or PATCH")
	}
	if len(h.Headers) > maxHeaders {
		return fmt.Errorf("headers holds %d entries, at most %d", len(h.Headers), maxHeaders)
	}
	for _, x := range h.Headers {
		if x.Name == "" || len(x.Name) > 100 || strings.Trim(x.Name, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") != "" || slices.Contains(ownHeaders, http.CanonicalHeaderKey(x.Name)) {
			return fmt.Errorf("header %q cannot be set", x.Name)
		}
		if x.Value != "" && x.ref().Set() {
			return fmt.Errorf("header %s: use value, env or file, not two of them", x.Name)
		}
		if !plainHeader(x.Prefix + x.Value) {
			return fmt.Errorf("header %s must be one line of text", x.Name)
		}
		if err := x.ref().Check("header " + x.Name); err != nil {
			return err
		}
	}
	return nil
}

func plainHeader(v string) bool {
	return len(v) <= 8<<10 && !strings.ContainsFunc(v, func(r rune) bool { return r < ' ' && r != '\t' || r == 0x7f })
}

func (s Spec) url() secret.Ref   { return secret.Ref{Env: s.URLEnv, File: s.URLFile} }
func (s Spec) token() secret.Ref { return secret.Ref{Env: s.TokenEnv, File: s.TokenFile} }
func (s Spec) routingKey() secret.Ref {
	return secret.Ref{Env: s.RoutingKeyEnv, File: s.RoutingKeyFile}
}

// ErrUnsigned means that a webhook has no secret to sign its messages with.
var ErrUnsigned = errors.New("webhook sinks are signed")

func (s Spec) signingSecret() secret.Ref {
	if s.SecretEnv == "" && s.SecretFile == "" && s.URLEnv != "" {
		return secret.Ref{Env: s.URLEnv + "_SECRET"}
	}
	return secret.Ref{Env: s.SecretEnv, File: s.SecretFile}
}

// In returns s with its relative files resolved from dir.
func (s Spec) In(dir string) Spec {
	for _, f := range []*string{&s.URLFile, &s.SecretFile, &s.TokenFile, &s.RoutingKeyFile} {
		*f = secret.Resolve(dir, *f)
	}
	return s
}

// Label is the name of the sink at position i of its list, which counts from zero.
func (s Spec) Label(i int) string {
	if s.Name != "" {
		return s.Name
	}
	return s.Type + "-" + strconv.Itoa(i+1)
}

func (s Spec) same(o Spec) bool {
	a, b := s, o
	a.On, b.On, a.Repos, b.Repos, a.HTTP, b.HTTP = nil, nil, nil, nil, nil, nil
	return a.key() == b.key() && slices.Equal(s.On, o.On) && slices.Equal(s.Repos, o.Repos) && (s.HTTP == nil) == (o.HTTP == nil) && (s.HTTP == nil || s.HTTP.Digest == o.HTTP.Digest)
}

func (s Spec) key() [11]string {
	return [11]string{s.Type, s.Name, s.Extension, s.URLEnv, s.URLFile, s.SecretEnv, s.SecretFile, s.TokenEnv, s.TokenFile, s.RoutingKeyEnv, s.RoutingKeyFile}
}

type credentials struct {
	url     string
	route   string
	secret  []byte
	headers http.Header
}

func (s Spec) credentials(getenv func(string) string) (credentials, error) {
	c := credentials{headers: http.Header{}}
	var err error
	if c.url, err = s.address(getenv); err != nil {
		return c, err
	}
	if s.url().Set() {
		if err := s.checkURL(c.url); err != nil {
			return c, fmt.Errorf("%s: %w", s.url().Name(), err)
		}
	}
	switch s.Type {
	case TypeWebhook:
		ref := s.signingSecret()
		if !ref.Set() {
			return c, fmt.Errorf("%w; name the secret with secret_env or secret_file", ErrUnsigned)
		}
		v, err := ref.Read(getenv)
		if err != nil {
			return c, fmt.Errorf("%w; set the secret in %s", ErrUnsigned, ref.Name())
		}
		c.secret = []byte(v)
	case TypePagerDuty:
		if c.route, err = s.routingKey().Read(getenv); err != nil {
			return c, err
		}
	case TypeIncidentIO, TypeOpsgenie:
		v, err := s.token().Read(getenv)
		if err != nil {
			return c, err
		}
		scheme := "Bearer "
		if s.Type == TypeOpsgenie {
			scheme = "GenieKey "
		}
		c.headers.Set("Authorization", scheme+v)
	}
	if s.HTTP == nil {
		return c, nil
	}
	for _, h := range s.HTTP.Headers {
		v := h.Value
		if h.ref().Set() {
			if v, err = h.ref().Read(getenv); err != nil {
				return c, err
			}
			if !plainHeader(v) {
				return c, fmt.Errorf("%s does not hold one line of text", h.ref().Name())
			}
		}
		c.headers.Set(h.Name, h.Prefix+v)
	}
	return c, nil
}

// Ready reports whether every variable and file that s names holds a usable value now.
func (s Spec) Ready(getenv func(string) string) error {
	_, err := s.credentials(getenv)
	return err
}

type sinkState struct {
	open  map[string]openAlert
	green map[string]time.Time
	tests map[string]map[string]time.Time
}

type sink struct {
	*sinkState

	spec  Spec
	name  string
	id    string
	kinds map[string]string
	since map[string]time.Time
	queue chan job

	gone   chan struct{}
	after  <-chan struct{}
	done   chan struct{}
	cancel context.CancelFunc
}

type hearing func(kind string, run model.Run) bool

func always(string, model.Run) bool { return true }

func (s *sink) hears(kind string, run model.Run) bool { return !completedAt(run).Before(s.since[kind]) }

func (s *sink) hearsAny(run model.Run) bool {
	for kind := range s.kinds {
		if s.hears(kind, run) {
			return true
		}
	}
	return false
}

func newSink(i int, sp Spec, o Options) *sink {
	s := &sink{
		spec: sp, name: sp.Label(i), kinds: map[string]string{}, since: map[string]time.Time{}, queue: make(chan job, o.Queue), gone: make(chan struct{}), done: make(chan struct{}),
		sinkState: &sinkState{open: map[string]openAlert{}, green: map[string]time.Time{}, tests: map[string]map[string]time.Time{}},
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
	return s
}

// SinkError says which sink of a list cannot be used; Index counts from zero.
type SinkError struct {
	Index int
	Err   error
}

// Error is the reason, which names the sink.
func (e *SinkError) Error() string { return e.Err.Error() }

// Unwrap returns the reason.
func (e *SinkError) Unwrap() error { return e.Err }

// Reconfigure replaces the sinks while the notifier runs; when one of specs is not usable nothing changes.
func (n *Notifier) Reconfigure(specs []Spec) error {
	put, err := n.Prepare(specs)
	if err == nil {
		put()
	}
	return err
}

// Prepare checks specs, with what each new one names, and returns the function that puts them to work. A sink that did not change keeps its queue; one that did
// keeps its open alerts and hears of what it did not ask for before only from then on; one that is gone has five seconds to deliver what it was given.
func (n *Notifier) Prepare(specs []Spec) (put func(), err error) {
	next, known := make([]*sink, 0, len(specs)), n.current()
	for i, sp := range specs {
		if err := sp.Validate(); err != nil {
			return nil, &SinkError{i, fmt.Errorf("sink %d: %w", i+1, err)}
		}
		if sp.Extension == "" && !slices.ContainsFunc(known, func(s *sink) bool { return s.spec.same(sp) }) {
			if err := sp.Ready(n.opt.Getenv); err != nil {
				return nil, &SinkError{i, fmt.Errorf("sink %s: %w", sp.Label(i), err)}
			}
		}
		next = append(next, newSink(i, sp, n.opt))
	}
	return func() { n.swap(next) }, nil
}

func (n *Notifier) swap(next []*sink) {
	n.list.Lock()
	defer n.list.Unlock()
	now, left := n.opt.Now(), slices.Clone(n.sinks)
	take := func(is func(*sink) bool) *sink {
		i := slices.IndexFunc(left, is)
		if i < 0 {
			return nil
		}
		s := left[i]
		left = slices.Delete(left, i, i+1)
		return s
	}
	kept := map[*sink]bool{}
	for i, s := range next {
		if o := take(func(o *sink) bool { return o.name == s.name && o.spec.same(s.spec) }); o != nil {
			next[i], kept[o] = o, true
		}
	}
	var replaced []*sink
	heir := func(is func(o, s *sink) bool) {
		for _, s := range next {
			if kept[s] || s.after != nil {
				continue
			}
			if o := take(func(o *sink) bool { return is(o, s) }); o != nil {
				s.inherit(o, now)
				replaced = append(replaced, o)
			}
		}
	}
	heir(func(o, s *sink) bool { return o.spec.same(s.spec) })
	heir(func(o, s *sink) bool { return o.name == s.name && o.spec.Type == s.spec.Type })
	ids := map[string]bool{}
	for _, s := range next {
		ids[s.id] = true
	}
	for _, s := range next {
		if s.id != "" {
			continue
		}
		s.id = s.name
		for i := 2; ids[s.id]; i++ {
			s.id = s.name + "#" + strconv.Itoa(i)
		}
		ids[s.id] = true
		for kind := range s.kinds {
			s.since[kind] = now
		}
	}
	n.sinks = next
	for _, o := range append(left, replaced...) {
		close(o.gone)
		time.AfterFunc(drainTimeout, o.cancel)
	}
	for _, s := range next {
		if !kept[s] {
			ctx, cancel := context.WithCancel(n.ctx)
			s.cancel = cancel
			n.wg.Go(func() { n.deliver(ctx, s) })
		}
	}
}

func (s *sink) inherit(o *sink, now time.Time) {
	s.id, s.sinkState, s.after = o.id, o.sinkState, o.done
	for kind, limit := range s.kinds {
		s.since[kind] = now
		if was, ok := o.kinds[kind]; ok && slices.Equal(o.spec.Repos, s.spec.Repos) && !wider(kind, limit, was) {
			s.since[kind] = o.since[kind]
		}
	}
}

func (n *Notifier) current() []*sink {
	n.list.RLock()
	defer n.list.RUnlock()
	return n.sinks
}

func (n *Notifier) deliver(ctx context.Context, s *sink) {
	defer close(s.done)
	defer s.cancel()
	if s.after != nil {
		select {
		case <-s.after:
		case <-ctx.Done():
			return
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.stop:
			n.drain(ctx, s)
			return
		case <-s.gone:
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

func (c credentials) target(typ string, j job) string {
	if typ == TypeOpsgenie && j.alert.resolve {
		return strings.TrimRight(c.url, "/") + "/" + url.PathEscape(j.alert.key) + "/close?identifierType=alias"
	}
	return c.url
}
