package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) model.Problem {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("content type = %q", ct)
	}
	var p model.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return p
}

func TestProblemEnvelopeShape(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	tests := []struct {
		target string
		status int
		code   string
	}{
		{"/api/runs?repo=bad", 400, model.CodeBadRequest},
		{"/api/runs?repo=o/other", 404, model.CodeNotFound},
		{"/api/run?repo=o/r&id=x", 400, model.CodeBadRequest},
		{"/api/unknown", 404, model.CodeNotFound},
	}
	for _, tc := range tests {
		rec := do(s.Handler(), http.MethodGet, tc.target, nil)
		p := decodeProblem(t, rec)
		path := strings.SplitN(tc.target, "?", 2)[0]
		if rec.Code != tc.status || p.Status != tc.status || p.Code != tc.code {
			t.Errorf("%s: code %d problem %+v", tc.target, rec.Code, p)
		}
		if p.Type != model.ProblemTypeBase+tc.code || p.Instance != path || p.Title != http.StatusText(tc.status) || p.Detail == "" {
			t.Errorf("%s: problem %+v", tc.target, p)
		}
		if p.RequestID == "" || p.RequestID != rec.Header().Get("X-Request-Id") {
			t.Errorf("%s: request id %q header %q", tc.target, p.RequestID, rec.Header().Get("X-Request-Id"))
		}
	}
}

func TestRequestIDOnSuccessAndInbound(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	rec := do(s.Handler(), http.MethodGet, "/api/config", nil)
	if rec.Code != 200 || rec.Header().Get("X-Request-Id") == "" {
		t.Fatalf("config: %d id %q", rec.Code, rec.Header().Get("X-Request-Id"))
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["mode"] == nil {
		t.Fatalf("success body wrapped or invalid: %q", rec.Body.String())
	}
	rec = do(s.Handler(), http.MethodGet, "/api/runs?repo=bad", func(r *http.Request) { r.Header.Set("X-Request-Id", "client-req-123") })
	if rec.Header().Get("X-Request-Id") != "client-req-123" || decodeProblem(t, rec).RequestID != "client-req-123" {
		t.Fatalf("inbound id not kept: %q", rec.Header().Get("X-Request-Id"))
	}
	rec = do(s.Handler(), http.MethodGet, "/api/runs?repo=bad", func(r *http.Request) { r.Header.Set("X-Request-Id", "bad id\n") })
	if got := rec.Header().Get("X-Request-Id"); got == "" || strings.ContainsAny(got, " \n") {
		t.Fatalf("unsafe id kept: %q", got)
	}
}

func TestProblemRetryAfter(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	rec.Header().Set("Retry-After", "7")
	httpx.WriteProblem(rec, httptest.NewRequest(http.MethodGet, "/api/x", nil), http.StatusTooManyRequests, "slow down")
	p := decodeProblem(t, rec)
	if p.Code != model.CodeRateLimited || p.RetryAfterS != 7 {
		t.Fatalf("problem = %+v", p)
	}
}

type limitError struct{ reset time.Time }

func (e limitError) Error() string             { return "limited" }
func (e limitError) RateLimitReset() time.Time { return e.reset }

func TestUpstreamProblemMapping(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	now := s.now()
	tests := []struct {
		name   string
		err    error
		status int
		code   string
		retry  int
	}{
		{"rate limit", limitError{now.Add(30 * time.Second)}, 429, model.CodeRateLimited, 30},
		{"missing upstream", &github.APIError{Status: 404, Message: "x"}, 404, model.CodeNotFound, 0},
		{"other", errors.New("boom"), 502, model.CodeUpstreamUnavailable, 0},
	}
	for _, tc := range tests {
		rec := httptest.NewRecorder()
		httpx.UpstreamProblem(s.now, rec, httptest.NewRequest(http.MethodGet, "/api/pr", nil), tc.err, "unavailable")
		p := decodeProblem(t, rec)
		if rec.Code != tc.status || p.Code != tc.code || p.RetryAfterS != tc.retry {
			t.Errorf("%s: %d %+v", tc.name, rec.Code, p)
		}
		if strings.Contains(rec.Body.String(), "boom") {
			t.Errorf("%s: upstream error text leaked", tc.name)
		}
	}
}
