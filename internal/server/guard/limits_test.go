package guard

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auditlog"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type limited struct {
	t       *testing.T
	now     time.Time
	metrics *obs.Metrics
	h       http.Handler
	inside  chan struct{}
	release chan struct{}
}

func newLimited(t *testing.T, limits Limits) *limited {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	l := &limited{t: t, now: time.Unix(1_700_000_000, 0), metrics: obs.NewMetrics(), inside: make(chan struct{}), release: make(chan struct{})}
	now := func() time.Time { return l.now }
	g := New(Config{
		Auth: &auth.Auth{}, Metrics: l.metrics, Limits: limits, Now: now,
		Audit: &auditlog.Writer{Store: st, Now: now, Metrics: l.metrics, DenyLimiter: httpx.NewLimiter(1, 30, now)},
	})
	l.h = g.LimitRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			l.inside <- struct{}{}
			<-l.release
		}
	}))
	return l
}

func (l *limited) ask(path, address, session string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.RemoteAddr = address + ":4000"
	if session != "" {
		r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: session})
	}
	rec := httptest.NewRecorder()
	l.h.ServeHTTP(rec, r)
	return rec
}

func (l *limited) want(rec *httptest.ResponseRecorder, code int, why string) {
	l.t.Helper()
	if rec.Code != code {
		l.t.Fatalf("answered %d, want %d", rec.Code, code)
	}
	if code != http.StatusOK && rec.Header().Get("Retry-After") != "1" {
		l.t.Fatalf("no Retry-After: %v", rec.Header())
	}
	if why == "" {
		return
	}
	var text strings.Builder
	l.metrics.Write(&text, 0)
	if !strings.Contains(text.String(), `mitoshi_requests_refused_total{reason="`+why+`"}`) {
		l.t.Fatalf("the refusal %q was not counted", why)
	}
}

func (l *limited) hold(address, session string) {
	go l.ask("/slow", address, session)
	<-l.inside
}

func TestOneCallerDoesNotSpendWhatOthersHave(t *testing.T) {
	t.Parallel()
	l := newLimited(t, Limits{AddressRate: 1, AddressBurst: 100, CallerRate: 1, CallerBurst: 3, CallerAtOnce: 9, AddressAtOnce: 9, AtOnce: 99})
	for range 3 {
		l.want(l.ask("/", "10.0.0.1", "alice"), http.StatusOK, "")
	}
	for range 9 {
		l.want(l.ask("/api/ingest", "10.0.0.1", "alice"), http.StatusOK, "")
	}
	l.want(l.ask("/", "10.0.0.1", "alice"), http.StatusTooManyRequests, refusedCaller)
	l.want(l.ask("/", "10.0.0.2", "alice"), http.StatusTooManyRequests, refusedCaller)
	l.want(l.ask("/", "10.0.0.1", "bob"), http.StatusOK, "")
	l.now = l.now.Add(time.Second)
	l.want(l.ask("/", "10.0.0.1", "alice"), http.StatusOK, "")
}

func TestAnInventedSessionDoesNotGetPastTheLimitOfItsAddress(t *testing.T) {
	t.Parallel()
	l := newLimited(t, Limits{AddressRate: 1, AddressBurst: 5, CallerRate: 1, CallerBurst: 3, CallerAtOnce: 9, AddressAtOnce: 9, AtOnce: 99})
	for i := range 5 {
		l.want(l.ask("/", "10.0.0.1", strings.Repeat("x", i+1)), http.StatusOK, "")
	}
	l.want(l.ask("/", "10.0.0.1", "one-more"), http.StatusTooManyRequests, refusedAddress)
	l.want(l.ask("/", "10.0.0.2", ""), http.StatusOK, "")
	for _, path := range []string{"/healthz", "/readyz"} {
		l.want(l.ask(path, "10.0.0.1", ""), http.StatusOK, "")
	}
}

func TestHowMuchIsAnsweredAtOnceHasAnEnd(t *testing.T) {
	t.Parallel()
	l := newLimited(t, Limits{AddressRate: 1, AddressBurst: 1e6, CallerRate: 1, CallerBurst: 1e6, CallerAtOnce: 2, AddressAtOnce: 3, AtOnce: 4})
	l.hold("10.0.0.1", "alice")
	l.hold("10.0.0.1", "alice")
	l.want(l.ask("/", "10.0.0.1", "alice"), http.StatusTooManyRequests, refusedCallerAtOnce)
	l.want(l.ask("/", "10.0.0.9", "alice"), http.StatusTooManyRequests, refusedCallerAtOnce)
	l.hold("10.0.0.1", "invented")
	l.want(l.ask("/", "10.0.0.1", "invented-again"), http.StatusTooManyRequests, refusedAddressAtOnce)
	l.want(l.ask("/", "10.0.0.1", ""), http.StatusTooManyRequests, refusedAddressAtOnce)
	l.hold("10.0.0.2", "bob")
	l.want(l.ask("/", "10.0.0.3", "carol"), http.StatusServiceUnavailable, refusedBusy)
	for _, path := range []string{"/healthz", "/readyz"} {
		l.want(l.ask(path, "10.0.0.3", ""), http.StatusOK, "")
	}
	for range 4 {
		l.release <- struct{}{}
	}
	deadline := time.Now().Add(5 * time.Second)
	for l.ask("/", "10.0.0.1", "alice").Code != http.StatusOK || l.ask("/", "10.0.0.3", "carol").Code != http.StatusOK {
		if time.Now().After(deadline) {
			t.Fatal("a place was not given back")
		}
		time.Sleep(time.Millisecond)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { return len(p), nil }

func TestEveryBodyHasAnEnd(t *testing.T) {
	t.Parallel()
	var read error
	h := New(Config{AuthLimit: httpx.NewLimiter(1, 1e6, time.Now)}).LimitAuth(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, read = io.Copy(io.Discard, r.Body)
	}))
	for _, c := range []struct {
		method, path string
		most         int64
	}{
		{http.MethodGet, "/api/runs", MaxRequestBody},
		{http.MethodPost, "/api/settings", MaxRequestBody},
		{http.MethodPost, "/api/admin/tokens", MaxRequestBody},
		{http.MethodPost, "/auth/device/start", MaxRequestBody},
		{http.MethodPost, "/not/a/route", MaxRequestBody},
		{http.MethodPost, "/api/ingest", MaxAnyBody},
		{http.MethodPost, "/api/webhook", MaxAnyBody},
		{http.MethodPatch, "/scim/v2/Users/1", MaxAnyBody},
	} {
		read = nil
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, zeros{}))
		var tooLarge *http.MaxBytesError
		if !errors.As(read, &tooLarge) || tooLarge.Limit != c.most {
			t.Errorf("%s %s: %v, want an end at %d bytes", c.method, c.path, read, c.most)
		}
	}
}
