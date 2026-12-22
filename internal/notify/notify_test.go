package notify_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

type delivery struct {
	header http.Header
	body   []byte
	path   string
}

type recorder struct {
	srv    *httptest.Server
	got    chan delivery
	mu     sync.Mutex
	status []int
	calls  int
}

func newRecorder(t *testing.T, status ...int) *recorder {
	t.Helper()
	r := &recorder{got: make(chan delivery, 32), status: status}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		code := http.StatusNoContent
		if r.calls < len(r.status) {
			code = r.status[r.calls]
		}
		r.calls++
		r.mu.Unlock()
		w.WriteHeader(code)
		r.got <- delivery{header: req.Header.Clone(), body: b, path: req.URL.RequestURI()}
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *recorder) next(t *testing.T) delivery {
	t.Helper()
	select {
	case d := <-r.got:
		return d
	case <-time.After(5 * time.Second):
		t.Fatal("no delivery within 5 s")
		return delivery{}
	}
}

func (r *recorder) none(t *testing.T) {
	t.Helper()
	select {
	case d := <-r.got:
		t.Fatalf("unexpected delivery: %s", d.body)
	case <-time.After(50 * time.Millisecond):
	}
}

type sleeps struct {
	mu sync.Mutex
	d  []time.Duration
}

func (s *sleeps) sleep(_ context.Context, d time.Duration) error {
	s.mu.Lock()
	s.d = append(s.d, d)
	s.mu.Unlock()
	return nil
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func view(id int64, c model.Conclusion, findings ...model.Finding) model.RunView {
	done := now.Add(time.Minute)
	return model.RunView{
		Run: model.Run{
			RunRef:   model.RunRef{Provider: "github", Repo: "acme/app", ID: id, Attempt: 1},
			Workflow: "ci", Branch: "main", Title: "fix <b>x</b> & y", URL: "https://github.com/acme/app/actions/runs/1",
			Status: model.StatusCompleted, Conclusion: c, CompletedAt: &done, UpdatedAt: done,
		},
		Analysis: model.Analysis{Findings: findings},
	}
}

func finding(det, sev string) model.Finding {
	return model.Finding{ID: det + ":1", Detector: det, Severity: sev, Title: det + " title", Target: "build/2"}
}

func start(t *testing.T, specs []notify.Spec, vars map[string]string, o notify.Options) (*notify.Notifier, *sleeps) {
	t.Helper()
	sl := &sleeps{}
	o.Getenv = env(vars)
	o.Now = func() time.Time { return now }
	o.Sleep = sl.sleep
	n, err := notify.New(context.Background(), specs, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Close)
	return n, sl
}

func TestWebhookIsSignedAndCarriesTheRun(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeWebhook, URLEnv: "MITOSHI_HOOK_URL", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"MITOSHI_HOOK_URL": rec.srv.URL, "MITOSHI_HOOK_URL_SECRET": "s3cret"}, notify.Options{})
	n.Observe(view(7, model.ConclusionFailure, finding("FAIL001", "high")))
	d := rec.next(t)
	ts := d.header.Get(notify.HeaderTimestamp)
	if ts == "" || !notify.Verify([]byte("s3cret"), ts, d.body, d.header.Get(notify.HeaderSignature)) {
		t.Fatalf("signature does not verify: %v", d.header)
	}
	if notify.Verify([]byte("other"), ts, d.body, d.header.Get(notify.HeaderSignature)) {
		t.Error("a wrong secret must not verify")
	}
	if d.header.Get(notify.HeaderEvent) != "failure" || d.header.Get(notify.HeaderDelivery) == "" {
		t.Errorf("headers = %v", d.header)
	}
	var p notify.Payload
	if err := json.Unmarshal(d.body, &p); err != nil {
		t.Fatal(err)
	}
	if p.Schema != notify.Schema || p.Event != "failure" || p.Run.Repo != "acme/app" || p.Run.ID != 7 || p.Run.Conclusion != "failure" ||
		len(p.Findings) != 1 || p.Findings[0].Detector != "FAIL001" {
		t.Errorf("payload = %+v", p)
	}
}

func TestSignAndVerify(t *testing.T) {
	t.Parallel()
	sig := notify.Sign([]byte("k"), "100", []byte("body"))
	if !strings.HasPrefix(sig, "sha256=") || !notify.Verify([]byte("k"), "100", []byte("body"), sig) {
		t.Fatalf("sig = %s", sig)
	}
	if notify.Verify([]byte("k"), "101", []byte("body"), sig) || notify.Verify([]byte("k"), "100", []byte("bodY"), sig) {
		t.Error("timestamp and body are part of the signature")
	}
}

func TestEventsFilterByOnAndSeverity(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"regression", "finding:high"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL}, notify.Options{})
	n.Observe(view(1, model.ConclusionFailure, finding("FAIL001", "low")))
	rec.none(t)
	n.Observe(view(2, model.ConclusionSuccess, finding("PAR001", "medium")))
	rec.none(t)
	n.Observe(view(3, model.ConclusionSuccess, finding("PAR001", "high")))
	d := rec.next(t)
	if d.header.Get(notify.HeaderEvent) != "finding" || d.header.Get(notify.HeaderSignature) != "" {
		t.Errorf("headers = %v", d.header)
	}
	n.Observe(view(4, model.ConclusionSuccess, finding("REG001", "low")))
	var p notify.Payload
	if err := json.Unmarshal(rec.next(t).body, &p); err != nil || p.Event != "regression" || p.Run.ID != 4 {
		t.Errorf("payload = %+v %v", p, err)
	}
}

func TestEachEventIsSentOnce(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL}, notify.Options{})
	v := view(1, model.ConclusionFailure)
	n.Observe(v)
	n.Observe(v)
	rec.next(t)
	rec.none(t)
	v.Run.Attempt = 2
	n.Observe(v)
	rec.next(t)
}

func TestRunsThatCompletedBeforeStartOrStillRunAreIgnored(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL}, notify.Options{})
	old := view(1, model.ConclusionFailure)
	before := now.Add(-time.Hour)
	old.Run.CompletedAt = &before
	n.Observe(old)
	running := view(2, "")
	running.Run.Status = model.StatusInProgress
	n.Observe(running)
	rec.none(t)
}

func TestRetriesWithBackoffOnServerErrors(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t, 500, 503, 204)
	spec := notify.Spec{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"failure"}}
	n, sl := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL}, notify.Options{Backoff: time.Second})
	n.Observe(view(1, model.ConclusionFailure))
	first := rec.next(t)
	rec.next(t)
	third := rec.next(t)
	if string(first.body) != string(third.body) || first.header.Get(notify.HeaderDelivery) != third.header.Get(notify.HeaderDelivery) {
		t.Error("a retry must repeat the same body and delivery id")
	}
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if len(sl.d) != 2 || sl.d[0] != time.Second || sl.d[1] != 2*time.Second {
		t.Errorf("backoff = %v, want [1s 2s]", sl.d)
	}
}

func TestClientErrorsAreNotRetried(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t, 400)
	spec := notify.Spec{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"failure"}}
	n, sl := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL}, notify.Options{})
	n.Observe(view(1, model.ConclusionFailure))
	rec.next(t)
	n.Observe(view(2, model.ConclusionFailure))
	rec.next(t)
	rec.none(t)
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if len(sl.d) != 0 {
		t.Errorf("slept %v after a 400", sl.d)
	}
}

func TestGivesUpAfterTheAttemptsAndKeepsGoing(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t, 500, 500, 500)
	spec := notify.Spec{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL}, notify.Options{Attempts: 3})
	n.Observe(view(1, model.ConclusionFailure))
	for i := 0; i < 3; i++ {
		rec.next(t)
	}
	n.Observe(view(2, model.ConclusionFailure))
	var p notify.Payload
	if err := json.Unmarshal(rec.next(t).body, &p); err != nil || p.Run.ID != 2 {
		t.Fatalf("the next event must still go out: %+v %v", p, err)
	}
}

func TestObserveNeverBlocksWhenTheSinkIsStuck(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	spec := notify.Spec{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": srv.URL}, notify.Options{Queue: 1})
	done := make(chan struct{})
	go func() {
		for i := int64(1); i <= 50; i++ {
			n.Observe(view(i, model.ConclusionFailure))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Observe blocked on a stuck sink")
	}
}

func TestSlackTextIsEscapedAndShaped(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeSlack, URLEnv: "U", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL}, notify.Options{})
	f := finding("FAIL001", "high")
	f.Title = "<!channel> & more"
	n.Observe(view(7, model.ConclusionFailure, f))
	d := rec.next(t)
	var b map[string]string
	if err := json.Unmarshal(d.body, &b); err != nil {
		t.Fatal(err)
	}
	text := b["text"]
	if len(b) != 1 || strings.Contains(text, "<!channel>") || !strings.Contains(text, "&lt;!channel&gt; &amp; more") ||
		!strings.Contains(text, "<https://github.com/acme/app/actions/runs/1|open>") {
		t.Errorf("text = %q", text)
	}
	if d.header.Get(notify.HeaderSignature) != "" {
		t.Error("slack deliveries are not signed")
	}
}

func TestNewRefusesUnsafeOrMissingConfiguration(t *testing.T) {
	t.Parallel()
	hook := notify.Spec{Type: notify.TypeWebhook, URLEnv: "U", On: []string{"failure"}}
	address := filepath.Join(t.TempDir(), "address")
	if err := os.WriteFile(address, []byte("https://example.com/hook"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		spec notify.Spec
		env  map[string]string
		want string
	}{
		{"empty url env", hook, map[string]string{"U_SECRET": "s"}, "empty"},
		{"plain http", hook, map[string]string{"U": "http://example.com/hook/TOKEN123", "U_SECRET": "s"}, "https"},
		{"userinfo", hook, map[string]string{"U": "https://user:pw@example.com/x", "U_SECRET": "s"}, "usable"},
		{"missing secret", hook, map[string]string{"U": "https://example.com/hook"}, "U_SECRET"},
		{"an address in a file and no secret", notify.Spec{Type: notify.TypeWebhook, URLFile: address, On: []string{"failure"}}, map[string]string{"_SECRET": "s"}, "secret_file"},
		{"bad type", notify.Spec{Type: "pager", URLEnv: "U"}, nil, "type"},
		{"literal url", notify.Spec{Type: notify.TypeSlack, URLEnv: "https://hooks.slack.com/x", On: []string{"failure"}}, nil, "url_env"},
		{"bad on", notify.Spec{Type: notify.TypeSlack, URLEnv: "U", On: []string{"finding:huge"}}, nil, "finding:"},
		{"secret on slack", notify.Spec{Type: notify.TypeSlack, URLEnv: "U", SecretEnv: "S"}, nil, "secret_env"},
	}
	for _, tc := range tests {
		_, err := notify.New(context.Background(), []notify.Spec{tc.spec}, notify.Options{Getenv: env(tc.env), Now: func() time.Time { return now }})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
			continue
		}
		for _, leak := range []string{"TOKEN123", "pw@"} {
			if strings.Contains(err.Error(), leak) {
				t.Errorf("%s: error leaks the URL: %v", tc.name, err)
			}
		}
	}
}

func TestNoSinksIsHarmless(t *testing.T) {
	t.Parallel()
	n, err := notify.New(context.Background(), nil, notify.Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	n.Observe(view(1, model.ConclusionFailure))
	n.Close()
	var none *notify.Notifier
	none.Observe(view(1, model.ConclusionFailure))
	none.Close()
}

func TestSendDeliversBeforeReturningForAFinishedRun(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"finding:high"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL}, notify.Options{})
	before := now.Add(-time.Hour)
	done := view(9, model.ConclusionSuccess, finding("PERF001", "high"))
	done.Run.CompletedAt = &before
	n.Send(context.Background(), done)
	rec.next(t)
	rec.none(t)
}
