package httpx

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
)

const (
	// RequestPatience is how long a request may take on a route that has no time of its own.
	RequestPatience = 28 * time.Second
	// Endless is the time of a route that stays open, like a live stream.
	Endless time.Duration = -1

	answerPatience = 30 * time.Second
	againInS       = 5
)

type overtime time.Duration

func (o overtime) String() string {
	d := time.Duration(o)
	if d >= time.Minute && d%time.Minute == 0 {
		return strconv.Itoa(int(d/time.Minute)) + " minutes"
	}
	return strconv.Itoa(int(d/time.Second)) + " seconds"
}

// Error says how long the request had.
func (o overtime) Error() string { return "the request did not finish within " + o.String() }

// Unwrap makes the end of the time look like a caller that left, so that no other system is blamed for it.
func (overtime) Unwrap() error { return context.Canceled }

type spanKey struct{}

type span struct {
	ends  time.Time
	limit time.Duration
}

func spanOf(limit time.Duration) span { return span{ends: time.Now().Add(limit), limit: limit} }

func (s span) bind(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, end := context.WithCancelCause(context.WithValue(parent, spanKey{}, s))
	timer := time.AfterFunc(time.Until(s.ends), func() { end(overtime(s.limit)) })
	return ctx, func() {
		timer.Stop()
		end(nil)
	}
}

func overdue(ctx context.Context) (overtime, bool) {
	s, ok := ctx.Value(spanKey{}).(span)
	return overtime(s.limit), ok && !time.Now().Before(s.ends)
}

// Overdue reports whether the time of the request is over.
func Overdue(ctx context.Context) bool {
	_, over := overdue(ctx)
	return over
}

// Ended names why a request ended early in place of err, which only says that its context is over.
func Ended(ctx context.Context, err error) error {
	if why := context.Cause(ctx); why != nil && errors.Is(err, context.Canceled) {
		return why
	}
	return err
}

func lateFailure(r *http.Request, status int) (overtime, bool) {
	o, over := overdue(r.Context())
	return o, over && status >= http.StatusInternalServerError
}

func reads(r *http.Request) bool { return r.Method == http.MethodGet || r.Method == http.MethodHead }

func overdueDetail(r *http.Request, o overtime) string {
	if reads(r) {
		return "the answer was not ready within " + o.String()
	}
	return "this did not finish within " + o.String() + "; part of it may have happened, so look before you repeat it"
}

// Finish returns a context that goes on when the caller leaves and still ends when the time of the request is over.
func Finish(ctx context.Context) (context.Context, context.CancelFunc) {
	s, ok := ctx.Value(spanKey{}).(span)
	if !ok {
		s = spanOf(RequestPatience)
	}
	return s.bind(context.WithoutCancel(ctx))
}

func within(limit time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := spanOf(limit)
		if limit > RequestPatience {
			_ = http.NewResponseController(w).SetWriteDeadline(s.ends.Add(answerPatience))
		}
		ctx, done := s.bind(r.Context())
		defer done()
		r = r.WithContext(ctx)
		if reads(r) {
			w = &punctual{ResponseWriter: w, r: r}
		}
		next.ServeHTTP(w, r)
	})
}

var ofTheAnswer = []string{"Accept-Ranges", "Content-Disposition", "Content-Encoding", "Content-Length", "Content-Range", "Etag", "Last-Modified"}

type punctual struct {
	http.ResponseWriter
	r           *http.Request
	begun, late bool
}

func (p *punctual) WriteHeader(code int) {
	if p.late {
		return
	}
	if first := !p.begun && code >= http.StatusOK; first {
		p.begun = true
		if p.late = code < http.StatusMultipleChoices && Overdue(p.r.Context()); p.late {
			for _, name := range ofTheAnswer {
				p.Header().Del(name)
			}
			p.Header().Set("Cache-Control", "no-store")
			WriteProblem(p.ResponseWriter, p.r, http.StatusGatewayTimeout, "")
			return
		}
	}
	p.ResponseWriter.WriteHeader(code)
}

func (p *punctual) Write(b []byte) (int, error) {
	if !p.begun {
		p.WriteHeader(http.StatusOK)
	}
	if p.late {
		return len(b), nil
	}
	return p.ResponseWriter.Write(b)
}

func (p *punctual) Unwrap() http.ResponseWriter { return p.ResponseWriter }

type timed struct {
	next Router
	own  map[string]time.Duration
}

// Timed returns a router on next that ends the context of a request when its time is over: the one of its pattern in own, else RequestPatience.
// An answer to a read that begins after that says so instead of what it holds, because what was still being read is missing in it.
func Timed(next Router, own map[string]time.Duration) Router { return timed{next: next, own: own} }

func (t timed) Handle(pattern string, h http.Handler) {
	if limit := cmp.Or(t.own[pattern], RequestPatience); limit != Endless {
		h = within(limit, h)
	}
	t.next.Handle(pattern, h)
}

func (t timed) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	t.Handle(pattern, http.HandlerFunc(h))
}
