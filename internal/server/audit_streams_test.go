package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auditstream"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

func streamConfig(t *testing.T, address string) srvconfig.Config {
	t.Helper()
	cfg, err := srvconfig.ParseConfig(strings.NewReader(strings.Replace(simpleConfigJSON, "%s", fmt.Sprintf(`, "audit": {"streams": [
    {"id": "siem", "kind": "https", "address": %q, "token_env": "MITOSHI_AUDIT_TOKEN", "scheme": "Splunk"}]}`, address), 1)))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func streamSecrets(t *testing.T, cfg srvconfig.Config) srvconfig.Secrets {
	t.Helper()
	secrets, err := cfg.Resolve(func(name string) string {
		return map[string]string{
			"MITOSHI_WEBHOOK_SECRET": "w", "MITOSHI_CLIENT_SECRET": "c", "MITOSHI_SESSION_KEY": strings.Repeat("k", 32), "MITOSHI_AUDIT_TOKEN": "audit-token",
		}[name]
	})
	if err != nil {
		t.Fatal(err)
	}
	return secrets
}

func TestTheAuditLogLeavesAndSaysHowFarBehindItIs(t *testing.T) {
	t.Parallel()
	var down atomic.Bool
	got := make(chan string, 64)
	siem := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if down.Load() || r.Header.Get("Authorization") != "Splunk audit-token" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		got <- string(body)
	}))
	t.Cleanup(siem.Close)
	cfg := streamConfig(t, siem.URL)
	f := newOpenFixture(t, rbac.Binding{Provider: auth.LegacyIDPID, Group: "audit", Role: "auditor", WithoutGitHub: true}, testersOpenWeb)
	streams, err := auditStreams(cfg, streamSecrets(t, cfg), f.store, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	policy := rbac.BindingsPolicy()
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Store: f.store, Now: func() time.Time { return f.now }, AuditStreams: streams, PlatformMetrics: streams.WriteMetrics}, Options{
		Mode: core.ModeServer, Auth: f.auth, Policy: policy, Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: policy}, Repos: []string{"o/web"}, SecureCookies: true, IngestToken: "scrape",
	})
	otto, _ := f.arrive(t, "otto", "audit")
	tess, _ := f.arrive(t, "tess", "testers")
	get := func(target string, c *http.Cookie) *httptest.ResponseRecorder {
		return do(s.Handler(), http.MethodGet, target, func(r *http.Request) {
			if c != nil {
				r.AddCookie(c)
			}
			r.Header.Set("Authorization", "Bearer scrape")
		})
	}
	state := func() auditstream.Status {
		t.Helper()
		rec := get("/api/admin/audit/streams", otto)
		var doc struct {
			Streams []auditstream.Status `json:"streams"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || len(doc.Streams) != 1 || strings.Contains(rec.Body.String(), "audit-token") {
			t.Fatalf("streams = %d %s", rec.Code, rec.Body)
		}
		return doc.Streams[0]
	}
	if st := state(); st.State != auditstream.StateWaiting || st.Kind != "https" || "http://"+st.Target != siem.URL {
		t.Errorf("before the start: %+v", st)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go runAuditStreams(ctx, nil, streams)
	untilItHappens(t, func() bool { return state().State != auditstream.StateWaiting })
	if rec := get("/api/runs?repo=o/web", tess); rec.Code != http.StatusOK {
		t.Fatalf("runs = %d %s", rec.Code, rec.Body)
	}
	for text := ""; !strings.Contains(text, `"action":"read_runs"`) || !strings.Contains(text, `"action":"audit.stream.added"`); {
		select {
		case more := <-got:
			text += more
		case <-time.After(20 * time.Second):
			t.Fatalf("the rows did not arrive: %s", text)
		}
	}
	down.Store(true)
	get("/api/runs?repo=o/other", tess)
	untilItHappens(t, func() bool {
		st := state()
		return st.State == auditstream.StateFailing && st.Rows > 0 && st.Error == "the other side answered HTTP 403"
	})
	if rec := get("/metrics", nil); !strings.Contains(rec.Body.String(), `mitoshi_audit_stream_failing{stream="siem"} 1`) || !strings.Contains(rec.Body.String(), `mitoshi_audit_stream_behind_rows{stream="siem"} `) {
		t.Errorf("metrics = %d %s", rec.Code, rec.Body)
	}
	if rec := get("/api/admin/audit/streams", tess); rec.Code != http.StatusNotFound {
		t.Errorf("a viewer reads the streams: %d", rec.Code)
	}
}

func untilItHappens(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("it never happened")
}

func TestAStreamNeedsItsToken(t *testing.T) {
	t.Parallel()
	cfg := streamConfig(t, "https://siem.example.org/services/collector/event")
	if _, err := cfg.Resolve(func(name string) string {
		return map[string]string{"MITOSHI_WEBHOOK_SECRET": "w", "MITOSHI_CLIENT_SECRET": "c", "MITOSHI_SESSION_KEY": strings.Repeat("k", 32)}[name]
	}); err == nil || !strings.Contains(err.Error(), "MITOSHI_AUDIT_TOKEN is empty") {
		t.Fatalf("err = %v", err)
	}
	for _, bad := range []string{`"token": "secret"`, `"token_env": "not a name"`, `"token_env": "A", "token_file": "/b"`} {
		doc := strings.Replace(simpleConfigJSON, "%s", `, "audit": {"streams": [{"id": "siem", "kind": "https", "address": "https://siem.example.org/x", `+bad+`}]}`, 1)
		if _, err := srvconfig.ParseConfig(strings.NewReader(doc)); err == nil {
			t.Errorf("%s is accepted", bad)
		}
	}
}
