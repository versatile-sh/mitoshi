package server

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
)

type hookHub struct {
	*fakeHub
	hmu     sync.Mutex
	hooks   []github.Hook
	sources []live.SourceInfo
}

func (h *hookHub) ApplyHook(hook github.Hook) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	h.hooks = append(h.hooks, hook)
}

func (h *hookHub) Sources() []live.SourceInfo { return h.sources }

func (h *hookHub) applied() []github.Hook {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	return append([]github.Hook(nil), h.hooks...)
}

func newHookServer(t *testing.T, hub *hookHub, opt Options) *Server {
	t.Helper()
	if opt.Repos == nil {
		opt.Repos = []string{"o/r"}
	}
	return New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return time.Unix(1700000000, 0) }}, opt)
}

const (
	jobPayload  = `{"action":"in_progress","repository":{"full_name":"o/r"},"workflow_job":{"id":5,"run_id":42,"run_attempt":1,"name":"test (1)","status":"in_progress","steps":[{"number":1,"name":"Set up job","status":"completed","conclusion":"success"}]}}`
	prPayload   = `{"action":"opened","repository":{"full_name":"o/r"}}`
	fullPayload = `{"action":"completed","repository":{"full_name":"o/r"},"workflow_run":{"id":42,"name":"ci","run_attempt":1,"status":"completed","conclusion":"success"}}`
)

func TestWebhookAppliesParsedPayloadsToTheHub(t *testing.T) {
	t.Parallel()
	hub := &hookHub{fakeHub: newFakeHub()}
	h := newHookServer(t, hub, Options{Mode: core.ModeServer, WebhookSecret: webhookSecret}).Handler()
	for i, tc := range []struct{ event, body string }{
		{"workflow_job", jobPayload}, {"pull_request", prPayload}, {"workflow_run", fullPayload},
	} {
		id := string(rune('a' + i))
		if rec := postWebhook(h, tc.event, id, sign(webhookSecret, []byte(tc.body)), tc.body); rec.Code != http.StatusAccepted {
			t.Fatalf("%s: %d", tc.event, rec.Code)
		}
	}
	got := hub.applied()
	if len(got) != 2 || got[0].Job == nil || got[0].Ref.ID != 42 || got[1].Run == nil || got[1].Run.Conclusion != "success" {
		t.Fatalf("applied = %+v", got)
	}
	if hub.touchedCount() != 1 {
		t.Fatalf("touched = %d, want only the pull_request refresh", hub.touchedCount())
	}
}

func TestWebhookDuplicateAndBadSignatureNeverReachTheHub(t *testing.T) {
	t.Parallel()
	hub := &hookHub{fakeHub: newFakeHub()}
	h := newHookServer(t, hub, Options{Mode: core.ModeServer, WebhookSecret: webhookSecret}).Handler()
	good := sign(webhookSecret, []byte(jobPayload))
	postWebhook(h, "workflow_job", "d1", good, jobPayload)
	postWebhook(h, "workflow_job", "d1", good, jobPayload)
	postWebhook(h, "workflow_job", "d2", sign([]byte("other"), []byte(jobPayload)), jobPayload)
	if n := len(hub.applied()); n != 1 {
		t.Fatalf("applied %d", n)
	}
}

func TestWebhookOutsideAllowlistIsNotApplied(t *testing.T) {
	t.Parallel()
	hub := &hookHub{fakeHub: newFakeHub()}
	h := newHookServer(t, hub, Options{Mode: core.ModeServer, WebhookSecret: webhookSecret, Repos: []string{"other/*"}}).Handler()
	postWebhook(h, "workflow_job", "d1", sign(webhookSecret, []byte(jobPayload)), jobPayload)
	if n := len(hub.applied()); n != 0 {
		t.Fatalf("applied %d", n)
	}
}

func TestLocalModeAcceptsForwardedWebhooksOnlyWithASecret(t *testing.T) {
	t.Parallel()
	hub := &hookHub{fakeHub: newFakeHub()}
	h := newHookServer(t, hub, Options{Mode: core.ModeLocal, WebhookSecret: webhookSecret}).Handler()
	if rec := postWebhook(h, "workflow_job", "d1", sign(webhookSecret, []byte(jobPayload)), jobPayload); rec.Code != http.StatusAccepted {
		t.Fatalf("signed forward: %d", rec.Code)
	}
	if rec := postWebhook(h, "workflow_job", "d2", "sha256=00", jobPayload); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned forward: %d", rec.Code)
	}
	off := newHookServer(t, hub, Options{Mode: core.ModeLocal}).Handler()
	if rec := postWebhook(off, "workflow_job", "d3", "sha256=00", jobPayload); rec.Code != http.StatusNotFound {
		t.Fatalf("no secret: %d", rec.Code)
	}
}

func TestLocalWebhookSecretNeedsSixteenBytes(t *testing.T) {
	t.Parallel()
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == intake.LocalWebhookSecretEnv {
				return v
			}
			return ""
		}
	}
	if intake.LocalWebhookSecret(env("short")) != nil || intake.LocalWebhookSecret(env("")) != nil {
		t.Fatal("weak secret accepted")
	}
	if string(intake.LocalWebhookSecret(env("0123456789abcdef"))) != "0123456789abcdef" {
		t.Fatal("strong secret rejected")
	}
}

func TestIntegrationsListsTheSourceOfEachRepository(t *testing.T) {
	t.Parallel()
	seen := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	hub := &hookHub{fakeHub: newFakeHub(), sources: []live.SourceInfo{
		{Repo: "o/a", Source: live.SourceWebhook, LastDelivery: seen, PollInterval: 10 * time.Minute, CallsPerHour: 6},
		{Repo: "o/b", Source: live.SourcePolling, PollInterval: 3 * time.Second, CallsPerHour: 1200, RateLimitLow: true},
	}}
	h := newHookServer(t, hub, Options{Mode: core.ModeLocal}).Handler()
	rows := decode(t, send(h, http.MethodGet, "/api/integrations", ""))["sources"].([]any)
	if len(rows) != 2 {
		t.Fatalf("sources = %v", rows)
	}
	a, b := rows[0].(map[string]any), rows[1].(map[string]any)
	if a["source"] != "webhook" || a["last_delivery"] != "2026-12-18T12:00:00Z" || a["poll_interval_s"] != float64(600) || a["api_calls_per_hour"] != float64(6) {
		t.Fatalf("webhook row = %v", a)
	}
	if b["source"] != "polling" || b["last_delivery"] != nil || b["rate_limit_low"] != true || b["api_calls_per_hour"] != float64(1200) {
		t.Fatalf("polling row = %v", b)
	}
}

func TestIntegrationsSourcesEmptyWhenHubHasNone(t *testing.T) {
	t.Parallel()
	h := newHookServer(t, &hookHub{fakeHub: newFakeHub()}, Options{Mode: core.ModeLocal}).Handler()
	if rows := decode(t, send(h, http.MethodGet, "/api/integrations", ""))["sources"].([]any); len(rows) != 0 {
		t.Fatalf("sources = %v", rows)
	}
}

func TestWithTuningUsesDefaultsAndFileValues(t *testing.T) {
	t.Parallel()
	o := intake.WithTuning(live.Options{}, config.Polling{})
	if o.Reconcile != 10*time.Minute || o.IdleMax != 5*time.Minute {
		t.Fatalf("defaults = %v %v", o.Reconcile, o.IdleMax)
	}
	o = intake.WithTuning(live.Options{}, config.Polling{ReconcileS: 120, IdleMaxS: 30, HookWindowS: 60})
	if o.Reconcile != 2*time.Minute || o.IdleMax != 30*time.Second || o.HookTTL != time.Minute {
		t.Fatalf("file = %v %v %v", o.Reconcile, o.IdleMax, o.HookTTL)
	}
}
