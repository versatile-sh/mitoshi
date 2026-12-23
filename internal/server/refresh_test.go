package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/accessapi"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

type bindingFixture struct {
	*authFixture
	st     *fakeStore
	srv    *Server
	h      http.Handler
	memMu  sync.Mutex
	member auth.Membership
	memErr error
}

func newBindingFixture(t *testing.T, bindings []rbac.Binding, repos ...string) *bindingFixture {
	t.Helper()
	f := &bindingFixture{authFixture: newAuthFixture(t), st: &fakeStore{}}
	store, err := rbac.NewBindingStore(bindings, "")
	if err != nil {
		t.Fatal(err)
	}
	f.auth.Bindings = store
	f.auth.RefreshEvery = 5 * time.Minute
	f.auth.Membership = func(context.Context, string) (auth.Membership, error) {
		f.memMu.Lock()
		defer f.memMu.Unlock()
		return f.member, f.memErr
	}
	policy := rbac.BindingsPolicy()
	f.srv = newTestServer(t, newFakeHub(), f.st, Options{
		Mode: core.ModeServer, Auth: f.auth, Repos: repos, SecureCookies: true, Policy: policy,
		Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: policy},
	})
	f.h = f.srv.Handler()
	return f
}

func (f *bindingFixture) setMember(m auth.Membership, err error) {
	f.memMu.Lock()
	defer f.memMu.Unlock()
	f.member, f.memErr = m, err
}

func (f *bindingFixture) get(path string, c *http.Cookie) int {
	return do(f.h, http.MethodGet, path, func(r *http.Request) { r.AddCookie(c) }).Code
}

func (f *bindingFixture) beginLogin(t *testing.T, accept string) (state string, oauth *http.Cookie) {
	t.Helper()
	rec := do(f.h, http.MethodGet, "/auth/login", nil)
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == httpx.CookieName(auth.OAuthCookie, true) {
			oauth = c
		}
	}
	return loc.Query().Get("state"), oauth
}

func TestSessionRefreshRevokesOnLostMembership(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubTeam: "acme/platform", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Teams: []string{"acme/platform"}}, nil)
	f.readable["tok-alice|o/web"] = true
	c := login(t, f.authFixture, f.h)
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusOK {
		t.Fatalf("member: %d", got)
	}
	f.setMember(auth.Membership{}, nil)
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusOK {
		t.Fatalf("before the refresh interval the session stands: %d", got)
	}
	f.now = f.now.Add(6 * time.Minute)
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusUnauthorized {
		t.Fatalf("after losing the team: %d", got)
	}
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusUnauthorized {
		t.Fatalf("the session must stay dropped: %d", got)
	}
	if !slices.Contains(f.st.auditActions(), "session.revoked") {
		t.Fatalf("audit = %v", f.st.auditActions())
	}
}

func TestSessionRefreshRevokesWhenTheTokenIsRevoked(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	c := login(t, f.authFixture, f.h)
	f.setMember(auth.Membership{}, auth.ErrTokenRevoked)
	f.now = f.now.Add(6 * time.Minute)
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusUnauthorized {
		t.Fatalf("revoked token: %d", got)
	}
}

func TestSessionRefreshSurvivesATransientGitHubError(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	c := login(t, f.authFixture, f.h)
	f.setMember(auth.Membership{}, errors.New("github is down"))
	f.now = f.now.Add(6 * time.Minute)
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusOK {
		t.Fatalf("a GitHub outage must not sign everyone out: %d", got)
	}
}

func TestBindingEditAppliesToLiveSessionsAtOnce(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	c := login(t, f.authFixture, f.h)
	if err := f.auth.Bindings.Replace([]rbac.Binding{{Provider: "github", GitHubOrg: "other", Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusUnauthorized {
		t.Fatalf("after the binding was removed: %d", got)
	}
}

func TestLoginWithoutAMatchingBindingIsDenied(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"other"}}, nil)
	callback := func(accept string) *http.Cookie {
		state, oauth := f.beginLogin(t, accept)
		rec := do(f.h, http.MethodGet, "/auth/callback?code=good-code&state="+url.QueryEscape(state), func(r *http.Request) {
			r.AddCookie(oauth)
			if accept != "" {
				r.Header.Set("Accept", accept)
			}
		})
		switch {
		case accept == "" && rec.Code != http.StatusForbidden:
			t.Fatalf("api client: %d", rec.Code)
		case accept != "" && (rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login?error=no_access&provider=github&request=")):
			t.Fatalf("browser: %d %s", rec.Code, rec.Header().Get("Location"))
		}
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == httpx.CookieName(auth.SessionCookie, true) && ck.MaxAge > 0 {
				return ck
			}
		}
		return nil
	}
	if callback("") != nil || callback("text/html") != nil {
		t.Fatal("a denied login must not set a session")
	}
	if !slices.Contains(f.st.auditActions(), "login.denied") {
		t.Fatalf("audit = %v", f.st.auditActions())
	}
}

func TestRepoScopedBindingHidesOtherRepos(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer", Repos: rbac.GlobList{"o/web"}}}, "o/web", "o/api")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	f.readable["tok-alice|o/api"] = true
	c := login(t, f.authFixture, f.h)
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusOK {
		t.Fatalf("scoped repo: %d", got)
	}
	if got := f.get("/api/runs?repo=o/api", c); got != http.StatusNotFound {
		t.Fatalf("repo outside the binding: %d", got)
	}
	rec := do(f.h, http.MethodGet, "/api/config", func(r *http.Request) { r.AddCookie(c) })
	var cfg struct {
		Repos []string `json:"repos"`
		Roles []string `json:"roles"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	if !slices.Equal(cfg.Repos, []string{"o/web"}) || !slices.Equal(cfg.Roles, []string{"viewer"}) {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestEveryListEndpointMirrorsGitHubPermissions(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "admin"}}, "o/web", "o/secret")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	c := login(t, f.authFixture, f.h)
	anon := do(f.h, http.MethodGet, "/api/config", nil)
	var anonCfg struct {
		Repos []string `json:"repos"`
	}
	_ = json.Unmarshal(anon.Body.Bytes(), &anonCfg)
	if len(anonCfg.Repos) != 0 {
		t.Fatalf("an anonymous caller must not learn the repository names: %v", anonCfg.Repos)
	}
	for _, p := range []string{
		"/api/runs?repo=o/secret", "/api/prs?repo=o/secret", "/api/pr?repo=o/secret&number=1",
		"/api/trends?repo=o/secret", "/api/run?repo=o/secret&id=1", "/api/run/logs?repo=o/secret&id=1&job=1",
		"/api/run/diagnosis?repo=o/secret&id=1", "/api/run/graph?repo=o/secret&id=1", "/api/run/analysis?repo=o/secret&id=1",
		"/api/run/samples?repo=o/secret&id=1&job=1", "/api/stream?repo=o/secret&id=1",
	} {
		if got := f.get(p, c); got != http.StatusNotFound {
			t.Errorf("%s with no GitHub access: %d, want 404", p, got)
		}
		if got := do(f.h, http.MethodGet, p, nil).Code; got != http.StatusUnauthorized {
			t.Errorf("%s anonymous: %d, want 401", p, got)
		}
	}
	rec := do(f.h, http.MethodGet, "/api/overview", func(r *http.Request) { r.AddCookie(c) })
	var ov struct {
		Repos []struct {
			Repo string `json:"repo"`
		} `json:"repos"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if rec.Code != http.StatusOK || len(ov.Repos) != 1 || ov.Repos[0].Repo != "o/web" {
		t.Fatalf("overview = %d %s", rec.Code, rec.Body.String())
	}
}

func doBody(h http.Handler, method, target, body string, mutate func(*http.Request)) (int, string) {
	rec := postJSON(h, target, body, func(r *http.Request) {
		r.Method = method
		if mutate != nil {
			mutate(r)
		}
	})
	return rec.Code, rec.Body.String()
}

func TestAccessAdminEndpoints(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{
		{Provider: "github", GitHubTeam: "acme/platform", Role: "admin"},
		{Provider: "github", GitHubOrg: "acme", Role: "viewer"},
	}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}, Teams: []string{"acme/platform"}}, nil)
	f.readable["tok-alice|o/web"] = true
	c := login(t, f.authFixture, f.h)
	withCookie := func(r *http.Request) {
		r.AddCookie(c)
		r.Header.Set("Origin", "https://va.example.com")
	}

	if code, _ := doBody(f.h, http.MethodGet, "/api/admin/access", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", code)
	}
	code, body := doBody(f.h, http.MethodGet, "/api/admin/access", "", withCookie)
	var doc accessapi.AccessDoc
	if code != http.StatusOK || json.Unmarshal([]byte(body), &doc) != nil || len(doc.Bindings) != 2 || len(doc.Users) != 1 || !doc.Editable {
		t.Fatalf("access = %d %s", code, body)
	}
	if u := doc.Users[0]; u.Login != "alice" || u.Roles[0] != "admin" || len(u.Grants) != 2 || u.Grants[0].Source == "" {
		t.Fatalf("user row = %+v", u)
	}

	code, body = doBody(f.h, http.MethodGet, "/api/admin/access/resolve?provider=github&team=Acme/Platform&repo=o/web", "", withCookie)
	var res accessapi.ResolveDoc
	if code != http.StatusOK || json.Unmarshal([]byte(body), &res) != nil || res.Roles[0] != "admin" || !res.Access || len(res.Decisions) != 4 {
		t.Fatalf("resolve = %d %s", code, body)
	}
	code, body = doBody(f.h, http.MethodGet, "/api/admin/access/resolve?provider=github&org=nobody", "", withCookie)
	if code != http.StatusOK || !strings.Contains(body, `"access":false`) {
		t.Fatalf("resolve nobody = %d %s", code, body)
	}

	put := `{"bindings":[{"provider":"github","github_org":"acme","role":"viewer"}]}`
	if code, _ := doBody(f.h, http.MethodPut, "/api/admin/access/bindings", put, func(r *http.Request) { r.AddCookie(c) }); code != http.StatusForbidden {
		t.Fatalf("a write without Origin: %d", code)
	}
	if code, body := doBody(f.h, http.MethodPut, "/api/admin/access/bindings", put, withCookie); code != http.StatusConflict {
		t.Fatalf("dropping my own admin binding: %d %s", code, body)
	}
	if code, _ := doBody(f.h, http.MethodPut, "/api/admin/access/bindings", `{"bindings":[{"provider":"nope","github_org":"a","role":"viewer"}]}`, withCookie); code != http.StatusBadRequest {
		t.Fatalf("unknown provider: %d", code)
	}
	next := `{"bindings":[{"provider":"github","github_team":"acme/platform","role":"admin"},{"provider":"github","github_org":"acme","role":"maintainer"}]}`
	if code, body := doBody(f.h, http.MethodPut, "/api/admin/access/bindings", next, withCookie); code != http.StatusOK || !strings.Contains(body, "maintainer") {
		t.Fatalf("put = %d %s", code, body)
	}
	if got := f.auth.Bindings.List(); len(got) != 2 || got[1].Role != "maintainer" {
		t.Fatalf("store = %v", got)
	}
	if code, body := doBody(f.h, http.MethodPost, "/api/admin/access/revoke", `{"login":"alice"}`, withCookie); code != http.StatusOK || !strings.Contains(body, `"revoked":1`) {
		t.Fatalf("revoke = %d %s", code, body)
	}
	if got := f.get("/api/runs?repo=o/web", c); got != http.StatusUnauthorized {
		t.Fatalf("after revoke: %d", got)
	}
	for _, want := range []string{"access.resolve", "access.bindings.replace", "access.revoke"} {
		if !slices.Contains(f.st.auditActions(), want) {
			t.Errorf("audit lacks %s: %v", want, f.st.auditActions())
		}
	}
}

func TestAccessAdminHiddenFromNonAdmins(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	c := login(t, f.authFixture, f.h)
	hdr := func(r *http.Request) {
		r.AddCookie(c)
		r.Header.Set("Origin", "https://va.example.com")
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/admin/access", ""},
		{http.MethodGet, "/api/admin/access/resolve?provider=github", ""},
		{http.MethodPut, "/api/admin/access/bindings", `{"bindings":[]}`},
		{http.MethodPost, "/api/admin/access/revoke", `{"login":"alice"}`},
	} {
		if code, _ := doBody(f.h, tc.method, tc.path, tc.body, hdr); code != http.StatusNotFound {
			t.Errorf("%s %s as a viewer: %d, want 404", tc.method, tc.path, code)
		}
	}
	if got := f.auth.Bindings.List(); len(got) != 1 {
		t.Fatalf("a refused write changed the bindings: %v", got)
	}
}

func TestProvidersEndpointListsButleaksNoSecret(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, nil, "o/web")
	f.auth.Providers = []auth.ProviderInfo{
		{ID: "github", Kind: "github", DisplayName: "GitHub", LoginURL: "/auth/login/github"},
		{ID: "okta", Kind: "okta", DisplayName: "Okta", LoginURL: "/auth/login/okta"},
	}
	f.auth.IDPs = map[string]auth.IdentityProvider{"okta": &oidc.IDP{Issuer: "https://acme.okta.com", ClientID: "c", ClientSecret: secrets.Fixed("top-secret")}}
	rec := do(f.h, http.MethodGet, "/api/auth/providers", nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "top-secret") || strings.Contains(rec.Body.String(), "acme.okta.com") {
		t.Fatalf("providers = %d %s", rec.Code, rec.Body.String())
	}
	var list []auth.ProviderInfo
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 2 || list[1].LoginURL != "/auth/login/okta" {
		t.Fatalf("list = %+v", list)
	}
	if got := do(f.h, http.MethodGet, "/auth/login", nil); got.Code != http.StatusFound || got.Header().Get("Location") != "/login" {
		t.Fatalf("several providers send /auth/login to the login page: %d %s", got.Code, got.Header().Get("Location"))
	}
	if got := do(f.h, http.MethodGet, "/auth/login/nope", nil); got.Code != http.StatusNotFound {
		t.Fatalf("unknown provider: %d", got.Code)
	}
	if got := do(f.h, http.MethodGet, "/auth/login/github", nil); got.Code != http.StatusFound || !strings.Contains(got.Header().Get("Location"), "/login/oauth/authorize") {
		t.Fatalf("github login: %d %s", got.Code, got.Header().Get("Location"))
	}
}
