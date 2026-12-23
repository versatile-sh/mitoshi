package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestARequestEndsWhenItsTimeIsOver(t *testing.T) {
	t.Parallel()
	fails := func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		if !errors.Is(r.Context().Err(), context.Canceled) || !errors.Is(context.Cause(r.Context()), context.Canceled) {
			t.Errorf("the end of the time looks like %v because of %v, want what a caller who leaves looks like", r.Context().Err(), context.Cause(r.Context()))
		}
		WriteProblem(w, r, http.StatusBadGateway, "run unavailable")
	}
	diagnoses := func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		DiagProblem(w, r, http.StatusBadGateway, model.CodeUpstreamUnavailable, "Log unavailable", "GitHub did not return the log", 0)
	}
	hides := func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		WriteProblem(w, r, http.StatusNotFound, "not found")
	}
	waits := func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		w.Header().Set("Retry-After", "1")
		WriteProblem(w, r, http.StatusServiceUnavailable, "try again")
	}
	lives := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			t.Error("a route without an end was ended")
		case <-time.After(time.Hour):
			WriteProblem(w, r, http.StatusBadGateway, "gone")
		}
	}
	for _, tc := range []struct {
		pattern      string
		serve        http.HandlerFunc
		takes        time.Duration
		status       int
		code, detail string
		again        string
	}{
		{"GET /page", fails, 28 * time.Second, http.StatusGatewayTimeout, model.CodeTimedOut, "the answer was not ready within 28 seconds", "5"},
		{"POST /change", fails, 28 * time.Second, http.StatusGatewayTimeout, model.CodeTimedOut, "this did not finish within 28 seconds; part of it may have happened, so look before you repeat it", ""},
		{"DELETE /change", waits, 28 * time.Second, http.StatusGatewayTimeout, model.CodeTimedOut, "this did not finish within 28 seconds; part of it may have happened, so look before you repeat it", ""},
		{"GET /video", fails, 10 * time.Minute, http.StatusGatewayTimeout, model.CodeTimedOut, "the answer was not ready within 10 minutes", "5"},
		{"GET /log", diagnoses, 28 * time.Second, http.StatusGatewayTimeout, model.CodeTimedOut, "the answer was not ready within 28 seconds", "5"},
		{"GET /secret", hides, 28 * time.Second, http.StatusNotFound, model.CodeNotFound, "not found", ""},
		{"GET /live", lives, time.Hour, http.StatusBadGateway, model.CodeUpstreamUnavailable, "gone", ""},
	} {
		synctest.Test(t, func(t *testing.T) {
			mux := http.NewServeMux()
			Timed(mux, map[string]time.Duration{"GET /video": 10 * time.Minute, "GET /live": Endless}).HandleFunc(tc.pattern, tc.serve)
			method, path, _ := strings.Cut(tc.pattern, " ")
			rec, start := httptest.NewRecorder(), time.Now()
			mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
			var p model.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatalf("%s: %v in %s", tc.pattern, err, rec.Body)
			}
			if took := time.Since(start); took != tc.takes || rec.Code != tc.status || p.Status != tc.status || p.Code != tc.code || p.Detail != tc.detail {
				t.Errorf("%s: %d %q %q after %s, want %d %q %q after %s", tc.pattern, rec.Code, p.Code, p.Detail, took, tc.status, tc.code, tc.detail, tc.takes)
			}
			if late := p.Title == "This took too long"; late != (tc.code == model.CodeTimedOut) {
				t.Errorf("%s: the title is %q", tc.pattern, p.Title)
			}
			if got := rec.Header().Get("Retry-After"); got != tc.again || (p.RetryAfterS != 0) != (tc.again != "") {
				t.Errorf("%s: asked again after %q and %d s, want %q", tc.pattern, got, p.RetryAfterS, tc.again)
			}
		})
	}
}

type afterHints struct{ *httptest.ResponseRecorder }

func (a afterHints) WriteHeader(code int) {
	if code >= http.StatusOK {
		a.ResponseRecorder.WriteHeader(code)
	}
}

func TestAReadThatIsLateNeverPassesForTheWholeAnswer(t *testing.T) {
	t.Parallel()
	const whole = `{"runs":[1,2]}`
	answers := func(after time.Duration, write func(w http.ResponseWriter)) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(after)
			for name, v := range map[string]string{"Content-Type": "application/json", "Content-Length": "14", "Content-Encoding": "gzip", "Etag": `"1"`, "Cache-Control": "private, max-age=300", "Content-Disposition": "attachment"} {
				w.Header().Set(name, v)
			}
			write(w)
		}
	}
	says := func(status int) func(w http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, whole)
		}
	}
	for _, tc := range []struct {
		name, method string
		after        time.Duration
		write        func(w http.ResponseWriter)
		status       int
	}{
		{"in time", "GET", 27 * time.Second, says(200), 200},
		{"late", "GET", 28 * time.Second, says(200), 504},
		{"late, without a status of its own", "GET", 28 * time.Second, func(w http.ResponseWriter) { _, _ = io.WriteString(w, whole); _, _ = io.WriteString(w, whole) }, 504},
		{"late, only the head", "HEAD", 28 * time.Second, says(200), 504},
		{"late, a part of a file", "GET", 28 * time.Second, says(206), 504},
		{"late, nothing new", "GET", 28 * time.Second, says(304), 304},
		{"late, elsewhere", "GET", 28 * time.Second, says(303), 303},
		{"late, refused", "GET", 28 * time.Second, says(403), 403},
		{"late, after a hint", "GET", 28 * time.Second, func(w http.ResponseWriter) { w.WriteHeader(103); says(200)(w) }, 504},
		{"a change that is late", "POST", 28 * time.Second, says(201), 201},
		{"begun in time", "GET", 0, func(w http.ResponseWriter) { says(200)(w); time.Sleep(time.Minute); _, _ = io.WriteString(w, whole) }, 200},
	} {
		synctest.Test(t, func(t *testing.T) {
			mux := http.NewServeMux()
			Timed(mux, nil).HandleFunc(tc.method+" /page", answers(tc.after, tc.write))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(afterHints{rec}, httptest.NewRequest(tc.method, "/page", nil))
			if rec.Code != tc.status {
				t.Fatalf("%s: %d %s, want %d", tc.name, rec.Code, rec.Body, tc.status)
			}
			if tc.status != http.StatusGatewayTimeout {
				if !strings.Contains(rec.Body.String(), whole) || rec.Header().Get("Etag") != `"1"` {
					t.Errorf("%s: the answer was changed: %v %s", tc.name, rec.Header(), rec.Body)
				}
				return
			}
			var p model.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Code != model.CodeTimedOut || p.RetryAfterS != 5 {
				t.Errorf("%s: %v in %s", tc.name, err, rec.Body)
			}
			for name, want := range map[string]string{"Content-Type": ProblemType, "Content-Length": "", "Content-Encoding": "", "Etag": "", "Content-Disposition": "", "Cache-Control": "no-store"} {
				if got := rec.Header().Get(name); got != want {
					t.Errorf("%s: %s is %q, want %q", tc.name, name, got, want)
				}
			}
		})
	}
}

type callerKey struct{}

func TestAChangeGoesOnWithoutItsCallerAndStillEnds(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		caller, leave := context.WithCancel(context.WithValue(t.Context(), callerKey{}, "ana"))
		start := time.Now()
		within(time.Minute, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			ctx, done := Finish(r.Context())
			defer done()
			time.Sleep(time.Second)
			leave()
			synctest.Wait()
			if r.Context().Err() == nil || ctx.Err() != nil {
				t.Errorf("after the caller left: request %v, change %v", r.Context().Err(), ctx.Err())
			}
			if ctx.Value(callerKey{}) != "ana" {
				t.Error("the change does not know its caller any more")
			}
			<-ctx.Done()
			if took := time.Since(start); took != time.Minute {
				t.Errorf("the change ended after %s, want the minute of its request", took)
			}
		})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(caller, http.MethodPost, "/", nil))
		start = time.Now()
		ctx, done := Finish(t.Context())
		defer done()
		<-ctx.Done()
		if took := time.Since(start); took != RequestPatience {
			t.Errorf("a change outside a request ended after %s", took)
		}
	})
}

func TestTheLogNamesTheTimeOfARequestThatWasOver(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		late, done := spanOf(RequestPatience).bind(t.Context())
		defer done()
		<-late.Done()
		if got, want := Ended(late, fmt.Errorf("read the run: %w", late.Err())).Error(), "the request did not finish within 28 seconds"; got != want {
			t.Errorf("the log says %q, want %q", got, want)
		}
		refused := errors.New("GitHub answered 502")
		if got := Ended(late, refused); !errors.Is(got, refused) {
			t.Errorf("a failure of another kind became %q", got)
		}
		left, leave := context.WithCancel(t.Context())
		leave()
		if got := Ended(left, left.Err()); !errors.Is(got, context.Canceled) || got.Error() != "context canceled" {
			t.Errorf("a caller who left became %q", got)
		}
	})
}
