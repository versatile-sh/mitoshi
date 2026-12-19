package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	for _, target := range []string{"/", "/api/config", "/healthz", "/missing.js", "/api/nope"} {
		rec := do(s.Handler(), http.MethodGet, target, nil)
		h := rec.Header()
		if h.Get("Content-Security-Policy") != guard.ContentSecurityPolicy {
			t.Errorf("%s: csp = %q", target, h.Get("Content-Security-Policy"))
		}
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: missing nosniff or referrer policy", target)
		}
		if strings.HasPrefix(target, "/api/") && h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: cache-control = %q", target, h.Get("Cache-Control"))
		}
	}
}

func TestStaticServing(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	tests := []struct {
		name, path, ctype string
		code              int
	}{
		{"root", "/", "text/html; charset=utf-8", 200},
		{"asset js", "/assets/app.js", "text/javascript; charset=utf-8", 200},
		{"asset css", "/assets/a.css", "text/css; charset=utf-8", 200},
		{"spa fallback", "/run/o/r/1", "text/html; charset=utf-8", 200},
		{"missing asset", "/assets/gone.js", "application/problem+json", 404},
		{"unknown api", "/api/unknown", "application/problem+json", 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := do(s.Handler(), http.MethodGet, tc.path, nil)
			if rec.Code != tc.code || rec.Header().Get("Content-Type") != tc.ctype {
				t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
			}
		})
	}
}

func TestStaticETag(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	first := do(s.Handler(), http.MethodGet, "/assets/app.js", nil)
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no etag")
	}
	second := do(s.Handler(), http.MethodGet, "/assets/app.js", func(r *http.Request) { r.Header.Set("If-None-Match", etag) })
	if second.Code != http.StatusNotModified {
		t.Fatalf("code = %d", second.Code)
	}
}

func TestHostHeaderGuard(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{HostPort: "7788"})
	tests := []struct {
		host string
		code int
	}{
		{"127.0.0.1:7788", 200},
		{"localhost:7788", 200},
		{"[::1]:7788", 200},
		{"evil.example:7788", 403},
		{"127.0.0.1:9999", 403},
		{"127.0.0.1", 403},
		{"localhost.evil.example:7788", 403},
	}
	for _, tc := range tests {
		rec := do(s.Handler(), http.MethodGet, "/healthz", func(r *http.Request) { r.Host = tc.host })
		if rec.Code != tc.code {
			t.Errorf("host %q: code %d, want %d", tc.host, rec.Code, tc.code)
		}
	}
}

func TestRunsListFiltersAndLimit(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{ID: 3}, Workflow: "ci", Branch: "main"},
		{RunRef: model.RunRef{ID: 2}, Workflow: "ci", Branch: "dev"},
		{RunRef: model.RunRef{ID: 1}, Workflow: "lint", Branch: "main"},
	}
	s := newTestServer(t, hub, nil, Options{})
	tests := []struct {
		query string
		ids   []int64
	}{
		{"repo=o/r", []int64{3, 2, 1}},
		{"repo=o/r&limit=2", []int64{3, 2}},
		{"repo=o/r&workflow=ci", []int64{3, 2}},
		{"repo=o/r&branch=main", []int64{3, 1}},
	}
	for _, tc := range tests {
		rec := do(s.Handler(), http.MethodGet, "/api/runs?"+tc.query, nil)
		var got []model.RunSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %v", tc.query, rec.Code, err)
		}
		if len(got) != len(tc.ids) {
			t.Fatalf("%s: got %d runs", tc.query, len(got))
		}
		for i, id := range tc.ids {
			if got[i].ID != id {
				t.Errorf("%s: [%d] = %d, want %d", tc.query, i, got[i].ID, id)
			}
		}
	}
}

func TestRepoAccessRules(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	tests := []struct {
		target string
		code   int
	}{
		{"/api/runs?repo=o/other", 404},
		{"/api/runs?repo=bad", 400},
		{"/api/runs", 400},
		{"/api/run?repo=o/r&id=x", 400},
		{"/api/run?repo=o/r&id=1&attempt=-1", 400},
		{"/api/run/samples?repo=o/r&id=1", 400},
		{"/api/run/analysis?repo=o/r&id=1&format=xml", 400},
	}
	for _, tc := range tests {
		if rec := do(s.Handler(), http.MethodGet, tc.target, nil); rec.Code != tc.code {
			t.Errorf("%s: %d, want %d", tc.target, rec.Code, tc.code)
		}
	}
}

func TestRunSamplesAnalysis(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = model.RunView{
		Run: model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 7, Attempt: 1}},
		Analysis: model.Analysis{
			Schema: model.SchemaVersion, Run: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1},
			Findings: []model.Finding{{ID: "PAR001:a", Detector: "PAR001", Severity: "high", Title: "Imbalance", Untrusted: map[string]string{"step": "a`b\nc"}}},
		},
		Rev: 4,
	}
	st := &fakeStore{samples: map[int64][]model.Sample{9: {{JobID: 9, Seq: 1}, {JobID: 9, Seq: 2}}}}
	s := newTestServer(t, hub, st, Options{})

	rec := do(s.Handler(), http.MethodGet, "/api/run?repo=o/r&id=7&attempt=1", nil)
	var v model.RunView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || v.Rev != 4 {
		t.Fatalf("run: %d %v rev=%d", rec.Code, err, v.Rev)
	}

	rec = do(s.Handler(), http.MethodGet, "/api/run/samples?repo=o/r&id=7&attempt=1&job=9", nil)
	var smp []model.Sample
	if err := json.Unmarshal(rec.Body.Bytes(), &smp); err != nil || len(smp) != 2 {
		t.Fatalf("samples: %d %v len=%d", rec.Code, err, len(smp))
	}
	rec = do(s.Handler(), http.MethodGet, "/api/run/samples?repo=o/r&id=7&attempt=1&job=10", nil)
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty job samples = %q", rec.Body.String())
	}

	rec = do(s.Handler(), http.MethodGet, "/api/run/analysis?repo=o/r&id=7&attempt=1&format=json", nil)
	var a model.Analysis
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || a.Schema != model.SchemaVersion || len(a.Findings) != 1 {
		t.Fatalf("analysis json: %d %v", rec.Code, err)
	}
	rec = do(s.Handler(), http.MethodGet, "/api/run/analysis?repo=o/r&id=7&attempt=1&format=md", nil)
	body := rec.Body.String()
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/markdown") || !strings.Contains(body, "PAR001") {
		t.Fatalf("analysis md: %q", body)
	}
	if strings.Contains(body, "a`b") || strings.Contains(body, "b\nc") {
		t.Fatalf("untrusted text not neutralized: %q", body)
	}
}

func TestRunViewErrorIsBadGateway(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.viewErr = errors.New("boom with secret-looking detail")
	s := newTestServer(t, hub, nil, Options{})
	rec := do(s.Handler(), http.MethodGet, "/api/run?repo=o/r&id=7", nil)
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestTrendsFromStore(t *testing.T) {
	t.Parallel()
	t0 := time.Unix(1700000000, 0)
	mk := func(id int64, off int, dur time.Duration) model.Run {
		start := t0.Add(time.Duration(off) * time.Hour)
		end := start.Add(dur)
		jobStart, jobEnd := start, end
		return model.Run{
			RunRef: model.RunRef{ID: id, Attempt: 1}, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
			CreatedAt: start, StartedAt: &start, CompletedAt: &end,
			Jobs: []model.Job{{Name: "build", StartedAt: &jobStart, CompletedAt: &jobEnd,
				Steps: []model.Step{{Name: "compile", StartedAt: &jobStart, CompletedAt: &jobEnd}}}},
		}
	}
	running := model.Run{RunRef: model.RunRef{ID: 99, Attempt: 1}, Status: model.StatusInProgress, CreatedAt: t0.Add(10 * time.Hour)}
	st := &fakeStore{runs: []model.Run{mk(1, 0, 60*time.Second), mk(2, 1, 90*time.Second), mk(1, 0, 60*time.Second), running}}
	s := newTestServer(t, newFakeHub(), st, Options{})
	rec := do(s.Handler(), http.MethodGet, "/api/trends?repo=o/r&workflow=.github/workflows/ci.yml&limit=10", nil)
	var pts []api.TrendPoint
	if err := json.Unmarshal(rec.Body.Bytes(), &pts); err != nil || rec.Code != 200 {
		t.Fatalf("%d %v", rec.Code, err)
	}
	if len(pts) != 2 || pts[0].RunID != 1 || pts[1].RunID != 2 {
		t.Fatalf("points = %+v", pts)
	}
	if pts[1].DurationS != 90 || pts[1].Jobs["build"] != 90 || pts[1].Steps["build/compile"] != 90 {
		t.Fatalf("durations = %+v", pts[1])
	}
}

func TestConfigEndpoint(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{IngestToken: "x", Repos: []string{"o/r"}})
	rec := do(s.Handler(), http.MethodGet, "/api/config", nil)
	var c map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	if c["mode"] != "local" || c["sampler"] != true || c["user"] != nil {
		t.Fatalf("config = %v", c)
	}
}

func TestMetricsAndHealth(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	h := s.Handler()
	if rec := do(h, http.MethodGet, "/healthz", nil); rec.Code != 200 {
		t.Fatalf("healthz %d", rec.Code)
	}
	rec := do(h, http.MethodGet, "/metrics", nil)
	body := rec.Body.String()
	for _, want := range []string{"mitoshi_http_requests_total{route=\"GET /healthz\",code=\"200\"} 1", "mitoshi_sse_clients 0", "mitoshi_ingest_samples_total 0", "mitoshi_github_rate_remaining -1"} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics missing %q in:\n%s", want, body)
		}
	}
}

func TestAccessGateOneTimeURL(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{AccessToken: "secret-once"})
	h := s.Handler()
	if rec := do(h, http.MethodGet, "/", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/healthz", nil); rec.Code != 200 {
		t.Fatalf("healthz exempt: %d", rec.Code)
	}
	rec := do(h, http.MethodGet, "/?access=wrong", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", rec.Code)
	}
	rec = do(h, http.MethodGet, "/?access=secret-once", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("redeem: %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatalf("cookies = %v", cookies)
	}
	withCookie := func(r *http.Request) { r.AddCookie(cookies[0]) }
	if rec := do(h, http.MethodGet, "/", withCookie); rec.Code != 200 {
		t.Fatalf("with cookie: %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/?access=secret-once", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("reuse: %d", rec.Code)
	}
}

func TestClientIPTrustedProxies(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{TrustedProxies: mustPrefixes(t, "10.0.0.0/8")})
	tests := []struct {
		name, remote, xff, want string
	}{
		{"direct client ignores header", "203.0.113.5:1234", "1.2.3.4", "203.0.113.5"},
		{"proxy uses rightmost untrusted", "10.0.0.2:1", "1.2.3.4, 198.51.100.7, 10.0.0.9", "198.51.100.7"},
		{"proxy without header", "10.0.0.2:1", "", "10.0.0.2"},
	}
	for _, tc := range tests {
		r := httpRequest(tc.remote, tc.xff)
		if got := httpx.ClientIP(r, s.opt.TrustedProxies); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAnalysisPromptFormat(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = model.RunView{
		Run: model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 7, Attempt: 1}, Workflow: "ci", WorkflowPath: ".github/workflows/ci.yml"},
		Analysis: model.Analysis{
			Schema:   model.SchemaVersion,
			Findings: []model.Finding{{ID: "PAR001:a", Detector: "PAR001", Severity: "high", Title: "Imbalance", Action: model.Action{Kind: "shard", Text: "rebalance"}}},
		},
	}
	s := newTestServer(t, hub, nil, Options{})
	rec := do(s.Handler(), http.MethodGet, "/api/run/analysis?repo=o/r&id=7&attempt=1&format=prompt", nil)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("prompt: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{"## Run", "Imbalance", "rebalance", "Produce a patch for .github/workflows/ci.yml"} {
		if !strings.Contains(body, want) {
			t.Errorf("prompt lacks %q:\n%s", want, body)
		}
	}
}

func TestAnalysisPromptUsesTheDiagnosis(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = model.RunView{
		Run:       model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 7, Attempt: 1}, Workflow: "ci"},
		Diagnosis: &model.Diagnosis{Failures: []model.Failure{{ID: "f1", JobID: 5, Kind: model.FailDependency, Title: "Command not found: vtc", Hint: "install it", JobIDs: []int64{5, 6}, Count: 2}}},
	}
	s := newTestServer(t, hub, nil, Options{})
	rec := do(s.Handler(), http.MethodGet, "/api/run/analysis?repo=o/r&id=7&attempt=1&format=prompt", nil)
	body := rec.Body.String()
	for _, want := range []string{"### Command not found: vtc", "- hint: install it"} {
		if rec.Code != 200 || !strings.Contains(body, want) {
			t.Errorf("prompt lacks %q (status %d):\n%s", want, rec.Code, body)
		}
	}
}
