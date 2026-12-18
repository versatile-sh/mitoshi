package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var webhookSecret = []byte("whsec-test")

func sign(secret, body []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

const runPayload = `{"action":"requested","workflow_run":{"id":42,"run_attempt":1},"repository":{"full_name":"o/r"}}`

func postWebhook(h http.Handler, event, delivery, sig string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/webhook", bytes.NewReader([]byte(body)))
	req.Header.Set("X-GitHub-Event", event)
	req.Header.Set("X-GitHub-Delivery", delivery)
	req.Header.Set("X-Hub-Signature-256", sig)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWebhook(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	st := &fakeStore{}
	s := newTestServer(t, hub, st, Options{Mode: ModeServer, WebhookSecret: webhookSecret})
	h := s.Handler()
	good := sign(webhookSecret, []byte(runPayload))

	if rec := postWebhook(h, "workflow_run", "d-bad", sign([]byte("other"), []byte(runPayload)), runPayload); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad signature: %d", rec.Code)
	}
	if rec := postWebhook(h, "workflow_run", "d-none", "", runPayload); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing signature: %d", rec.Code)
	}
	if hub.touchedCount() != 0 {
		t.Fatal("touched on rejected delivery")
	}

	rec := postWebhook(h, "workflow_run", "d-1", good, runPayload)
	if rec.Code != http.StatusAccepted || hub.touchedCount() != 1 {
		t.Fatalf("good delivery: %d touched=%d", rec.Code, hub.touchedCount())
	}
	rec = postWebhook(h, "workflow_run", "d-1", good, runPayload)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), "duplicate") || hub.touchedCount() != 1 {
		t.Fatalf("duplicate delivery: %d %s touched=%d", rec.Code, rec.Body.String(), hub.touchedCount())
	}
	if got := st.auditActions(); len(got) != 1 || got[0] != "webhook.workflow_run" {
		t.Fatalf("audit = %v", got)
	}
}

func TestWebhookIgnoresRepoOutsideAllowlist(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	s := newTestServer(t, hub, nil, Options{Mode: ModeServer, WebhookSecret: webhookSecret, Repos: []string{"other/*"}})
	rec := postWebhook(s.Handler(), "workflow_run", "d-9", sign(webhookSecret, []byte(runPayload)), runPayload)
	if rec.Code != http.StatusAccepted || hub.touchedCount() != 0 {
		t.Fatalf("%d touched=%d", rec.Code, hub.touchedCount())
	}
}

func TestWebhookDisabledInLocalMode(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	if rec := postWebhook(s.Handler(), "workflow_run", "d", "x", runPayload); rec.Code != http.StatusNotFound {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestWebhookBodyLimit(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{Mode: ModeServer, WebhookSecret: webhookSecret})
	big := strings.Repeat("a", maxWebhookBody+1)
	if rec := postWebhook(s.Handler(), "workflow_run", "d", sign(webhookSecret, []byte("x")), big); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestLRUBoundedAndRecency(t *testing.T) {
	t.Parallel()
	l := newLRU(2)
	if l.seen("a") || l.seen("b") {
		t.Fatal("fresh keys reported seen")
	}
	if !l.seen("a") {
		t.Fatal("a not remembered")
	}
	l.seen("c")
	if !l.seen("a") {
		t.Fatal("recent key evicted")
	}
	if l.seen("b") {
		t.Fatal("least recent key kept")
	}
}

func TestPullRequestWebhookDropsThePRCache(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	prs := &fakePRs{list: []model.PRSummary{{Repo: "o/r", Number: 7, State: "open", Checks: model.Rollup(nil)}}}
	s := prServer(t, hub, prs, Options{Mode: ModeServer, WebhookSecret: webhookSecret}, nil)
	h := s.Handler()
	for range 2 {
		do(h, http.MethodGet, "/api/prs?repo=o/r", nil)
	}
	if prs.listHits != 1 {
		t.Fatalf("list served from the source %d times before the webhook", prs.listHits)
	}
	body := `{"action":"synchronize","repository":{"full_name":"o/r"}}`
	if rec := postWebhook(h, "pull_request", "d-pr", sign(webhookSecret, []byte(body)), body); rec.Code != http.StatusAccepted {
		t.Fatalf("pull_request delivery: %d", rec.Code)
	}
	do(h, http.MethodGet, "/api/prs?repo=o/r", nil)
	if prs.listHits != 2 {
		t.Fatalf("list not re-read after pull_request: source hits = %d", prs.listHits)
	}
	if hub.touchedCount() != 1 {
		t.Fatalf("touched = %d, want the runs list refreshed once", hub.touchedCount())
	}
}

func TestWebhookRejectsMalformedSignatureBeforeReadingTheBody(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{Mode: ModeServer, WebhookSecret: webhookSecret})
	big := strings.Repeat("a", maxWebhookBody+1)
	for _, sig := range []string{"", "x", "sha256=zz", "sha1=" + strings.Repeat("a", 40)} {
		if rec := postWebhook(s.Handler(), "workflow_run", "d", sig, big); rec.Code != http.StatusUnauthorized {
			t.Errorf("signature %q: %d, want 401", sig, rec.Code)
		}
	}
}

func TestWebhookIsRateLimitedPerClient(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{Mode: ModeServer, WebhookSecret: webhookSecret})
	limited := false
	for i := 0; i < 100 && !limited; i++ {
		limited = postWebhook(s.Handler(), "workflow_run", "d", "", runPayload).Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("a flood of webhook posts from one client must be rate limited")
	}
}
