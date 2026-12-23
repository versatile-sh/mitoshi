package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/governance"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func TestOIDCLoginRejectsBadIDTokens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"wrong audience", func(c map[string]any) { c["aud"] = "other-client" }},
		{"wrong issuer", func(c map[string]any) { c["iss"] = "https://evil.example" }},
		{"expired", func(c map[string]any) { c["exp"] = time.Unix(1700000000, 0).Add(-time.Hour).Unix() }},
		{"bad nonce", func(c map[string]any) { c["nonce"] = "not-the-nonce" }},
		{"missing nonce", func(c map[string]any) { delete(c, "nonce") }},
		{"missing subject", func(c map[string]any) { delete(c, "sub") }},
		{"multi audience without azp", func(c map[string]any) { c["aud"] = []string{ssoClientID, "other"} }},
		{"foreign azp", func(c map[string]any) { c["azp"] = "other" }},
		{"stale auth_time", func(c map[string]any) { c["auth_time"] = time.Unix(1700000000, 0).Add(-13 * time.Hour).Unix() }},
		{"missing auth_time", func(c map[string]any) { delete(c, "auth_time") }},
		{"not yet valid", func(c map[string]any) { c["nbf"] = time.Unix(1700000000, 0).Add(time.Hour).Unix() }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSSOFixture(t)
			res := f.idpLogin(t, nil, f.idToken("alice", []string{"platform"}, tc.mutate))
			if res.code != http.StatusBadRequest || res.session != nil {
				t.Fatalf("code=%d session=%v, want 400 and no session", res.code, res.session)
			}
			if got := f.auditRows(t, "_system"); len(got) == 0 || got[len(got)-1].Action != "login.failed" {
				t.Fatalf("audit = %+v", got)
			}
		})
	}
}

func TestOIDCCallbackRejectsReplayAndBadState(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	rec := do(f.h, http.MethodGet, "/auth/login", nil)
	loc, _ := url.Parse(rec.Header().Get("Location"))
	q := loc.Query()
	oauth := cookieNamed(rec, auth.OAuthCookie)
	code := f.idp.register(q.Get("nonce"), q.Get("code_challenge"), f.idToken("alice", nil, nil)(q.Get("nonce")))
	call := func(state string, withCookie bool) int {
		return do(f.h, http.MethodGet, "/auth/callback?code="+code+"&state="+url.QueryEscape(state), func(r *http.Request) {
			if withCookie {
				r.AddCookie(oauth)
			}
		}).Code
	}
	if got := call(q.Get("state"), false); got != 400 {
		t.Fatalf("no state cookie: %d", got)
	}
	if got := call("forged", true); got != 400 {
		t.Fatalf("forged state: %d", got)
	}
	if got := call(q.Get("state"), true); got != http.StatusSeeOther {
		t.Fatalf("valid callback: %d", got)
	}
	if got := call(q.Get("state"), true); got != 400 {
		t.Fatalf("replayed state: %d", got)
	}
}

func TestLinkRequiredBeforeAnyRepoRead(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.allow("alice", "o/web")
	res := f.idpLogin(t, nil, f.idToken("alice", []string{"platform"}, nil))
	if res.code != http.StatusSeeOther || res.session == nil {
		t.Fatalf("login: %d", res.code)
	}
	for _, target := range []string{
		"/api/runs?repo=o/web", "/api/run?repo=o/web&id=1", "/api/run/samples?repo=o/web&id=1&job=2",
		"/api/run/analysis?repo=o/web&id=1", "/api/trends?repo=o/web", "/api/stream?repo=o/web",
	} {
		rec := f.get(target, res.session)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "link") {
			t.Errorf("%s: %d %s, want 403 link required", target, rec.Code, rec.Body.String())
		}
	}
	if n := f.repoCalls("alice", "o/web"); n != 0 {
		t.Fatalf("GitHub was asked about the repository %d times before the link", n)
	}
	if got := f.get("/api/admin/audit", res.session); got.Code != http.StatusNotFound {
		t.Fatalf("unlinked user without audit rights: %d", got.Code)
	}
	cfg := f.get("/api/config", res.session)
	var doc map[string]any
	_ = json.Unmarshal(cfg.Body.Bytes(), &doc)
	if doc["linked"] != false {
		t.Fatalf("config = %v", doc)
	}
	c, code := f.link(t, res.session, "alice")
	if code != http.StatusSeeOther || c == nil {
		t.Fatalf("link: %d", code)
	}
	if got := f.get("/api/runs?repo=o/web", c).Code; got != http.StatusOK {
		t.Fatalf("after link: %d", got)
	}
	if got := f.get("/api/runs?repo=o/web", res.session).Code; got != http.StatusUnauthorized && got != http.StatusForbidden {
		t.Fatalf("old pre-link session still works: %d", got)
	}
}

func TestPolicyDecidesPerRepositoryAndAction(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web", "o/infra-core", "o/secret")
	f.allow("carol", "o/web", "o/infra-core", "o/secret", "O/INFRA-CORE")
	tests := []struct {
		name   string
		cookie *http.Cookie
		target string
		code   int
	}{
		{"platform reads infra", alice, "/api/runs?repo=o/infra-core", 200},
		{"platform reads web", alice, "/api/runs?repo=o/web", 200},
		{"platform exports", alice, "/api/run/analysis?repo=o/web&id=1&format=md", 200},
		{"contractor reads public-ci repo", carol, "/api/runs?repo=o/web", 200},
		{"contractor analysis json", carol, "/api/run/analysis?repo=o/web&id=1", 200},
		{"contractor cannot export", carol, "/api/run/analysis?repo=o/web&id=1&format=md", 404},
		{"contractor blocked on infra", carol, "/api/runs?repo=o/infra-core", 404},
		{"contractor blocked on infra upper case", carol, "/api/runs?repo=O/INFRA-CORE", 404},
		{"contractor default deny on other repo", carol, "/api/runs?repo=o/secret", 404},
		{"stream needs every read action", carol, "/api/stream?repo=o/infra-core", 404},
		{"repo outside allowlist", alice, "/api/runs?repo=evil/web", 404},
		{"traversal repo", alice, "/api/runs?repo=o/..", 400},
		{"path repo", alice, "/api/runs?repo=o/web/../infra-core", 400},
		{"encoded nul repo", alice, "/api/runs?repo=o/web%00", 400},
	}
	for _, tc := range tests {
		if got := f.get(tc.target, tc.cookie).Code; got != tc.code {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.code)
		}
	}
}

func TestGitHubPermissionIsRequiredEvenWhenPolicyAllows(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	if got := f.get("/api/runs?repo=o/web", carol).Code; got != 404 {
		t.Fatalf("policy allows but GitHub refuses: %d", got)
	}
}

func TestStaleCacheClosesAfterTTL(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("carol", "o/web")
	if got := f.get("/api/runs?repo=o/web", carol).Code; got != 200 {
		t.Fatalf("first read: %d", got)
	}
	f.revoke("carol", "o/web")
	if got := f.get("/api/runs?repo=o/web", carol).Code; got != 200 || f.repoCalls("carol", "o/web") != 1 {
		t.Fatalf("within ttl the cached answer is used: %d calls=%d", got, f.repoCalls("carol", "o/web"))
	}
	f.now = f.now.Add(auth.ReadCacheTTL + time.Second)
	if got := f.get("/api/runs?repo=o/web", carol).Code; got != 404 {
		t.Fatalf("after ttl revoked access still served: %d", got)
	}
}

func TestAppTokenAndForeignCredentialsNeverServeData(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.hub.runs["o/web"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/web", ID: 1}}}
	for _, hdr := range []string{"Bearer app-installation-token", "Bearer " + ssoScimToken, "Basic YWRtaW46YWRtaW4="} {
		rec := do(f.h, http.MethodGet, "/api/runs?repo=o/web", func(r *http.Request) { r.Header.Set("Authorization", hdr) })
		if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), `"id"`) {
			t.Errorf("%q: %d %s", hdr, rec.Code, rec.Body.String())
		}
	}
	forged := &http.Cookie{Name: httpx.CookieName(auth.SessionCookie, true), Value: "AAAA.BBBB"}
	if got := f.get("/api/runs?repo=o/web", forged).Code; got != http.StatusUnauthorized {
		t.Fatalf("forged cookie: %d", got)
	}
}

func TestAuditRecordsEveryDecision(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("carol", "o/web", "o/secret")
	f.get("/api/runs?repo=o/web", carol)
	f.get("/api/runs?repo=o/secret", carol)
	f.get("/api/run/analysis?repo=o/web&id=1&format=md", carol)
	rows := f.auditRows(t, "o")
	want := map[string]bool{
		"read_runs o/web allow rule=contractors-public-ci": false,
		"read_runs o/secret deny rule=default-deny":        false,
		"export o/web deny rule=default-deny":              false,
	}
	for _, r := range rows {
		if !strings.HasPrefix(r.Actor, "carol/carol") {
			continue
		}
		key := r.Action + " " + r.Target + " " + strings.Join(strings.Fields(r.Detail)[:2], " ")
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("missing audit entry %q in %+v", k, rows)
		}
	}
	sys := f.auditRows(t, "_system")
	var linked bool
	for _, r := range sys {
		linked = linked || r.Action == "link"
	}
	if !linked {
		t.Fatalf("link not audited: %+v", sys)
	}
}

func TestAdminAuditEndpoint(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	dave := f.signIn(t, "dave", []string{"auditors"}, "dave")
	f.allow("carol", "o/web")
	f.allow("dave", "o/web")
	f.get("/api/runs?repo=o/web", carol)
	if got := f.get("/api/admin/audit?tenant=o", nil).Code; got != 401 {
		t.Fatalf("anonymous: %d", got)
	}
	if got := f.get("/api/admin/audit?tenant=o", carol).Code; got != 404 {
		t.Fatalf("contractor: %d", got)
	}
	if got := f.get("/api/admin/audit?tenant=..%2Fx", dave).Code; got != 400 {
		t.Fatalf("bad tenant: %d", got)
	}
	for name, c := range map[string]*http.Cookie{"admin": alice, "auditor": dave} {
		rec := f.get("/api/admin/audit?tenant=o&limit=50", c)
		var page governance.AuditPageView
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Entries) == 0 {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if got := f.get("/api/runs?repo=o/web", dave).Code; got != 404 {
		t.Fatalf("auditor reads runs: %d", got)
	}
}

func TestAccountLinkRules(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	_ = f.signIn(t, "alice", []string{"platform"}, "alice")
	mallory := f.idpLogin(t, nil, f.idToken("mallory", nil, nil))
	if _, code := f.link(t, mallory.session, "alice"); code != http.StatusForbidden {
		t.Fatalf("linking a GitHub login owned by another IDP user: %d", code)
	}
	again := f.idpLogin(t, nil, f.idToken("alice", []string{"platform"}, nil))
	if _, code := f.link(t, again.session, "someone-else"); code != http.StatusForbidden {
		t.Fatalf("relinking to a different GitHub login: %d", code)
	}
	again2 := f.idpLogin(t, nil, f.idToken("alice", []string{"platform"}, nil))
	if _, code := f.link(t, again2.session, "alice"); code != http.StatusSeeOther {
		t.Fatalf("relinking to the same GitHub login: %d", code)
	}
	erin := f.idpLogin(t, nil, f.idToken("erin", nil, nil))
	if _, code := f.link(t, erin.session, "not-erin"); code != http.StatusForbidden {
		t.Fatalf("static link mismatch: %d", code)
	}
	if _, code := f.link(t, erin.session, "erin-gh"); code != http.StatusSeeOther {
		t.Fatalf("static link match: %d", code)
	}
}

func TestSessionFixationAndLinkBinding(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	attacker := f.idpLogin(t, nil, f.idToken("mallory", nil, nil))
	victim := f.idpLogin(t, attacker.session, f.idToken("alice", []string{"platform"}, nil))
	if victim.session == nil || victim.session.Value == attacker.session.Value {
		t.Fatal("login reused the planted session id")
	}
	f.allow("alice", "o/web")
	if got := f.get("/api/runs?repo=o/web", attacker.session).Code; got != http.StatusUnauthorized {
		t.Fatalf("planted session gained access: %d", got)
	}
	rec := do(f.h, http.MethodGet, "/auth/link", func(r *http.Request) { r.AddCookie(victim.session) })
	loc, _ := url.Parse(rec.Header().Get("Location"))
	oauth := cookieNamed(rec, auth.OAuthCookie)
	cb := do(f.h, http.MethodGet, "/auth/link/callback?code=gh-alice&state="+url.QueryEscape(loc.Query().Get("state")), func(r *http.Request) {
		r.AddCookie(oauth)
		r.AddCookie(attacker.session)
	})
	if cb.Code != http.StatusForbidden {
		t.Fatalf("link finished from another session: %d", cb.Code)
	}
}

func TestSessionLifetimeBoundToIdP(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.allow("alice", "o/web")
	fresh := f.signIn(t, "alice", []string{"platform"}, "alice")
	f.now = f.now.Add(auth.SessionTTL - 2*time.Minute)
	if got := f.get("/api/runs?repo=o/web", fresh).Code; got != 200 {
		t.Fatalf("inside 12 h: %d", got)
	}
	f.now = f.now.Add(3 * time.Minute)
	if got := f.get("/api/runs?repo=o/web", fresh).Code; got != 401 {
		t.Fatalf("after 12 h: %d", got)
	}

	g := newSSOFixture(t)
	g.allow("bob", "o/web")
	old := g.idpLogin(t, nil, g.idToken("bob", []string{"platform"}, func(c map[string]any) {
		c["auth_time"] = g.now.Add(-11 * time.Hour).Unix()
	}))
	c, code := g.link(t, old.session, "bob")
	if code != http.StatusSeeOther {
		t.Fatalf("link: %d", code)
	}
	g.now = g.now.Add(59 * time.Minute)
	if got := g.get("/api/runs?repo=o/web", c).Code; got != 200 {
		t.Fatalf("before the IDP session ends: %d", got)
	}
	g.now = g.now.Add(2 * time.Minute)
	if got := g.get("/api/runs?repo=o/web", c).Code; got != 401 {
		t.Fatalf("session outlived the IDP session: %d", got)
	}
}

func TestLogoutPurgesSessionAndCaches(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	c := f.signIn(t, "alice", []string{"platform"}, "alice")
	f.allow("alice", "o/web")
	f.get("/api/runs?repo=o/web", c)
	rec := do(f.h, http.MethodPost, "/auth/logout", func(r *http.Request) {
		r.AddCookie(c)
		r.Header.Set("Origin", ssoPublicURL)
	})
	if rec.Code != 200 {
		t.Fatalf("logout: %d", rec.Code)
	}
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 401 {
		t.Fatalf("session survived logout: %d", got)
	}
	left := f.auth.CachedReads("")
	if left != 0 {
		t.Fatalf("read cache kept %d entries after logout", left)
	}
}

func scimDelete(f *ssoFixture, id, token string) int {
	return do(f.h, http.MethodDelete, "/scim/v2/Users/"+id, func(r *http.Request) {
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.RemoteAddr = "198.51.100.7:1234"
	}).Code
}

func TestSCIMDeprovisionPurgesSessionsAndCaches(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	c := f.signIn(t, "alice", []string{"platform"}, "alice")
	other := f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	f.get("/api/runs?repo=o/web", c)
	if got := scimDelete(f, "alice", ""); got != 401 {
		t.Fatalf("no token: %d", got)
	}
	if got := scimDelete(f, "alice", "wrong"); got != 401 {
		t.Fatalf("bad token: %d", got)
	}
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 200 {
		t.Fatalf("rejected SCIM calls removed the session: %d", got)
	}
	if got := scimDelete(f, "alice", ssoScimToken); got != 204 {
		t.Fatalf("deprovision: %d", got)
	}
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 401 {
		t.Fatalf("session survived deprovisioning: %d", got)
	}
	if got := f.get("/api/runs?repo=o/web", other).Code; got != 200 {
		t.Fatalf("another user was purged: %d", got)
	}
	if n := f.auth.CachedReads("alice\x00"); n != 0 {
		t.Errorf("cache entries kept: %d", n)
	}
	res := f.idpLogin(t, nil, f.idToken("alice", []string{"platform"}, nil))
	if res.code != http.StatusBadRequest || res.session != nil {
		t.Fatalf("deprovisioned subject signed in inside the tombstone window: %d", res.code)
	}
	var found bool
	for _, r := range f.auditRows(t, "_system") {
		found = found || (r.Action == "scim.deprovision" && r.Target == "alice")
	}
	if !found {
		t.Fatal("deprovision not audited")
	}
}

func TestSCIMByEmailAndDisabledWithoutToken(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	c := f.signIn(t, "alice", []string{"platform"}, "alice")
	f.allow("alice", "o/web")
	if got := scimDelete(f, "alice@corp.example", ssoScimToken); got != 204 {
		t.Fatalf("by email: %d", got)
	}
	if got := f.get("/api/runs?repo=o/web", c).Code; got != 401 {
		t.Fatalf("session survived: %d", got)
	}
	g := newSSOFixture(t)
	g.srv = newTestServer(t, newFakeHub(), g.store, Options{Mode: core.ModeServer, Auth: g.auth, Repos: []string{"o/*"}})
	g.h = g.srv.Handler()
	if got := scimDelete(g, "alice", ssoScimToken); got == 204 {
		t.Fatalf("SCIM answered without a configured token: %d", got)
	}
}

func TestOIDCSessionCookieHoldsNoIdentityData(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	c := f.signIn(t, "alice", []string{"platform"}, "alice")
	raw, _ := f.auth.Unsign(c.Value)
	for _, secret := range []string{"tok-alice", "platform", "corp.example"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("cookie payload leaks %q", secret)
		}
	}
}

const readOnlyRunsPolicy = `{
  "version": 1,
  "rules": [{"id": "runs-only", "effect": "allow", "subject": {"groups": ["viewers"]}, "actions": ["read_runs"]}]
}`

func TestRunViewDropsAnalysisWithoutReadAnalysis(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, readOnlyRunsPolicy)
	f.hub.view = model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: "o/web", ID: 1}}, Analysis: model.Analysis{
		Findings: []model.Finding{{ID: "PAR001:a", Title: "secret finding"}},
	}}
	c := f.signIn(t, "vera", []string{"viewers"}, "vera")
	f.allow("vera", "o/web")
	rec := f.get("/api/run?repo=o/web&id=1", c)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "secret finding") {
		t.Fatalf("run view: %d %s", rec.Code, rec.Body.String())
	}
	if got := f.get("/api/run/analysis?repo=o/web&id=1", c).Code; got != 404 {
		t.Fatalf("analysis: %d", got)
	}
	if got := f.get("/api/run/samples?repo=o/web&id=1&job=2", c).Code; got != 404 {
		t.Fatalf("samples: %d", got)
	}
}
