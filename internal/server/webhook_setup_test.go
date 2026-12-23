package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

type fakeGitHubHooks struct {
	mu     sync.Mutex
	calls  []string
	secret string
	hooks  []map[string]any
}

func (f *fakeGitHubHooks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch {
	case r.Method == http.MethodGet:
		_ = json.NewEncoder(w).Encode(f.hooks)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/hooks"):
		cfg, _ := body["config"].(map[string]any)
		f.secret, _ = cfg["secret"].(string)
		delete(cfg, "secret")
		body["id"] = 31
		body["last_response"] = map[string]any{"code": 200, "status": "active"}
		f.hooks = append(f.hooks, body)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 31})
	case r.Method == http.MethodPatch && len(f.hooks) == 1:
		f.hooks[0]["events"] = body["events"]
		_ = json.NewEncoder(w).Encode(f.hooks[0])
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pings"):
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}
}

func newHookSetupServer(t *testing.T, gh *httptest.Server, hub *hookHub, st *fakeStore, secret []byte) *Server {
	t.Helper()
	return New(Deps{
		Hub: hub, Store: st, UI: testUI, Now: func() time.Time { return time.Unix(1700000000, 0) },
		HookClient: func(context.Context) (*github.Client, error) { return github.NewClient("tok", gh.URL), nil },
	}, Options{Mode: core.ModeLocal, Repos: []string{"o/*"}, WebhookSecret: secret})
}

func TestWebhookSetupRegistersVerifiesPingsAndAudits(t *testing.T) {
	t.Parallel()
	fake := &fakeGitHubHooks{}
	gh := httptest.NewServer(fake)
	defer gh.Close()
	st := &fakeStore{}
	secret := []byte("0123456789abcdef-secret")
	s := newHookSetupServer(t, gh, &hookHub{fakeHub: newFakeHub()}, st, secret)
	rec := send(s.Handler(), http.MethodPost, "/api/integrations/webhooks/setup", `{"scope":"o/r","callback_url":"https://m.example/api/webhook","ping":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	doc := decode(t, rec)
	report := doc["report"].(map[string]any)
	if doc["action"] != "created" || doc["hook_id"] != float64(31) || doc["ping_sent"] != true || report["found"] != true || report["active"] != true {
		t.Fatalf("result = %v", doc)
	}
	if fake.secret != string(secret) {
		t.Fatal("GitHub did not receive the server webhook secret")
	}
	if strings.Contains(rec.Body.String(), string(secret)) {
		t.Fatal("the response leaks the webhook secret")
	}
	if got := st.auditActions(); !slices.Equal(got, []string{"webhook.setup", "webhook.setup.done"}) {
		t.Fatalf("audit = %v", got)
	}
	for _, e := range st.audits {
		if strings.Contains(e.Detail, string(secret)) {
			t.Fatalf("audit leaks the secret: %+v", e)
		}
	}
	rec = send(s.Handler(), http.MethodPost, "/api/integrations/webhooks/verify", `{"scope":"o/r","callback_url":"https://m.example/api/webhook"}`)
	if rec.Code != http.StatusOK || decode(t, rec)["report"].(map[string]any)["found"] != true {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body.String())
	}
}

func TestAWebhookSetUpBeforeSaysWhatItLacksUntilItIsAdded(t *testing.T) {
	t.Parallel()
	fake := &fakeGitHubHooks{hooks: []map[string]any{{
		"id": 7, "active": true, "events": []string{"workflow_run", "workflow_job", "check_run", "pull_request", "member", "repository"},
		"config": map[string]any{"url": "https://m.example/api/webhook"},
	}}}
	gh := httptest.NewServer(fake)
	defer gh.Close()
	hub := &hookHub{fakeHub: newFakeHub(), sources: []live.SourceInfo{{Repo: "o/polled", Source: live.SourcePolling}, {Repo: "o/r", Source: live.SourceWebhook}}}
	h := New(Deps{
		Hub: hub, Store: &fakeStore{}, UI: testUI, Now: func() time.Time { return time.Unix(1700000000, 0) },
		HookClient: func(context.Context) (*github.Client, error) { return github.NewClient("tok", gh.URL), nil },
	}, Options{Mode: core.ModeLocal, PublicURL: "https://m.example", Repos: []string{"o/*"}, WebhookSecret: []byte("0123456789abcdef-secret")}).Handler()
	lacks := func() any {
		rows := decode(t, send(h, http.MethodGet, "/api/integrations/webhooks", ""))["repos"].([]any)
		if polled := rows[0].(map[string]any); polled["repo"] != "o/polled" || polled["missing_events"] != nil {
			t.Fatalf("polled row = %v", polled)
		}
		return rows[1].(map[string]any)["missing_events"]
	}
	want := []any{"pull_request_review", "push"}
	for range 2 {
		if got := lacks(); !reflect.DeepEqual(got, want) {
			t.Fatalf("missing events = %v, want %v", got, want)
		}
	}
	if !slices.Equal(fake.calls, []string{"GET /repos/o/r/hooks"}) {
		t.Fatalf("GitHub was asked %v", fake.calls)
	}
	if rec := send(h, http.MethodPost, "/api/integrations/webhooks/setup", `{"scope":"o/r"}`); rec.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	if got := lacks(); got != nil {
		t.Fatalf("missing events after the setup = %v", got)
	}
}

func TestLooksAtWebhooksStopWhenGitHubRefuses(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}))
	defer gh.Close()
	hub := &hookHub{fakeHub: newFakeHub()}
	for i := range 60 {
		hub.sources = append(hub.sources, live.SourceInfo{Repo: "o/r" + strconv.Itoa(i), Source: live.SourceWebhook})
	}
	h := New(Deps{
		Hub: hub, Store: &fakeStore{}, UI: testUI,
		HookClient: func(context.Context) (*github.Client, error) { return github.NewClient("tok", gh.URL), nil },
	}, Options{Mode: core.ModeLocal, PublicURL: "https://m.example", Repos: []string{"o/*"}, WebhookSecret: []byte("0123456789abcdef-secret")}).Handler()
	if rec := send(h, http.MethodGet, "/api/integrations/webhooks", ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "missing_events") {
		t.Fatalf("health: %d %s", rec.Code, rec.Body.String())
	}
	if got := calls.Load(); got < 3 || got > 6 {
		t.Fatalf("GitHub was asked %d times after it refused", got)
	}
}

func TestWebhookSetupRefusesWhatItCannotDoSafely(t *testing.T) {
	t.Parallel()
	gh := httptest.NewServer(&fakeGitHubHooks{})
	defer gh.Close()
	hub := &hookHub{fakeHub: newFakeHub()}
	s := newHookSetupServer(t, gh, hub, &fakeStore{}, []byte("0123456789abcdef-secret"))
	noSecret := newHookSetupServer(t, gh, hub, &fakeStore{}, nil)
	for name, c := range map[string]struct {
		srv    *Server
		body   string
		status int
	}{
		"outside the allowlist": {s, `{"scope":"evil/r","callback_url":"https://m.example/h"}`, http.StatusBadRequest},
		"traversal":             {s, `{"scope":"o/../x","callback_url":"https://m.example/h"}`, http.StatusBadRequest},
		"no callback":           {s, `{"scope":"o/r"}`, http.StatusBadRequest},
		"unknown field":         {s, `{"scope":"o/r","x":1}`, http.StatusBadRequest},
		"no secret":             {noSecret, `{"scope":"o/r","callback_url":"https://m.example/h"}`, http.StatusConflict},
	} {
		if got := send(c.srv.Handler(), http.MethodPost, "/api/integrations/webhooks/setup", c.body).Code; got != c.status {
			t.Errorf("%s: %d, want %d", name, got, c.status)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/integrations/webhooks/setup", strings.NewReader(`{"scope":"o/r"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("content type: %d", rec.Code)
	}
}

func TestWebhookSetupSurfacesMissingScopeAndFailsClosedOnAudit(t *testing.T) {
	t.Parallel()
	refuse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}))
	defer refuse.Close()
	st := &fakeStore{}
	s := newHookSetupServer(t, refuse, &hookHub{fakeHub: newFakeHub()}, st, []byte("0123456789abcdef-secret"))
	rec := send(s.Handler(), http.MethodPost, "/api/integrations/webhooks/setup", `{"scope":"o/r","callback_url":"https://m.example/h"}`)
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "admin:repo_hook") {
		t.Fatalf("missing scope: %d %s", rec.Code, rec.Body.String())
	}
	if got := st.auditActions(); !slices.Equal(got, []string{"webhook.setup", "webhook.setup.failed"}) {
		t.Fatalf("audit = %v", got)
	}
	called := &fakeGitHubHooks{}
	gh := httptest.NewServer(called)
	defer gh.Close()
	down := &fakeStore{auditErr: context.DeadlineExceeded}
	s = newHookSetupServer(t, gh, &hookHub{fakeHub: newFakeHub()}, down, []byte("0123456789abcdef-secret"))
	rec = send(s.Handler(), http.MethodPost, "/api/integrations/webhooks/setup", `{"scope":"o/r","callback_url":"https://m.example/h"}`)
	if rec.Code != http.StatusInternalServerError || len(called.calls) != 0 {
		t.Fatalf("audit down: %d, GitHub calls %v", rec.Code, called.calls)
	}
}

func TestWebhookSetupIsAdminOnlyInTeamMode(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	post := func(target string, c *http.Cookie) int {
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(`{"scope":"o/web"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", ssoPublicURL)
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, target := range []string{"/api/integrations/webhooks/setup", "/api/integrations/webhooks/verify"} {
		if got := post(target, nil); got != http.StatusUnauthorized {
			t.Errorf("%s anonymous: %d", target, got)
		}
		if got := post(target, carol); got != http.StatusNotFound {
			t.Errorf("%s contractor: %d", target, got)
		}
		if got := post(target, alice); got != http.StatusConflict {
			t.Errorf("%s admin without secret or credential: %d", target, got)
		}
	}
	if got := f.get("/api/integrations/webhooks", carol).Code; got != http.StatusNotFound {
		t.Errorf("health contractor: %d", got)
	}
	if got := f.get("/api/integrations/webhooks", alice).Code; got != http.StatusOK {
		t.Errorf("health admin: %d", got)
	}
}

func TestWebhookHealthCountsDeliveriesPerRepository(t *testing.T) {
	t.Parallel()
	seen := time.Unix(1700000000, 0)
	hub := &hookHub{fakeHub: newFakeHub(), sources: []live.SourceInfo{
		{Repo: "o/r", Source: live.SourceWebhook, LastDelivery: seen, PollInterval: 10 * time.Minute},
		{Repo: "o/q", Source: live.SourcePolling, PollInterval: 3 * time.Second},
	}}
	h := newHookServer(t, hub, Options{Mode: core.ModeServer, WebhookSecret: webhookSecret, Repos: []string{"o/*"}}).Handler()
	postWebhook(h, "workflow_job", "d1", sign(webhookSecret, []byte(jobPayload)), jobPayload)
	postWebhook(h, "workflow_job", "d2", sign([]byte("wrong"), []byte(jobPayload)), jobPayload)
	postWebhook(h, "workflow_job", "d3", "sha256=00", jobPayload)
	doc := decode(t, send(h, http.MethodGet, "/api/integrations/webhooks", ""))
	totals := doc["totals"].(map[string]any)
	if totals["accepted"] != float64(1) || totals["signature_mismatches"] != float64(2) {
		t.Fatalf("totals = %v", totals)
	}
	rows := doc["repos"].([]any)
	q, r := rows[0].(map[string]any), rows[1].(map[string]any)
	if r["repo"] != "o/r" || r["status"] != "healthy" || r["accepted"] != float64(1) || r["signature_mismatches"] != float64(1) || r["last_delivery"] == nil {
		t.Fatalf("healthy row = %v", r)
	}
	if q["status"] != "none" || q["accepted"] != float64(0) || q["poll_interval_s"] != float64(3) {
		t.Fatalf("polling row = %v", q)
	}
	if doc["configured"] != true || doc["can_manage"] != false {
		t.Fatalf("view = %v", doc)
	}
}

func TestMCPWebhookHealthReadsOnlyReadableRepositories(t *testing.T) {
	t.Parallel()
	seen := time.Unix(1700000000, 0)
	hub := &hookHub{fakeHub: newFakeHub(), sources: []live.SourceInfo{
		{Repo: "o/r", Source: live.SourceWebhook, LastDelivery: seen},
		{Repo: "other/x", Source: live.SourcePolling},
	}}
	s := New(Deps{Hub: hub, Store: &fakeStore{}, UI: testUI, Now: func() time.Time { return seen }}, Options{Mode: core.ModeLocal, IngestToken: "tok", Repos: []string{"o/*"}})
	h := s.Handler()
	text, isErr := toolText(t, mcpPostReq(h, mcpCall("get_webhook_health", `{}`), withToken))
	if isErr || !strings.Contains(text, `"repo":"o/r"`) || strings.Contains(text, "other/x") || !strings.Contains(text, `"status":"healthy"`) {
		t.Fatalf("all = %s", text)
	}
	text, isErr = toolText(t, mcpPostReq(h, mcpCall("get_webhook_health", `{"repo":"o/r"}`), withToken))
	if isErr || !strings.Contains(text, `"repo":"o/r"`) {
		t.Fatalf("one = %s", text)
	}
	if text, isErr = toolText(t, mcpPostReq(h, mcpCall("get_webhook_health", `{"repo":"other/x"}`), withToken)); !isErr || !strings.Contains(text, "not found") {
		t.Fatalf("denied = %s", text)
	}
}
