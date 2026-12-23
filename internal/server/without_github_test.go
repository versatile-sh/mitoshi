package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

var testersOpenWeb = rbac.Binding{Provider: auth.LegacyIDPID, Group: "testers", Role: "viewer", Repos: rbac.GlobList{"o/web"}, WithoutGitHub: true}

type openFixture struct {
	*ssoFixture
	appErr   error
	appNames map[string]string
}

func newOpenFixture(t *testing.T, bindings ...rbac.Binding) *openFixture {
	t.Helper()
	f := &openFixture{appNames: map[string]string{}}
	f.ssoFixture = newSSOFixtureTweaked(t, ssoPolicy, func(a *auth.Auth, opt *Options) {
		st, err := rbac.NewBindingStore(bindings, "")
		if err != nil {
			t.Fatal(err)
		}
		a.Bindings, a.StaticLinks = st, nil
		policy := rbac.BindingsPolicy()
		opt.Policy, opt.Authz = policy, &guard.PolicyAuthorizer{Auth: a, Policy: policy}
		opt.Repos = []string{"o/web", "o/secret", "o/infra-core"}
		a.AppReader = func(context.Context) (core.RepoReader, error) { return f, f.appErr }
	})
	f.allow("app", "o/web", "o/secret", "o/infra-core")
	return f
}

func (f *openFixture) GetJSON(ctx context.Context, path string, v any) error {
	path = strings.ToLower(path)
	if err := (ghClient{f: f.ssoFixture, token: "tok-app"}).GetJSON(ctx, path, v); err != nil {
		return err
	}
	if name := f.appNames[strings.TrimPrefix(path, "/repos/")]; name != "" {
		return json.Unmarshal([]byte(`{"full_name":"`+name+`"}`), v)
	}
	return nil
}

func (f *openFixture) arrive(t *testing.T, sub string, groups ...string) (*http.Cookie, string) {
	t.Helper()
	return f.arriveAt(t, auth.LegacyIDPID, sub, groups...)
}

func (f *openFixture) arriveAt(t *testing.T, provider, sub string, groups ...string) (*http.Cookie, string) {
	t.Helper()
	rec := do(f.h, http.MethodGet, "/auth/login/"+provider, nil)
	to, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	q := to.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil {
		t.Fatal(err)
	}
	code := f.idp.registerFor(back.String(), q.Get("nonce"), q.Get("code_challenge"), f.idToken(sub, groups, nil)(q.Get("nonce")))
	oauth := cookieNamed(rec, auth.OAuthCookie)
	cb := do(f.h, http.MethodGet, back.Path+"?code="+code+"&state="+q.Get("state"), func(r *http.Request) { r.AddCookie(oauth) })
	c := cookieNamed(cb, auth.SessionCookie)
	if cb.Code != http.StatusSeeOther || c == nil {
		t.Fatalf("sign-in of %s: %d %s", sub, cb.Code, cb.Body)
	}
	return c, cb.Header().Get("Location")
}

func (f *openFixture) status(t *testing.T, c *http.Cookie, want map[string]int) {
	t.Helper()
	for target, code := range want {
		if rec := f.get(target, c); rec.Code != code {
			t.Errorf("GET %s = %d, want %d: %s", target, rec.Code, code, rec.Body)
		}
	}
}

func (f *openFixture) config(t *testing.T, c *http.Cookie) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(f.get("/api/config", c).Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func problemCode(rec *httptest.ResponseRecorder) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

func detailsOf(rows []model.AuditEntry, actor, action, target string) []string {
	var out []string
	for _, e := range rows {
		if e.Actor == actor && e.Action == action && e.Target == target {
			out = append(out, e.Detail)
		}
	}
	return out
}

func TestSomebodyWithoutGitHubReadsWhatTheBindingNames(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, testersOpenWeb)
	c, next := f.arrive(t, "tess", "testers")
	if next != "/" || c.MaxAge <= int(time.Hour.Seconds()) {
		t.Fatalf("they go to %q with a session of %d s; want the dashboard and a whole session", next, c.MaxAge)
	}
	f.status(t, c, map[string]int{
		"/api/runs?repo=o/web":                                           http.StatusOK,
		"/api/runs?repo=O/WEB":                                           http.StatusOK,
		"/api/stats?repo=o/web":                                          http.StatusOK,
		"/api/runs?repo=o/secret":                                        http.StatusNotFound,
		"/api/runs?repo=o/infra-core":                                    http.StatusNotFound,
		"/api/stats?repo=o/secret":                                       http.StatusNotFound,
		"/api/runs?repo=x/elsewhere":                                     http.StatusNotFound,
		"/api/run/logs?repo=o/web&id=1&job=1":                            http.StatusNotFound,
		"/api/logs/around?repo=o/web&id=1&job=1&at=2026-12-01T10:00:00Z": http.StatusNotFound,
		"/api/run/analysis?repo=o/web&id=1&format=md":                    http.StatusNotFound,
		"/api/settings":                                                  http.StatusNotFound,
		"/api/admin/access":                                              http.StatusNotFound,
		"/api/admin/audit":                                               http.StatusNotFound,
		"/api/admin/compliance":                                          http.StatusNotFound,
		"/api/admin/policy/rules":                                        http.StatusNotFound,
		"/api/tokens":                                                    http.StatusForbidden,
		"/api/assistant/conversations":                                   http.StatusNotFound,
	})
	cfg := f.config(t, c)
	if cfg["user"] != "tess@corp.example" || cfg["linked"] != false || cfg["without_github"] != true ||
		fmt.Sprint(cfg["repos"]) != "[o/web]" || fmt.Sprint(cfg["roles"]) != "[viewer]" {
		t.Errorf("config = %v", cfg)
	}
	var overview struct {
		Repos []struct {
			Repo string `json:"repo"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(f.get("/api/overview", c).Body.Bytes(), &overview); err != nil || len(overview.Repos) != 1 || overview.Repos[0].Repo != "o/web" {
		t.Errorf("overview = %+v, %v", overview, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls["tok-app/repos/o/web"] != 1 || f.calls["tok-app/repos/o/secret"] != 0 {
		t.Errorf("reads of the App = %v; want one of o/web, kept for a minute, and none of the others", f.calls)
	}
	for call := range f.calls {
		if !strings.HasPrefix(call, "tok-app/") {
			t.Errorf("GitHub was asked as %q; nobody else signed in", call)
		}
	}
}

func TestSourceTextStaysWithGitHub(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, testersOpenWeb)
	tess, _ := f.arrive(t, "tess", "testers")
	for _, target := range []string{"/api/pr/files?repo=o/web&number=1", "/api/pr/context?repo=o/web&number=1", "/api/run/workflow?repo=o/web&id=1"} {
		if rec := f.get(target, tess); rec.Code != http.StatusForbidden || problemCode(rec) != model.CodeNotLinked {
			t.Errorf("%s without an account = %d %s, want 403 %s", target, rec.Code, rec.Body, model.CodeNotLinked)
		}
		if rec := f.get(strings.Replace(target, "o/web", "o/secret", 1), tess); rec.Code != http.StatusNotFound {
			t.Errorf("a repository that is not open does not reveal itself on %s: %d", target, rec.Code)
		}
	}
	rows := f.auditRows(t, "o")
	if got := detailsOf(rows, "tess", "read_source", "o/web"); len(got) == 0 || !strings.HasPrefix(got[0], "deny via=github-app rule=without-github ") {
		t.Errorf("read_source rows = %q", got)
	}

	f.allow("dora", "o/web")
	dora := f.signIn(t, "dora", []string{"testers"}, "dora")
	if rec := f.get("/api/pr/files?repo=o/web&number=1", dora); rec.Code == http.StatusForbidden {
		t.Errorf("with a GitHub account that reads the repository: %d %s", rec.Code, rec.Body)
	}
	if got := detailsOf(f.auditRows(t, "o"), "dora/dora", "read_source", "o/web"); len(got) == 0 || !strings.HasPrefix(got[0], "allow rule=binding-viewer ") {
		t.Errorf("read_source rows = %q", got)
	}
}

func TestReadsThroughTheAppAreAuditedAsSuch(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, testersOpenWeb)
	c, _ := f.arrive(t, "tess", "testers")
	f.status(t, c, map[string]int{"/api/runs?repo=o/web": http.StatusOK, "/api/runs?repo=o/secret": http.StatusNotFound})
	if got := detailsOf(f.auditRows(t, "_system"), "tess", "login", ""); len(got) != 1 || !strings.HasPrefix(got[0], "provider=idp access=without-github") {
		t.Errorf("login rows = %q", got)
	}
	rows := f.auditRows(t, "o")
	if got := detailsOf(rows, "tess", "read_runs", "o/web"); len(got) != 1 ||
		!strings.HasPrefix(got[0], "allow via=github-app rule=binding-viewer reason=allowed by rule, opened by binding 1: group=testers") {
		t.Errorf("read rows = %q", got)
	}
	if got := detailsOf(rows, "tess", "read_runs", "o/secret"); len(got) != 1 || !strings.HasPrefix(got[0], "deny rule=without-github ") {
		t.Errorf("refusal rows = %q", got)
	}
}

func TestTheAppIsTheCeilingWithoutGitHub(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		breakIt func(*openFixture)
	}{
		{"the App loses the repository", func(f *openFixture) { f.revoke("app", "o/web") }},
		{"the App cannot sign in", func(f *openFixture) { f.appErr = errors.New("no token") }},
		{"the repository now has another name", func(f *openFixture) { f.appNames["o/web"] = "o/site" }},
		{"the server has no App", func(f *openFixture) { f.auth.AppReader = nil }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newOpenFixture(t, testersOpenWeb)
			c, _ := f.arrive(t, "tess", "testers")
			f.status(t, c, map[string]int{"/api/runs?repo=o/web": http.StatusOK})
			tc.breakIt(f)
			f.now = f.now.Add(auth.ReadCacheTTL + time.Second)
			f.status(t, c, map[string]int{"/api/runs?repo=o/web": http.StatusNotFound})
		})
	}
}

func TestRolesThatNeedGitHubWaitForTheLink(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, rbac.Binding{Provider: auth.LegacyIDPID, Group: "platform", Role: "admin"}, testersOpenWeb)
	c, next := f.arrive(t, "ada", "platform", "testers")
	if next != "/auth/link" || c.MaxAge <= int(time.Hour.Seconds()) {
		t.Fatalf("they go to %q with a session of %d s; want the link and a whole session", next, c.MaxAge)
	}
	closed := map[string]int{
		"/api/runs?repo=o/web": http.StatusOK, "/api/runs?repo=o/secret": http.StatusNotFound,
		"/api/admin/access": http.StatusNotFound, "/api/admin/audit": http.StatusNotFound, "/api/settings": http.StatusNotFound,
	}
	f.status(t, c, closed)
	if got := fmt.Sprint(f.config(t, c)["roles"]); got != "[viewer]" {
		t.Errorf("roles before the link = %s", got)
	}
	f.allow("ada-gh", "o/secret")
	linked, code := f.link(t, c, "ada-gh")
	if code != http.StatusSeeOther {
		t.Fatalf("link = %d", code)
	}
	f.status(t, linked, map[string]int{
		"/api/runs?repo=o/web": http.StatusOK, "/api/runs?repo=o/secret": http.StatusOK, "/api/runs?repo=o/infra-core": http.StatusNotFound,
		"/api/admin/access": http.StatusOK, "/api/admin/audit": http.StatusOK,
	})
	rows := f.auditRows(t, "o")
	if got := detailsOf(rows, "ada/ada-gh", "read_runs", "o/web"); len(got) != 1 || !strings.HasPrefix(got[0], "allow via=github-app ") {
		t.Errorf("GitHub refuses them o/web, so the binding opened it: %q", got)
	}
	if got := detailsOf(rows, "ada/ada-gh", "read_runs", "o/secret"); len(got) != 1 || !strings.HasPrefix(got[0], "allow rule=binding-admin ") {
		t.Errorf("GitHub gives them o/secret: %q", got)
	}
}

func TestTheSessionEndsWithTheBinding(t *testing.T) {
	t.Parallel()
	closed := testersOpenWeb
	closed.WithoutGitHub = false
	for name, next := range map[string][]rbac.Binding{"removed": {{Provider: auth.LegacyIDPID, Group: "platform", Role: "admin"}}, "closed": {closed}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newOpenFixture(t, testersOpenWeb)
			c, _ := f.arrive(t, "tess", "testers")
			f.status(t, c, map[string]int{"/api/runs?repo=o/web": http.StatusOK})
			if err := f.auth.Bindings.Replace(next); err != nil {
				t.Fatal(err)
			}
			f.status(t, c, map[string]int{"/api/runs?repo=o/web": http.StatusUnauthorized})
			if got := detailsOf(f.auditRows(t, "_system"), "tess", "session.revoked", ""); len(got) != 1 {
				t.Errorf("session.revoked rows = %q", got)
			}
		})
	}
	f := newOpenFixture(t, testersOpenWeb)
	c, _ := f.arrive(t, "tess", "testers")
	if n := f.auth.RevokeSubject("tess@corp.example"); n != 1 {
		t.Fatalf("revoked %d sessions", n)
	}
	f.status(t, c, map[string]int{"/api/runs?repo=o/web": http.StatusUnauthorized})
}

func TestNothingIsOpenUnlessABindingSaysSo(t *testing.T) {
	t.Parallel()
	closed := testersOpenWeb
	closed.WithoutGitHub = false
	f := newOpenFixture(t, closed)
	c, next := f.arrive(t, "tess", "testers")
	if next != "/auth/link" || c.MaxAge > int((10*time.Minute).Seconds()) {
		t.Fatalf("they go to %q with a session of %d s; want the link and ten minutes", next, c.MaxAge)
	}
	f.status(t, c, map[string]int{"/api/runs?repo=o/web": http.StatusForbidden, "/api/overview": http.StatusForbidden})
	if cfg := f.config(t, c); cfg["user"] != "sso" || cfg["linked"] != false || cfg["without_github"] != nil {
		t.Errorf("config = %v", cfg)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 0 {
		t.Errorf("GitHub was asked: %v", f.calls)
	}
}

func TestAnAuditorNeedsNoGitHubWhenTheBindingSaysSo(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, rbac.Binding{Provider: auth.LegacyIDPID, Group: "audit", Role: "auditor", WithoutGitHub: true})
	c, next := f.arrive(t, "otto", "audit")
	if next != "/" {
		t.Fatalf("they go to %q", next)
	}
	f.status(t, c, map[string]int{
		"/api/admin/audit?tenant=o": http.StatusOK, "/api/admin/audit/verify?tenant=o": http.StatusOK,
		"/api/admin/compliance": http.StatusOK, "/api/admin/policy/rules": http.StatusOK,
		"/api/admin/audit/export?tenant=o": http.StatusNotFound, "/api/admin/access": http.StatusNotFound, "/api/runs?repo=o/web": http.StatusNotFound,
	})
	if cfg := f.config(t, c); fmt.Sprint(cfg["roles"]) != "[auditor]" || cfg["empty_reason"] != "nothing_opened" {
		t.Errorf("config = %v", cfg)
	}
}

func TestTheLogNamesWhoHasOnlyAnID(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, testersOpenWeb,
		rbac.Binding{Provider: auth.LegacyIDPID, Group: "platform", Role: "admin"},
		rbac.Binding{Provider: auth.LegacyIDPID, Group: "audit", Role: "auditor", WithoutGitHub: true})
	tess, _ := f.arrive(t, "tess", "testers")
	admin := f.signIn(t, "ada", []string{"platform"}, "ada")
	auditor, _ := f.arrive(t, "otto", "audit")
	f.status(t, tess, map[string]int{"/api/runs?repo=o/web": http.StatusOK})
	seen := func(c *http.Cookie, actor string) string {
		t.Helper()
		rec := f.get("/api/admin/audit?tenant=o&action=read_runs&actor="+actor, c)
		var page struct {
			Entries []struct{ Actor, Name string }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("audit = %d %s", rec.Code, rec.Body)
		}
		return fmt.Sprint(page.Entries)
	}
	for _, tc := range []struct {
		who         string
		reader      *http.Cookie
		actor, want string
	}{
		{"an administrator reads the address", admin, "tess", "[{tess tess@corp.example}]"},
		{"an administrator finds it", admin, "TESS@corp", "[{tess tess@corp.example}]"},
		{"an auditor reads the id alone", auditor, "tess", "[{tess }]"},
		{"an auditor cannot search for the address", auditor, "tess@corp", "[]"},
	} {
		if got := seen(tc.reader, tc.actor); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.who, got, tc.want)
		}
	}
	for name, c := range map[string]struct {
		query, want string
	}{
		"holds what the page shows": {"&actor=tess@corp", "tess,read_runs"},
		"never holds the address":   {"", "tess,read_runs"},
	} {
		rec := f.get("/api/admin/audit/export?tenant=o&action=read_runs"+c.query, admin)
		if body := rec.Body.String(); rec.Code != http.StatusOK || !strings.Contains(body, c.want) || strings.Contains(body, "corp.example") {
			t.Errorf("the export %s: %d %s", name, rec.Code, body)
		}
	}
}

func (f *openFixture) putBindings(c *http.Cookie, list ...rbac.Binding) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]any{"bindings": list})
	return do(f.h, http.MethodPut, "/api/admin/access/bindings", func(r *http.Request) {
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.AddCookie(c)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", ssoPublicURL)
	})
}

func TestAnAdministratorOpensOnlyWhatTheyRead(t *testing.T) {
	t.Parallel()
	admins := rbac.Binding{Provider: auth.LegacyIDPID, Group: "platform", Role: "admin"}
	open := func(repos ...string) rbac.Binding {
		b := testersOpenWeb
		b.Repos = repos
		return b
	}
	f := newOpenFixture(t, admins)
	f.allow("ada", "o/web")
	c := f.signIn(t, "ada", []string{"platform"}, "ada")

	var many []string
	for i := range 101 {
		many = append(many, fmt.Sprintf("o/r%d", i))
	}
	lots := []rbac.Binding{admins}
	for part := range slices.Chunk(many, 20) {
		lots = append(lots, open(part...))
	}
	refusals := []struct {
		name string
		list []rbac.Binding
		code int
		say  string
	}{
		{"one that GitHub refuses them", []rbac.Binding{admins, open("o/web", "o/secret")}, http.StatusForbidden, "binding 2: open o/secret only with"},
		{"one that this server does not serve", []rbac.Binding{admins, open("x/elsewhere")}, http.StatusForbidden, "binding 2: open x/elsewhere only with"},
		{"a glob", []rbac.Binding{admins, open("o/*")}, http.StatusBadRequest, "is not owner/name"},
		{"too many at once", lots, http.StatusBadRequest, "at most 100 repositories"},
	}
	for _, tc := range refusals {
		if rec := f.putBindings(c, tc.list...); rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.say) {
			t.Errorf("%s = %d %s, want %d %q", tc.name, rec.Code, rec.Body, tc.code, tc.say)
		}
		if got := f.auth.Bindings.List(); len(got) != 1 {
			t.Fatalf("%s: the bindings changed: %+v", tc.name, got)
		}
	}
	if got := detailsOf(f.auditRows(t, "_system"), "ada/ada", "access.bindings.refused", ""); len(got) == 0 {
		t.Error("a refused opening is not in the audit log")
	}

	if rec := f.putBindings(c, admins, open("o/web")); rec.Code != http.StatusOK {
		t.Fatalf("one that they read = %d %s", rec.Code, rec.Body)
	}
	tess, _ := f.arrive(t, "tess", "testers")
	f.status(t, tess, map[string]int{"/api/runs?repo=o/web": http.StatusOK})

	f.revoke("ada", "o/web")
	f.now = f.now.Add(auth.ReadCacheTTL + time.Second)
	if rec := f.putBindings(c, admins, open("o/web"), rbac.Binding{Provider: auth.LegacyIDPID, Group: "engineers", Role: "viewer"}); rec.Code != http.StatusOK {
		t.Errorf("an edit that opens nothing new = %d %s", rec.Code, rec.Body)
	}
	managers := open("o/web")
	managers.Group = "managers"
	if rec := f.putBindings(c, admins, open("o/web"), managers); rec.Code != http.StatusForbidden {
		t.Errorf("the same repository for another group is a new opening: %d %s", rec.Code, rec.Body)
	}
	f.auth.AppReader = nil
	if rec := f.putBindings(c, admins, managers); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "this server has none") {
		t.Errorf("without an App = %d %s", rec.Code, rec.Body)
	}
}

func TestResolveSaysWhoReadsWithoutGitHub(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, rbac.Binding{Provider: auth.LegacyIDPID, Group: "platform", Role: "admin"}, testersOpenWeb)
	c := f.signIn(t, "ada", []string{"platform"}, "ada")
	var doc struct {
		Access        bool   `json:"access"`
		Note          string `json:"note"`
		WithoutGitHub bool   `json:"without_github"`
		Decisions     []struct {
			Action string `json:"action"`
			Allow  bool   `json:"allow"`
		} `json:"decisions"`
	}
	rec := f.get("/api/admin/access/resolve?provider=idp&group=testers&repo=o/web", c)
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("resolve = %d %s", rec.Code, rec.Body)
	}
	if !doc.Access || !doc.WithoutGitHub || !strings.Contains(doc.Note, "through the GitHub App, opened by binding 2: group=testers") {
		t.Errorf("doc = %+v", doc)
	}
	for _, d := range doc.Decisions {
		if d.Allow != (d.Action != "export") {
			t.Errorf("%s = %v", d.Action, d.Allow)
		}
	}
}

func TestAnOpenedRepositoryIsFollowedWithDiscovery(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, testersOpenWeb)
	c, _ := f.arrive(t, "tess", "testers")
	l := newTeamLister(map[string][]string{"": {"o/leak"}})
	policy := rbac.BindingsPolicy()
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Now: func() time.Time { return f.now }, Discover: l.deps()}, Options{
		Mode: core.ModeServer, Auth: f.auth, Policy: policy, Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: policy},
		Repos: []string{"o/*"}, SecureCookies: true,
	})
	got, mode := configRepos(t, s.Handler(), c)
	if !slices.Equal(got, []string{"o/web"}) || mode != fleet.DiscoveryRBACOnly {
		t.Errorf("repos = %v by %q", got, mode)
	}
	if !slices.Equal(l.followed, []string{"o/web"}) || len(l.calls) != 0 {
		t.Errorf("followed %v and listed GitHub as %v", l.followed, l.calls)
	}
}

func TestPreferencesOfSomebodyWithoutGitHubAreTheirOwn(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, testersOpenWeb)
	tess, _ := f.arrive(t, "tess", "testers")
	vera, _ := f.arrive(t, "vera", "testers")
	if rec := f.putPreferences(tess, sampleDoc); rec.Code != http.StatusOK {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	if got := preferencesOf(t, f.get(preferencesURL, tess)); len(got.Favourites) != 1 {
		t.Errorf("theirs = %+v", got)
	}
	if got := preferencesOf(t, f.get(preferencesURL, vera)); len(got.Favourites) != 0 {
		t.Errorf("somebody else reads them: %+v", got)
	}
}

func TestTheSameNameAtTwoProvidersIsTwoPeople(t *testing.T) {
	t.Parallel()
	const other = "other"
	there := testersOpenWeb
	there.Provider = other
	f := newOpenFixture(t, testersOpenWeb, there)
	f.auth.IDPs = map[string]auth.IdentityProvider{other: &oidc.IDP{
		Issuer: f.idp.URL, ClientID: ssoClientID, ClientSecret: secrets.Fixed(ssoClientSecret), PublicURL: ssoPublicURL, CallbackPath: "/auth/callback/" + other,
		GroupsClaim: "groups", Scopes: []string{"openid"}, Now: func() time.Time { return f.now },
	}}
	here, _ := f.arrive(t, "42", "testers")
	away, _ := f.arriveAt(t, other, "42", "testers")
	readers := map[string]bool{}
	for _, c := range []*http.Cookie{here, away, here} {
		r := httptest.NewRequest(http.MethodGet, "/api/runs", nil)
		r.AddCookie(c)
		name, page := f.srv.readerOf(r)
		if !page {
			t.Fatal("a signed-in person has no page")
		}
		readers[name] = true
	}
	if len(readers) != 2 {
		t.Errorf("the pages of two people belong to %d readers", len(readers))
	}
	if rec := f.putPreferences(here, sampleDoc); rec.Code != http.StatusOK {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	if got := preferencesOf(t, f.get(preferencesURL, away)); len(got.Favourites) != 0 {
		t.Errorf("the other person reads the preferences: %+v", got)
	}
}
