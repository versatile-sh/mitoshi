package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const govOrigin = "https://va.example.com"

func govAdmin(t *testing.T) (*bindingFixture, *http.Cookie) {
	t.Helper()
	f := newBindingFixture(t, []rbac.Binding{
		{Provider: "github", GitHubTeam: "acme/platform", Role: "admin"},
		{Provider: "github", GitHubOrg: "acme", Role: "viewer"},
	}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}, Teams: []string{"acme/platform"}}, nil)
	f.readable["tok-alice|o/web"] = true
	return f, login(t, f.authFixture, f.h)
}

func govViewer(t *testing.T) (*bindingFixture, *http.Cookie) {
	t.Helper()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	return f, login(t, f.authFixture, f.h)
}

func govEntries(st *fakeStore, action string) []model.AuditEntry {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []model.AuditEntry
	for _, e := range st.audits {
		if e.Action == action {
			out = append(out, e)
		}
	}
	return out
}

func govWrite(c *http.Cookie, origin string) func(*http.Request) {
	return func(r *http.Request) {
		if c != nil {
			r.AddCookie(c)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
	}
}

var govWrites = []struct{ method, path, body string }{
	{http.MethodPatch, "/api/settings", `{}`},
	{http.MethodPost, "/api/settings/ingest-token/rotate", `{}`},
	{http.MethodPost, "/api/settings/cache/clear", `{}`},
	{http.MethodPut, "/api/admin/access/bindings", `{"bindings":[]}`},
	{http.MethodPost, "/api/admin/access/revoke", `{"login":"x"}`},
	{http.MethodPost, "/api/admin/access/release", `{"login":"x","sub":"x"}`},
	{http.MethodPost, "/api/admin/policy/check", `{}`},
	{http.MethodPut, "/api/admin/ai", `{"version":0,"setting":{}}`},
	{http.MethodPost, "/auth/logout", ``},
}

func TestSecurityHeadersAreComplete(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		opt  Options
		tls  bool
	}{{"local", Options{}, false}, {"tls", Options{SecureCookies: true}, true}} {
		s := newTestServer(t, newFakeHub(), nil, tc.opt)
		for _, target := range []string{"/", "/api/config", "/healthz", "/assets/app.js", "/nope"} {
			h := do(s.Handler(), http.MethodGet, target, nil).Header()
			for k, want := range map[string]string{
				"X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer", "X-Content-Type-Options": "nosniff",
				"Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin",
			} {
				if got := h.Get(k); got != want {
					t.Errorf("%s %s: %s = %q, want %q", tc.name, target, k, got, want)
				}
			}
			if !strings.Contains(h.Get("Permissions-Policy"), "camera=()") || !strings.Contains(h.Get("Permissions-Policy"), "geolocation=()") {
				t.Errorf("%s %s: permissions policy = %q", tc.name, target, h.Get("Permissions-Policy"))
			}
			csp := h.Get("Content-Security-Policy")
			for _, want := range []string{"script-src 'self';", "object-src 'none'", "frame-ancestors 'none'", "base-uri 'none'", "form-action 'self'"} {
				if !strings.Contains(csp, want) {
					t.Errorf("%s %s: csp lacks %q: %s", tc.name, target, want, csp)
				}
			}
			if !strings.Contains(csp, "style-src 'self' 'unsafe-hashes' 'sha256-") || strings.Contains(csp, "unsafe-inline") {
				t.Errorf("%s %s: csp allows inline styles: %s", tc.name, target, csp)
			}
			if strings.Contains(csp, "unsafe-eval") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
				t.Errorf("%s %s: csp allows inline or eval scripts: %s", tc.name, target, csp)
			}
			if got := h.Get("Strict-Transport-Security"); (got != "") != tc.tls || (tc.tls && got != guard.HSTSValue) {
				t.Errorf("%s %s: hsts = %q", tc.name, target, got)
			}
			if got := strings.Contains(csp, "upgrade-insecure-requests"); got != tc.tls {
				t.Errorf("%s %s: upgrade-insecure-requests = %v", tc.name, target, got)
			}
		}
	}
}

func TestAdminMutationsAreAuditedWithRequestIDAndSourceIP(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	hdr := func(r *http.Request) {
		govWrite(c, govOrigin)(r)
		r.Header.Set(httpx.RequestIDHeader, "req-0123456789")
	}
	next := `{"bindings":[{"provider":"github","github_team":"acme/platform","role":"admin"},{"provider":"github","github_org":"acme","role":"maintainer"}]}`
	for _, tc := range []struct{ method, path, body, action string }{
		{http.MethodPost, "/api/settings/cache/clear", `{}`, "settings.cache.clear"},
		{http.MethodPost, "/api/admin/access/revoke", `{"login":"nobody"}`, "access.revoke"},
		{http.MethodPut, "/api/admin/access/bindings", next, "access.bindings.replace"},
	} {
		if code, body := doBody(f.h, tc.method, tc.path, tc.body, hdr); code != http.StatusOK {
			t.Fatalf("%s: %d %s", tc.path, code, body)
		}
		got := govEntries(f.st, tc.action)
		if len(got) != 1 {
			t.Fatalf("%s: %d audit entries", tc.action, len(got))
		}
		for _, want := range []string{"req=req-0123456789", "ip=192.0.2.1"} {
			if !strings.Contains(got[0].Detail, want) {
				t.Errorf("%s detail %q lacks %q", tc.action, got[0].Detail, want)
			}
		}
		if got[0].Actor == "" {
			t.Errorf("%s has no actor", tc.action)
		}
	}
	d := govEntries(f.st, "access.bindings.replace")[0].Detail
	if !strings.Contains(d, "before_digest=") || !strings.Contains(d, "after_digest=") {
		t.Fatalf("bindings audit lacks digests: %q", d)
	}
	before := strings.Fields(strings.SplitN(d, "before_digest=", 2)[1])[0]
	after := strings.Fields(strings.SplitN(d, "after_digest=", 2)[1])[0]
	if before == after {
		t.Fatalf("a changed binding set kept the same digest %s", before)
	}
	if !strings.Contains(govEntries(f.st, "settings.cache.clear")[0].Detail, "entries_before=") {
		t.Errorf("cache clear detail = %q", govEntries(f.st, "settings.cache.clear")[0].Detail)
	}
}

func TestSettingsAndTokenChangesCarryDigests(t *testing.T) {
	t.Parallel()
	fk := &liveFake{}
	published := ""
	hooks := fk.hooks(seedFile(t))
	hooks.PublishToken = func(tok string) (string, error) { published = tok; return "/tmp/ingest", nil }
	s, st := newSettingsServer(t, hooks, Options{Mode: core.ModeLocal})
	s.guard.SetIngestToken("old-secret-token")
	h := s.Handler()
	if rec := send(h, http.MethodPost, "/api/settings/ingest-token/rotate", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("rotate: %d %s", rec.Code, rec.Body)
	}
	rot := govEntries(st, "settings.ingest_token.rotate")
	if len(rot) != 1 || !strings.Contains(rot[0].Detail, "outcome=ok") || !strings.Contains(rot[0].Detail, "before_digest=") || !strings.Contains(rot[0].Detail, "after_digest=") {
		t.Fatalf("rotate audit = %+v", rot)
	}
	for _, secret := range []string{"old-secret-token", published} {
		if secret != "" && strings.Contains(rot[0].Detail, secret) {
			t.Fatalf("the audit detail leaks a token: %q", rot[0].Detail)
		}
	}
	if httpx.Fingerprint("a") == httpx.Fingerprint("b") || httpx.Fingerprint("") != "none" {
		t.Fatal("fingerprint must distinguish tokens and name the empty one")
	}
}

func TestCookieAuthenticatedWritesNeedASameOrigin(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	for _, w := range govWrites {
		for name, origin := range map[string]string{"no origin": "", "foreign origin": "https://evil.example", "null origin": "null"} {
			if code, _ := doBody(f.h, w.method, w.path, w.body, govWrite(c, origin)); code != http.StatusForbidden {
				t.Errorf("%s %s with %s: %d, want 403", w.method, w.path, name, code)
			}
		}
	}
	if len(govEntries(f.st, "csrf.denied")) == 0 {
		t.Fatalf("csrf denials were not audited: %v", f.st.auditActions())
	}
	if code, _ := doBody(f.h, http.MethodPost, "/api/ingest?repo=o/web&run_id=1&run_attempt=1", "", govWrite(c, "")); code != http.StatusUnauthorized {
		t.Fatalf("token endpoints ignore the cookie and answer 401, got %d", code)
	}
}

func TestWritesWithoutACookieAreUnauthenticated(t *testing.T) {
	t.Parallel()
	f, _ := govAdmin(t)
	for _, w := range govWrites[:5] {
		if code, _ := doBody(f.h, w.method, w.path, w.body, govWrite(nil, govOrigin)); code != http.StatusUnauthorized {
			t.Errorf("%s %s anonymous: %d, want 401", w.method, w.path, code)
		}
	}
}

func TestEveryReadRouteRejectsAnonymousCallersInTeamMode(t *testing.T) {
	t.Parallel()
	f, _ := govAdmin(t)
	for _, target := range []string{
		"/api/runs?repo=o/web", "/api/run?repo=o/web&id=1", "/api/run/samples?repo=o/web&id=1&job=1",
		"/api/run/analysis?repo=o/web&id=1", "/api/run/logs?repo=o/web&id=1&job=1", "/api/run/cache?repo=o/web&id=1", "/api/run/diagnosis?repo=o/web&id=1",
		"/api/run/graph?repo=o/web&id=1", "/api/trends?repo=o/web", "/api/overview", "/api/logs?query=x", "/api/logs/around?repo=o/web&id=1&job=1&at=2026-12-01T10:00:00Z", "/api/findings", "/api/failures", "/api/stats", "/api/queue", "/api/tests", "/api/tests/timings?repo=o/web",
		"/api/prs?repo=o/web", "/api/pr?repo=o/web&number=1", "/api/stream?repo=o/web", "/api/settings", "/api/integrations",
		"/api/setup", "/api/retention", "/api/alerting", "/api/alerting/recent", "/api/extensions", "/api/panel?panel=x:y", "/api/admin/audit", "/api/admin/audit/verify", "/api/admin/audit/export",
		"/api/admin/policy/rules", "/api/admin/compliance", "/api/admin/access", "/api/admin/access/resolve?provider=github", "/metrics",
	} {
		if code := do(f.h, http.MethodGet, target, nil).Code; code != http.StatusUnauthorized {
			t.Errorf("anonymous GET %s: %d, want 401", target, code)
		}
	}
	for _, target := range []string{"/healthz", "/api/auth/providers", "/api/config"} {
		if code := do(f.h, http.MethodGet, target, nil).Code; code != http.StatusOK {
			t.Errorf("public GET %s: %d, want 200", target, code)
		}
	}
	var cfg map[string]any
	if err := json.Unmarshal(do(f.h, http.MethodGet, "/api/config", nil).Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if repos, _ := cfg["repos"].([]any); len(repos) != 0 || cfg["user"] != nil {
		t.Fatalf("anonymous config leaks repositories or a user: %v", cfg)
	}
}

func TestViewerSessionCannotReachAdminRoutes(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	get := func(target string) int {
		return do(f.h, http.MethodGet, target, func(r *http.Request) { r.AddCookie(c) }).Code
	}
	for _, target := range []string{
		"/api/settings", "/api/integrations", "/api/admin/audit", "/api/admin/audit/verify", "/api/admin/audit/export",
		"/api/admin/policy/rules", "/api/admin/compliance", "/api/admin/access", "/api/admin/access/resolve?provider=github",
	} {
		if code := get(target); code != http.StatusNotFound {
			t.Errorf("viewer GET %s: %d, want 404", target, code)
		}
	}
	if code := get("/metrics"); code != http.StatusUnauthorized {
		t.Errorf("viewer GET /metrics: %d, want 401", code)
	}
	for _, w := range govWrites[:5] {
		if code, _ := doBody(f.h, w.method, w.path, w.body, govWrite(c, govOrigin)); code != http.StatusNotFound {
			t.Errorf("viewer %s %s: %d, want 404", w.method, w.path, code)
		}
	}
	if code := get("/api/runs?repo=o/web"); code != http.StatusOK {
		t.Errorf("viewer reads runs: %d", code)
	}
}

func TestMetricsNeedTheIngestTokenOrAnAdmin(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	f.srv.guard.SetIngestToken("scrape-token-0123456789")
	for name, tc := range map[string]struct {
		mutate func(*http.Request)
		want   int
	}{
		"anonymous":    {nil, http.StatusUnauthorized},
		"wrong token":  {func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }, http.StatusUnauthorized},
		"ingest token": {func(r *http.Request) { r.Header.Set("Authorization", "Bearer scrape-token-0123456789") }, http.StatusOK},
		"admin":        {func(r *http.Request) { r.AddCookie(c) }, http.StatusOK},
	} {
		if got := do(f.h, http.MethodGet, "/metrics", tc.mutate).Code; got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
}

func TestAMonitoringSystemReadsTheMetricsAndNothingElse(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	if rec := tokenCall(f, c, http.MethodPut, "/api/admin/service-accounts/monitoring", `{"role":"viewer"}`); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("service account: %d %s", rec.Code, rec.Body)
	}
	issue := func(body string) issuedToken {
		rec := tokenCall(f, c, http.MethodPost, "/api/admin/service-accounts/monitoring/tokens", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("token: %d %s", rec.Code, rec.Body)
		}
		return decodeIssued(t, rec)
	}
	scrape := issue(`{"name":"scrape","scopes":["metrics"]}`)
	for name, tc := range map[string]struct {
		secret, method, path string
		want                 int
	}{
		"metrics":             {scrape.Secret, http.MethodGet, "/metrics", http.StatusOK},
		"runs":                {scrape.Secret, http.MethodGet, "/api/runs?repo=o/web", http.StatusForbidden},
		"samples":             {scrape.Secret, http.MethodPost, "/api/ingest", http.StatusUnauthorized},
		"one repository":      {issue(`{"name":"x","scopes":["metrics"],"repos":["o/web"]}`).Secret, http.MethodGet, "/metrics", http.StatusUnauthorized},
		"another scope":       {issue(`{"name":"y","scopes":["read"]}`).Secret, http.MethodGet, "/metrics", http.StatusUnauthorized},
		"the scope of before": {issue(`{"name":"z","scopes":["ingest"]}`).Secret, http.MethodGet, "/metrics", http.StatusOK},
	} {
		if got := bearerCall(f, tc.secret, tc.method, tc.path, "").Code; got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
	if rec := tokenCall(f, c, http.MethodDelete, "/api/admin/tokens/"+scrape.ID, ""); rec.Code != http.StatusOK {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	if got := bearerCall(f, scrape.Secret, http.MethodGet, "/metrics", "").Code; got != http.StatusUnauthorized {
		t.Errorf("a revoked token still reads the metrics: %d", got)
	}
}

func TestSessionRotatesWhenTheRoleChanges(t *testing.T) {
	t.Parallel()
	f, old := govViewer(t)
	const path = "/api/runs?repo=o/web"
	if err := f.auth.Bindings.Replace([]rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "maintainer"}}); err != nil {
		t.Fatal(err)
	}
	rec := do(f.h, http.MethodGet, path, func(r *http.Request) { r.AddCookie(old) })
	fresh := cookieNamed(rec, auth.SessionCookie)
	if rec.Code != http.StatusOK || fresh == nil || fresh.Value == old.Value || !fresh.HttpOnly || !fresh.Secure {
		t.Fatalf("role change: %d, cookie %+v", rec.Code, fresh)
	}
	if got := f.get(path, old); got != http.StatusOK {
		t.Fatalf("the old cookie must survive the grace window: %d", got)
	}
	if got := f.get(path, fresh); got != http.StatusOK {
		t.Fatalf("new cookie: %d", got)
	}
	if len(govEntries(f.st, "session.rotated")) != 1 {
		t.Fatalf("rotation not audited once: %v", f.st.auditActions())
	}
	f.now = f.now.Add(auth.RotateGrace + time.Second)
	if got := f.get(path, old); got != http.StatusUnauthorized {
		t.Fatalf("the old cookie must die after the grace window: %d", got)
	}
	if got := f.get(path, fresh); got != http.StatusOK {
		t.Fatalf("new cookie after grace: %d", got)
	}
}

func TestBearerSessionsAreNotRotatedByARoleChange(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	token := c.Value
	if err := f.auth.Bindings.Replace([]rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "maintainer"}}); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(10 * time.Minute)
	f.readable["tok-alice|o/web"] = true
	rec := do(f.h, http.MethodGet, "/api/runs?repo=o/web", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
	if rec.Code != http.StatusOK || cookieNamed(rec, auth.SessionCookie) != nil {
		t.Fatalf("bearer client: %d, cookie %v", rec.Code, cookieNamed(rec, auth.SessionCookie))
	}
	f.now = f.now.Add(10 * time.Minute)
	if got := do(f.h, http.MethodGet, "/api/runs?repo=o/web", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }).Code; got != http.StatusOK {
		t.Fatalf("a rotation would have locked the bearer client out: %d", got)
	}
}

func TestSessionLifetimeIsConfigurableAndIdleTimeoutApplies(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	f.auth.SessionTTL = 30 * time.Minute
	f.auth.IdleTimeout = 10 * time.Minute
	h := f.server(t, newFakeHub(), "o/r").Handler()
	f.readable["tok-alice|o/r"] = true
	c := login(t, f, h)
	if c.MaxAge != 1800 {
		t.Fatalf("cookie max age = %d, want 1800", c.MaxAge)
	}
	probe := func() int {
		return do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.AddCookie(c) }).Code
	}
	f.now = f.now.Add(9 * time.Minute)
	if got := probe(); got != http.StatusOK {
		t.Fatalf("active at 9 min: %d", got)
	}
	f.now = f.now.Add(9 * time.Minute)
	if got := probe(); got != http.StatusOK {
		t.Fatalf("activity must reset the idle clock: %d", got)
	}
	f.now = f.now.Add(11 * time.Minute)
	if got := probe(); got != http.StatusUnauthorized {
		t.Fatalf("idle for 11 min: %d, want 401", got)
	}
	if got := probe(); got != http.StatusUnauthorized {
		t.Fatalf("an idle session must stay dead: %d", got)
	}
}

func TestAbsoluteSessionTimeoutIsEnforced(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	f.auth.SessionTTL = 30 * time.Minute
	h := f.server(t, newFakeHub(), "o/r").Handler()
	f.readable["tok-alice|o/r"] = true
	c := login(t, f, h)
	for i := 0; i < 4; i++ {
		f.now = f.now.Add(6 * time.Minute)
		if got := do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.AddCookie(c) }).Code; got != http.StatusOK {
			t.Fatalf("minute %d: %d", (i+1)*6, got)
		}
	}
	f.now = f.now.Add(7 * time.Minute)
	if got := do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.AddCookie(c) }).Code; got != http.StatusUnauthorized {
		t.Fatalf("past the absolute limit: %d", got)
	}
}

func TestLogoutRevokesTheSessionServerSide(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	if code, _ := doBody(f.h, http.MethodPost, "/auth/logout", "", govWrite(c, govOrigin)); code != http.StatusOK {
		t.Fatalf("logout: %d", code)
	}
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusUnauthorized {
		t.Fatalf("a logged-out cookie still works: %d", got)
	}
	if len(govEntries(f.st, "logout")) != 1 {
		t.Fatalf("logout not audited: %v", f.st.auditActions())
	}
}

func TestDeniedDecisionsAreAuditedButRateLimited(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("carol", "o/web", "o/secret")
	for i := 0; i < 3*int(guard.DenyAuditBurst); i++ {
		if got := f.get("/api/runs?repo=o/secret", carol).Code; got != http.StatusNotFound {
			t.Fatalf("denied read: %d", got)
		}
	}
	n := 0
	for _, r := range f.auditRows(t, "o") {
		if strings.HasPrefix(r.Actor, "carol/carol") && r.Action == "read_runs" && strings.HasPrefix(r.Detail, "deny ") {
			n++
		}
	}
	if n == 0 || n > int(guard.DenyAuditBurst) {
		t.Fatalf("recorded %d denials, want between 1 and %d", n, int(guard.DenyAuditBurst))
	}
	if f.srv.metrics.AuditDropped.Load() == 0 {
		t.Fatal("dropped denials are not counted")
	}
}

func TestAnonymousProbesAreAuditedWithoutFloodingTheLog(t *testing.T) {
	t.Parallel()
	f, _ := govViewer(t)
	for i := 0; i < 3*int(guard.DenyAuditBurst); i++ {
		do(f.h, http.MethodGet, "/api/runs?repo=o/web", nil)
	}
	n := len(govEntries(f.st, "authz.unauthenticated"))
	if n == 0 || n > int(guard.DenyAuditBurst) {
		t.Fatalf("recorded %d unauthenticated probes, want between 1 and %d", n, int(guard.DenyAuditBurst))
	}
}

func TestBadCredentialsOnTokenEndpointsAreAudited(t *testing.T) {
	t.Parallel()
	st := &fakeStore{}
	s := newTestServer(t, newFakeHub(), st, Options{Mode: core.ModeServer, IngestToken: "right-token-0123456789", WebhookSecret: []byte("whsec")})
	h := s.Handler()
	do(h, http.MethodPost, "/api/ingest?repo=o/r&run_id=1&run_attempt=1", func(r *http.Request) { r.Header.Set("Authorization", "Bearer wrong") })
	do(h, http.MethodPost, "/api/mcp/report", func(r *http.Request) { r.Header.Set("Authorization", "Bearer wrong") })
	do(h, http.MethodPost, "/api/webhook", func(r *http.Request) { r.Header.Set("X-Hub-Signature-256", "sha256=00") })
	for _, action := range []string{"ingest.denied", "mcp.report.denied", "webhook.denied"} {
		got := govEntries(st, action)
		if len(got) != 1 || !strings.Contains(got[0].Detail, "ip=192.0.2.1") || strings.Contains(got[0].Detail, "wrong") {
			t.Errorf("%s audit = %+v", action, got)
		}
	}
}

func TestAuthEndpointsAreRateLimited(t *testing.T) {
	t.Parallel()
	f, _ := govViewer(t)
	var last *httptest.ResponseRecorder
	limited := 0
	for i := 0; i < int(guard.AuthBurst)+10; i++ {
		last = do(f.h, http.MethodGet, "/auth/login", nil)
		if last.Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited == 0 || last.Code != http.StatusTooManyRequests || last.Header().Get("Retry-After") != "1" {
		t.Fatalf("limited=%d last=%d retry=%q", limited, last.Code, last.Header().Get("Retry-After"))
	}
	if len(govEntries(f.st, "ratelimit.auth")) == 0 {
		t.Fatalf("the throttle was not audited: %v", slices.Compact(f.st.auditActions()))
	}
}

func TestWriteBodiesAreCappedExceptTokenEndpoints(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.Copy(io.Discard, r.Body)
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	h := s.guard.LimitAuth(inner)
	for path, want := range map[string]int{
		"/api/settings": http.StatusRequestEntityTooLarge, "/auth/logout": http.StatusRequestEntityTooLarge,
		"/api/ingest": http.StatusOK, "/api/webhook": http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(make([]byte, guard.MaxRequestBody+1))))
		if rec.Code != want {
			t.Errorf("POST %s: %d, want %d", path, rec.Code, want)
		}
	}
}

func TestRepositoryScopedRoutesHideForeignRepositories(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source = newDiagFake()
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("carol", "o/web")
	for _, repo := range []string{"o/secret", "o/infra-core", "x/y"} {
		for _, pattern := range []string{
			"/api/runs?repo=%s", "/api/run?repo=%s&id=1", "/api/run/samples?repo=%s&id=1&job=10", "/api/run/analysis?repo=%s&id=1",
			"/api/run/logs?repo=%s&id=1&job=10", "/api/logs/around?repo=%s&id=1&job=10&at=2026-12-01T10:00:21Z", "/api/run/cache?repo=%s&id=1", "/api/run/diagnosis?repo=%s&id=1", "/api/run/graph?repo=%s&id=1",
			"/api/trends?repo=%s", "/api/prs?repo=%s", "/api/pr?repo=%s&number=1", "/api/stream?repo=%s",
		} {
			target := strings.Replace(pattern, "%s", repo, 1)
			if code := f.get(target, carol).Code; code != http.StatusNotFound {
				t.Errorf("carol GET %s: %d, want 404", target, code)
			}
		}
	}
}

func TestJobFromAnotherRunIsNotServedAsALog(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source = newDiagFake()
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	f.allow("alice", "o/web")
	if code := f.get("/api/run/logs?repo=o/web&id=1&job=99999", alice).Code; code != http.StatusNotFound {
		t.Fatalf("a job that is not in the run: %d, want 404", code)
	}
	if code := f.get("/api/run/samples?repo=o/web&id=1&job=99999", alice).Code; code != http.StatusOK {
		t.Fatalf("samples of an unknown job answer empty, got %d", code)
	}
}

func TestRetentionSweepsAreAudited(t *testing.T) {
	t.Parallel()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0)
	sw := retention.NewSweeper(st, retention.Retention{RunsDays: 365, SamplesDays: 30, AuditDays: -1}, true, newLogger(core.Discard{}), func() time.Time { return now })
	New(Deps{Hub: newFakeHub(), UI: testUI, Store: st, Now: func() time.Time { return now }}, Options{Repos: []string{"o/r"}, Retention: sw})
	sw.Sweep(context.Background())
	rows, err := st.(store.Reader).AuditEntries(context.Background(), "_system")
	if err != nil {
		t.Fatal(err)
	}
	var got []model.AuditEntry
	for _, r := range rows {
		if r.Action == "retention.sweep" {
			got = append(got, r)
		}
	}
	if len(got) != 1 || got[0].Actor != "system" || !strings.Contains(got[0].Detail, "outcome=ok") {
		t.Fatalf("retention audit = %+v", got)
	}
}

func TestDetailHelpersAreDeterministic(t *testing.T) {
	t.Parallel()
	if httpx.JoinDetail("", "") != "" || httpx.JoinDetail("a", "") != "a" || httpx.JoinDetail("", "b") != "b" || httpx.JoinDetail("a", "b") != "a b" {
		t.Fatal("joinDetail")
	}
	if httpx.DigestOf(map[string]int{"b": 1, "a": 2}) != httpx.DigestOf(map[string]int{"a": 2, "b": 1}) || httpx.DigestOf(1) == httpx.DigestOf(2) {
		t.Fatal("digestOf must be stable and discriminating")
	}
	a := []rbac.Grant{{Role: "viewer", Source: "s1", Repos: []string{"x", "y"}}, {Role: "admin", Source: "s2"}}
	b := []rbac.Grant{{Role: "admin", Source: "s2"}, {Role: "viewer", Source: "s1", Repos: []string{"y", "x"}}}
	if !auth.SameGrants(a, b) || auth.SameGrants(a, a[:1]) {
		t.Fatal("sameGrants must ignore order and notice removals")
	}
}

func TestSessionConfigValidation(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cfg srvconfig.SessionConfig
		ok  bool
	}{
		"defaults":         {srvconfig.SessionConfig{}, true},
		"set":              {srvconfig.SessionConfig{TTLMinutes: 480, IdleMinutes: 30}, true},
		"idle only":        {srvconfig.SessionConfig{IdleMinutes: 15}, true},
		"ttl too short":    {srvconfig.SessionConfig{TTLMinutes: 1}, false},
		"ttl too long":     {srvconfig.SessionConfig{TTLMinutes: srvconfig.MaxSessionMinutes + 1}, false},
		"negative idle":    {srvconfig.SessionConfig{IdleMinutes: -1}, false},
		"idle beyond ttl":  {srvconfig.SessionConfig{TTLMinutes: 60, IdleMinutes: 61}, false},
		"idle at the ttl":  {srvconfig.SessionConfig{TTLMinutes: 60, IdleMinutes: 60}, true},
		"idle beyond cap":  {srvconfig.SessionConfig{IdleMinutes: srvconfig.MaxSessionMinutes + 1}, false},
		"ttl at the floor": {srvconfig.SessionConfig{TTLMinutes: srvconfig.MinSessionMinutes}, true},
	} {
		if err := tc.cfg.Validate(); (err == nil) != tc.ok {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if (srvconfig.SessionConfig{TTLMinutes: 90}).TTL() != 90*time.Minute || (srvconfig.SessionConfig{}).Idle() != 0 {
		t.Fatal("session durations")
	}
}

func TestLoginIgnoresCallerSuppliedReturnTargets(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	h := f.server(t, newFakeHub(), "o/r").Handler()
	rec := do(h, http.MethodGet, "/auth/login?next=https://evil.example&return_to=//evil.example&redirect_uri=https://evil.example/cb", nil)
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || rec.Code != http.StatusFound {
		t.Fatalf("login: %d %v", rec.Code, err)
	}
	if got := loc.Query().Get("redirect_uri"); got != "https://va.example.com/auth/callback" {
		t.Fatalf("redirect_uri = %q", got)
	}
	cookie := cookieNamed(rec, auth.OAuthCookie)
	cb := do(h, http.MethodGet, "/auth/callback?code=good-code&next=https://evil.example&return_to=//evil.example&state="+url.QueryEscape(loc.Query().Get("state")), func(r *http.Request) { r.AddCookie(cookie) })
	if cb.Code != http.StatusSeeOther || cb.Header().Get("Location") != "/" {
		t.Fatalf("callback = %d, Location %q", cb.Code, cb.Header().Get("Location"))
	}
}

func TestCallbackStateIsSingleUse(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	h := f.server(t, newFakeHub(), "o/r").Handler()
	rec := do(h, http.MethodGet, "/auth/login", nil)
	loc, _ := url.Parse(rec.Header().Get("Location"))
	cookie := cookieNamed(rec, auth.OAuthCookie)
	target := "/auth/callback?code=good-code&state=" + url.QueryEscape(loc.Query().Get("state"))
	add := func(r *http.Request) { r.AddCookie(cookie) }
	if got := do(h, http.MethodGet, target, add).Code; got != http.StatusSeeOther {
		t.Fatalf("first use: %d", got)
	}
	if got := do(h, http.MethodGet, target, add).Code; got != http.StatusBadRequest {
		t.Fatalf("replayed state: %d, want 400", got)
	}
}

func TestStreamEndsWhenTheSessionIsRevoked(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	f.srv.opt.PingEvery = 10 * time.Millisecond
	f.srv.resyncAPI()
	ts := httptest.NewServer(f.h)
	t.Cleanup(ts.Close)
	rd, _, resp := openStream(t, ts, "/api/stream?repo=o/web", map[string]string{"Cookie": c.Name + "=" + c.Value})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream: %d", resp.StatusCode)
	}
	rd.next(t)
	if n := f.auth.RevokeLogin("alice"); n != 1 {
		t.Fatalf("revoked %d sessions", n)
	}
	done := make(chan struct{})
	go func() {
		for rd.sc.Scan() {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream outlived the revoked session")
	}
}

func TestAdminRoutesApplyBindingEditsAtOnce(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	get := func(target string) int {
		return do(f.h, http.MethodGet, target, func(r *http.Request) { r.AddCookie(c) }).Code
	}
	if got := get("/api/settings"); got != http.StatusOK {
		t.Fatalf("admin settings: %d", got)
	}
	if err := f.auth.Bindings.Replace([]rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/api/settings", "/api/integrations", "/api/admin/policy/rules", "/api/admin/compliance", "/api/admin/access", "/metrics"} {
		if got := get(target); got == http.StatusOK {
			t.Errorf("GET %s still served after the admin binding was removed", target)
		}
	}
}

func TestAdminOfOneOrganizationCannotReachGlobalAdminRoutes(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{
		{Provider: "github", GitHubTeam: "acme/platform", Role: "admin", Repos: rbac.GlobList{"acme/*"}},
		{Provider: "github", GitHubOrg: "acme", Role: "viewer"},
	}, "acme/web", "other/api")
	f.setMember(auth.Membership{Orgs: []string{"acme"}, Teams: []string{"acme/platform"}}, nil)
	f.readable["tok-alice|acme/web"] = true
	c := login(t, f.authFixture, f.h)
	for _, w := range govWrites {
		if w.path == "/auth/logout" || w.path == "/api/admin/ai" {
			continue
		}
		if code, _ := doBody(f.h, w.method, w.path, w.body, govWrite(c, govOrigin)); code != http.StatusNotFound {
			t.Errorf("org admin %s %s: %d, want 404", w.method, w.path, code)
		}
	}
	for _, target := range []string{"/api/admin/access", "/api/admin/compliance", "/api/settings", "/metrics"} {
		if code := f.get(target, c); code != http.StatusNotFound && code != http.StatusUnauthorized {
			t.Errorf("org admin GET %s: %d, want 404", target, code)
		}
	}
}

func TestAnonymousConfigOmitsOperationalDetail(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	read := func(withCookie bool) map[string]any {
		var mutate func(*http.Request)
		if withCookie {
			mutate = func(r *http.Request) { r.AddCookie(c) }
		}
		var cfg map[string]any
		if err := json.Unmarshal(do(f.h, http.MethodGet, "/api/config", mutate).Body.Bytes(), &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	anon := read(false)
	for _, k := range []string{"sinks", "retention", "features", "dashboard"} {
		if _, ok := anon[k]; ok {
			t.Errorf("anonymous config exposes %q", k)
		}
	}
	if _, ok := read(true)["sinks"]; !ok {
		t.Error("a signed-in config must carry sinks")
	}
}
