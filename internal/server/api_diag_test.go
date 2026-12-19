package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const diagLog = "2026-12-01T10:00:00.0000000Z Current runner version: '2.321.0'\n" +
	"2026-12-01T10:00:01.0000000Z ##[group]Run go test ./...\n" +
	"2026-12-01T10:00:01.0000000Z \x1b[36;1mgo test ./...\x1b[0m\n" +
	"2026-12-01T10:00:01.0000000Z ##[endgroup]\n" +
	"2026-12-01T10:00:20.0000000Z --- FAIL: TestRetry (0.10s)\n" +
	"2026-12-01T10:00:20.0000000Z     retry_test.go:42: expected 3 attempts, got 2\n" +
	"2026-12-01T10:00:20.0000000Z FAIL\tgithub.com/acme/svc/internal/retry\t0.152s\n" +
	"2026-12-01T10:00:21.0000000Z ##[error]Process completed with exit code 1.\n"

type fakeDiag struct {
	model.Source
	logs       map[int64]string
	logErr     map[int64]error
	logCalls   atomic.Int32
	anns       map[int64][]model.Annotation
	suites     []model.CheckSuite
	deliveries []model.DeliveryIssue
	latest     model.Run
	runs       map[int]model.Run
}

func (f *fakeDiag) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	f.logCalls.Add(1)
	if !completed {
		return model.JobLog{}, model.ErrLogNotReady
	}
	if err := f.logErr[jobID]; err != nil {
		return model.JobLog{}, err
	}
	return model.JobLog{Text: f.logs[jobID]}, nil
}

func (f *fakeDiag) Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error) {
	return f.anns[jobID], nil
}

func (f *fakeDiag) CheckSuites(ctx context.Context, repo, sha string) ([]model.CheckSuite, error) {
	return f.suites, nil
}

func (f *fakeDiag) Deliveries(ctx context.Context, from, to time.Time) ([]model.DeliveryIssue, error) {
	return f.deliveries, nil
}

func (f *fakeDiag) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	if attempt == 0 {
		return f.latest, nil
	}
	if r, ok := f.runs[attempt]; ok {
		return r, nil
	}
	return model.Run{}, errors.New("no such attempt")
}

func (f *fakeDiag) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	return nil, nil
}

type diagLimitError struct{ at time.Time }

func (e diagLimitError) Error() string             { return "rate limited" }
func (e diagLimitError) RateLimitReset() time.Time { return e.at }

var diagNow = time.Unix(1700000000, 0)

func diagStep(n int, name string, c model.Conclusion) model.Step {
	at := diagNow.Add(-time.Hour)
	return model.Step{Number: n, Name: name, Status: model.StatusCompleted, Conclusion: c, StartedAt: &at}
}

func diagView(repo string) model.RunView {
	return model.RunView{Run: model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: repo, ID: 1, Attempt: 1}, SHA: "abc1234", Workflow: "ci",
		Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CreatedAt: diagNow.Add(-time.Hour),
		Jobs: []model.Job{
			{ID: 10, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, Steps: []model.Step{
				diagStep(1, "Set up job", model.ConclusionSuccess), diagStep(2, "Run go test ./...", model.ConclusionFailure),
			}},
			{ID: 11, Name: "e2e", Status: model.StatusQueued, CreatedAt: diagNow.Add(-30 * time.Minute), Labels: []string{"self-hosted"}},
			{ID: 12, Name: "lint", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess},
			{ID: 13, Name: "build", Status: model.StatusInProgress},
		},
	}}
}

func newDiagFake() *fakeDiag {
	return &fakeDiag{
		logs: map[int64]string{10: diagLog, 12: "ok\n"},
		anns: map[int64][]model.Annotation{10: {{JobID: 10, Level: "failure", Message: "Process completed with exit code 1."}}},
	}
}

func diagServer(t *testing.T, fake *fakeDiag, mutate func(*Server)) http.Handler {
	t.Helper()
	hub := newFakeHub()
	hub.view = diagView("o/r")
	srv := newTestServer(t, hub, nil, Options{})
	if fake != nil {
		srv.deps.Source = fake
		srv.resyncAPI()
	}
	if mutate != nil {
		mutate(srv)
	}
	return srv.Handler()
}

func problemOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("content type = %q, body %s", ct, rec.Body.String())
	}
	var p map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"type", "title", "status", "detail", "code", "instance", "request_id"} {
		if _, ok := p[k]; !ok {
			t.Errorf("problem lacks %q: %v", k, p)
		}
	}
	if rec.Header().Get("X-Request-Id") == "" || rec.Header().Get("X-Request-Id") != p["request_id"] {
		t.Errorf("request id header %q vs body %v", rec.Header().Get("X-Request-Id"), p["request_id"])
	}
	return p
}

func TestLogsServesPlainTextWithoutANSI(t *testing.T) {
	t.Parallel()
	h := diagServer(t, newDiagFake(), nil)
	rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("content type = %q", ct)
	}
	body := rec.Body.String()
	if strings.Contains(body, "\x1b") || !strings.Contains(body, "go test ./...") || !strings.Contains(body, "--- FAIL: TestRetry") {
		t.Errorf("body = %q", body)
	}
	if rec.Header().Get("X-Log-Truncated") != "false" || rec.Header().Get("X-Log-Skipped-Lines") != "0" {
		t.Errorf("truncation headers: %v", rec.Header())
	}
}

func TestLogsSupportsRange(t *testing.T) {
	t.Parallel()
	h := diagServer(t, newDiagFake(), nil)
	rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", func(r *http.Request) { r.Header.Set("Range", "bytes=0-9") })
	if rec.Code != http.StatusPartialContent || rec.Body.Len() != 10 || !strings.HasPrefix(rec.Header().Get("Content-Range"), "bytes 0-9/") {
		t.Fatalf("status %d len %d range %q", rec.Code, rec.Body.Len(), rec.Header().Get("Content-Range"))
	}
}

func TestLogsSingleStep(t *testing.T) {
	t.Parallel()
	h := diagServer(t, newDiagFake(), nil)
	rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10&step=2", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "Current runner") || !strings.Contains(body, "--- FAIL: TestRetry") || !strings.Contains(body, "Process completed") {
		t.Errorf("step body = %q", body)
	}
	if got := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10&step=1", nil).Body.String(); !strings.Contains(got, "Current runner") || strings.Contains(got, "FAIL") {
		t.Errorf("step 1 body = %q", got)
	}
	if p := problemOf(t, do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10&step=9", nil)); p["code"] != "not_found" {
		t.Errorf("code = %v", p["code"])
	}
}

func TestLogsProblems(t *testing.T) {
	t.Parallel()
	fake := newDiagFake()
	fake.logErr = map[int64]error{12: model.ErrLogGone}
	h := diagServer(t, fake, nil)
	tests := []struct {
		name   string
		target string
		status int
		code   string
	}{
		{"running job is not ready", "/api/run/logs?repo=o/r&id=1&job=13", 409, "not_ready"},
		{"queued job is not ready", "/api/run/logs?repo=o/r&id=1&job=11", 409, "not_ready"},
		{"expired log", "/api/run/logs?repo=o/r&id=1&job=12", 404, "not_found"},
		{"unknown job", "/api/run/logs?repo=o/r&id=1&job=99", 404, "not_found"},
		{"missing job", "/api/run/logs?repo=o/r&id=1", 400, "bad_request"},
		{"bad job", "/api/run/logs?repo=o/r&id=1&job=-3", 400, "bad_request"},
		{"bad step", "/api/run/logs?repo=o/r&id=1&job=10&step=x", 400, "bad_request"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := do(h, http.MethodGet, tc.target, nil)
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			p := problemOf(t, rec)
			if p["code"] != tc.code || int(p["status"].(float64)) != tc.status || p["instance"] != "/api/run/logs" {
				t.Errorf("problem = %v", p)
			}
		})
	}
}

func TestLogsUpstreamFailures(t *testing.T) {
	t.Parallel()
	fake := newDiagFake()
	fake.logErr = map[int64]error{10: errors.New("boom")}
	rec := do(diagServer(t, fake, nil), http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil)
	if rec.Code != http.StatusBadGateway || problemOf(t, rec)["code"] != "upstream_unavailable" {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	fake = newDiagFake()
	fake.logErr = map[int64]error{10: diagLimitError{at: diagNow.Add(42 * time.Second)}}
	rec = do(diagServer(t, fake, nil), http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil)
	p := problemOf(t, rec)
	if rec.Code != http.StatusTooManyRequests || p["code"] != "rate_limited" || p["retry_after_s"] != float64(43) || rec.Header().Get("Retry-After") != "43" {
		t.Fatalf("status %d problem %v retry-after %q", rec.Code, p, rec.Header().Get("Retry-After"))
	}
}

func TestLogsNeedASourceThatServesThem(t *testing.T) {
	t.Parallel()
	rec := do(diagServer(t, nil, nil), http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil)
	if rec.Code != http.StatusNotFound || problemOf(t, rec)["code"] != "not_found" {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestLogsThroughTheLocalSourceMux(t *testing.T) {
	t.Parallel()
	fake := newDiagFake()
	h := diagServer(t, nil, func(s *Server) { s.deps.Source = sources.Mux{Local: nil, Remote: fake}; s.resyncAPI() })
	if rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func getDiagnosis(t *testing.T, h http.Handler) model.Diagnosis {
	t.Helper()
	rec := do(h, http.MethodGet, "/api/run/diagnosis?repo=o/r&id=1&attempt=1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var d model.Diagnosis
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDiagnosisReturnsFailuresAnnotationsAndDelivery(t *testing.T) {
	t.Parallel()
	fake := newDiagFake()
	fake.suites = []model.CheckSuite{{ID: 7, App: "github-actions", Status: "queued", RunCount: 0, CreatedAt: diagNow.Add(-20 * time.Minute)}}
	fake.deliveries = []model.DeliveryIssue{{Kind: model.DeliveryWebhookFailed, Detail: "event push was answered with HTTP 502", At: diagNow.Add(-59 * time.Minute), DeliveryID: "g1"}}
	h := diagServer(t, fake, func(s *Server) { s.deps.RateRemaining = func() int { return 0 }; s.resyncAPI() })
	d := getDiagnosis(t, h)
	if len(d.Failures) != 1 {
		t.Fatalf("failures = %+v", d.Failures)
	}
	f := d.Failures[0]
	if f.JobID != 10 || f.StepNumber != 2 || f.Kind != model.FailTest || f.Test != "TestRetry" || f.LogLine != 5 || f.File != "retry_test.go" || f.Line != 42 || f.Flaky || f.Hint == "" {
		t.Errorf("failure = %+v", f)
	}
	if len(d.Annotations) != 1 || d.Annotations[0].JobID != 10 {
		t.Errorf("annotations = %+v", d.Annotations)
	}
	kinds := map[string]model.DeliveryIssue{}
	for _, i := range d.Delivery {
		kinds[i.Kind] = i
	}
	for _, k := range []string{model.DeliveryWebhookFailed, model.DeliveryRunnerOffline, model.DeliveryWebhookMissing, model.DeliveryRateLimited} {
		if _, ok := kinds[k]; !ok {
			t.Errorf("delivery issue %s missing: %+v", k, d.Delivery)
		}
	}
	if kinds[model.DeliveryWebhookFailed].Inferred || !kinds[model.DeliveryRunnerOffline].Inferred || !kinds[model.DeliveryWebhookMissing].Inferred {
		t.Errorf("inferred flags: %+v", d.Delivery)
	}
	if n := int(fake.logCalls.Load()); n != 1 {
		t.Errorf("only the failed job log must be read, calls = %d", n)
	}
}

func TestDiagnosisMarksFlakyWhenALaterAttemptPassed(t *testing.T) {
	t.Parallel()
	fake := newDiagFake()
	later := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 2}, SHA: "abc1234", Workflow: "ci", Jobs: []model.Job{
		{ID: 20, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess},
	}}
	fake.latest = later
	fake.runs = map[int]model.Run{2: later}
	d := getDiagnosis(t, diagServer(t, fake, nil))
	if len(d.Failures) != 1 || !d.Failures[0].Flaky || !strings.Contains(d.Failures[0].Hint, "flaky") {
		t.Fatalf("failures = %+v", d.Failures)
	}
}

func TestDiagnosisWithoutLogsStillUsesAnnotations(t *testing.T) {
	t.Parallel()
	for _, err := range []error{model.ErrLogGone, model.ErrLogNotReady, errors.New("boom")} {
		fake := newDiagFake()
		fake.logErr = map[int64]error{10: err}
		fake.anns[10] = []model.Annotation{{JobID: 10, Level: "failure", Message: "The hosted runner lost communication with the server."}}
		d := getDiagnosis(t, diagServer(t, fake, nil))
		if len(d.Failures) != 1 || d.Failures[0].Kind != model.FailInfra {
			t.Fatalf("err %v: failures = %+v", err, d.Failures)
		}
	}
}

func TestDiagnosisWithoutASourceIsEmptyButWellFormed(t *testing.T) {
	t.Parallel()
	rec := do(diagServer(t, nil, nil), http.MethodGet, "/api/run/diagnosis?repo=o/r&id=1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"failures":[]`) || !strings.Contains(body, `"annotations":[]`) || !strings.Contains(body, `"delivery":[`) || strings.Contains(body, "null") {
		t.Errorf("body = %s", body)
	}
}

func TestDiagnosisNeverLogsLogContent(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	fake := newDiagFake()
	h := diagServer(t, fake, func(s *Server) { s.log = slog.New(slog.NewJSONHandler(&buf, nil)) })
	getDiagnosis(t, h)
	do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil)
	fake.logErr = map[int64]error{10: errors.New("boom")}
	do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil)
	getDiagnosis(t, h)
	if !strings.Contains(buf.String(), "boom") {
		t.Fatalf("expected the upstream error to be logged: %q", buf.String())
	}
	for _, secret := range []string{"retry_test.go", "expected 3 attempts", "TestRetry"} {
		if strings.Contains(buf.String(), secret) {
			t.Errorf("server log contains log content %q: %s", secret, buf.String())
		}
	}
}

func TestDiagnosisRejectsBadParams(t *testing.T) {
	t.Parallel()
	h := diagServer(t, newDiagFake(), nil)
	for _, target := range []string{"/api/run/diagnosis?repo=o/r&id=x", "/api/run/diagnosis?repo=o/../r&id=1"} {
		if rec := do(h, http.MethodGet, target, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", target, rec.Code)
		}
	}
	if rec := do(h, http.MethodGet, "/api/run/diagnosis?repo=evil/r&id=1", nil); rec.Code != http.StatusNotFound {
		t.Errorf("repo outside the allowlist: status %d", rec.Code)
	}
}

func TestAuthorizationOfLogsAndDiagnosis(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source = newDiagFake()
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	tests := []struct {
		name   string
		cookie *http.Cookie
		target string
		code   int
	}{
		{"admin reads logs", alice, "/api/run/logs?repo=o/web&id=1&job=10", 200},
		{"admin reads diagnosis", alice, "/api/run/diagnosis?repo=o/web&id=1", 200},
		{"contractor lacks export for raw logs", carol, "/api/run/logs?repo=o/web&id=1&job=10", 404},
		{"contractor reads diagnosis with read_runs", carol, "/api/run/diagnosis?repo=o/web&id=1", 200},
		{"anonymous logs", nil, "/api/run/logs?repo=o/web&id=1&job=10", 401},
		{"anonymous diagnosis", nil, "/api/run/diagnosis?repo=o/web&id=1", 401},
		{"admin outside the allowlist", alice, "/api/run/logs?repo=evil/web&id=1&job=10", 404},
	}
	for _, tc := range tests {
		if got := f.get(tc.target, tc.cookie).Code; got != tc.code {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.code)
		}
	}
}

func TestLogsAreAuditedAsExport(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source = newDiagFake()
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("carol", "o/web")
	f.get("/api/run/logs?repo=o/web&id=1&job=10", carol)
	want := map[string]bool{"read_runs o/web allow": false, "export o/web deny": false}
	for _, r := range f.auditRows(t, "o") {
		if !strings.HasPrefix(r.Actor, "carol/carol") {
			continue
		}
		key := r.Action + " " + r.Target + " " + strings.Fields(r.Detail)[0]
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("missing audit entry %q", k)
		}
	}
}

func TestAuthorizationFailuresOfLogsAndDiagnosisAreProblems(t *testing.T) {
	t.Parallel()
	h := diagServer(t, newDiagFake(), nil)
	tests := []struct {
		target string
		code   int
		kind   string
	}{
		{"/api/run/logs?repo=o/../r&id=1&job=10", http.StatusBadRequest, "bad_request"},
		{"/api/run/diagnosis?repo=evil/r&id=1", http.StatusNotFound, "not_found"},
		{"/api/run/diagnosis?repo=o/r&id=x", http.StatusBadRequest, "bad_request"},
	}
	for _, tc := range tests {
		rec := do(h, http.MethodGet, tc.target, nil)
		if rec.Code != tc.code {
			t.Errorf("%s: status %d, want %d", tc.target, rec.Code, tc.code)
			continue
		}
		if p := problemOf(t, rec); p["code"] != tc.kind {
			t.Errorf("%s: code %v, want %s", tc.target, p["code"], tc.kind)
		}
	}
}

func TestAnonymousLogsAndDiagnosisAreProblems(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source = newDiagFake()
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	for _, target := range []string{"/api/run/logs?repo=o/web&id=1&job=10", "/api/run/diagnosis?repo=o/web&id=1"} {
		rec := f.get(target, nil)
		if rec.Code != http.StatusUnauthorized || problemOf(t, rec)["code"] != "unauthenticated" {
			t.Errorf("%s: status %d: %s", target, rec.Code, rec.Body.String())
		}
	}
}
