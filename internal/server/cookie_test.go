package server

import (
	"net/http"
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func noteCookies(t *testing.T, next http.Handler, sent *[]*http.Cookie) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		for _, line := range w.Header().Values("Set-Cookie") {
			c, err := http.ParseSetCookie(line)
			if err != nil {
				t.Errorf("%s: %v in %q", r.URL.Path, err, line)
				continue
			}
			*sent = append(*sent, c)
		}
	})
}

func namesOf(sent []*http.Cookie) []string {
	var names []string
	for _, c := range sent {
		names = append(names, c.Name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func TestACookieOverHTTPSIsSetByThisHostOnly(t *testing.T) {
	t.Parallel()
	var sent []*http.Cookie
	company := newSSOFixture(t)
	company.h = noteCookies(t, company.h, &sent)
	company.allow("alice", "o/web")
	c := company.signIn(t, "alice", []string{"contractors"}, "alice")
	do(company.h, http.MethodPost, "/auth/logout", govWrite(c, ssoPublicURL))

	github := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	github.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	github.h = noteCookies(t, github.h, &sent)
	c = login(t, github.authFixture, github.h)
	if err := github.auth.Bindings.Replace([]rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "maintainer"}}); err != nil {
		t.Fatal(err)
	}
	before := len(sent)
	if github.get("/api/runs?repo=o/web", c); len(sent) != before+1 {
		t.Errorf("a change of the role sent %d cookies, want the new session", len(sent)-before)
	}

	if got, want := namesOf(sent), []string{"__Host-mitoshi_oauth", "__Host-mitoshi_session"}; !slices.Equal(got, want) {
		t.Errorf("the cookies are named %v, want %v", got, want)
	}
	ended := map[string]bool{}
	for _, c := range sent {
		if !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteLaxMode {
			t.Errorf("a browser refuses this cookie, or a script may read it: %s", c.Raw)
		}
		ended[c.Name] = ended[c.Name] || c.MaxAge < 0
	}
	if len(ended) != 2 || !ended["__Host-mitoshi_oauth"] || !ended["__Host-mitoshi_session"] {
		t.Errorf("not every cookie is taken back: %v", ended)
	}
}

func plainCookie(value string) *http.Cookie {
	return &http.Cookie{Name: auth.SessionCookie, Value: value}
}

func TestACookieOfAnotherHostOpensNothing(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.allow("alice", "o/web")
	alice, mallory := f.signIn(t, "alice", []string{"contractors"}, "alice"), f.signIn(t, "mallory", nil, "mallory")
	const page = "/api/runs?repo=o/web"
	for _, tc := range []struct {
		name    string
		cookies []*http.Cookie
		want    int
	}{
		{"alice", []*http.Cookie{alice}, http.StatusOK},
		{"the session of alice under the name that every host of the domain may set", []*http.Cookie{plainCookie(alice.Value)}, http.StatusUnauthorized},
		{"alice, where another host planted a session", []*http.Cookie{plainCookie(mallory.Value), alice}, http.StatusOK},
	} {
		if got := do(f.h, http.MethodGet, page, asBrowser(tc.cookies...)).Code; got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
	rec := do(f.h, http.MethodGet, "/auth/login", nil)
	state := cookieNamed(rec, auth.OAuthCookie)
	forged := &http.Cookie{Name: auth.OAuthCookie, Value: state.Value}
	if q := saidAtLogin(t, do(f.h, http.MethodGet, "/auth/callback?code=x&state=y", asBrowser(forged))); q.Get("reason") != auth.ReasonState {
		t.Errorf("a sign-in that another host began ends with %v", q)
	}
}

func (f *ssoFixture) signInBefore(t *testing.T, sub, login string) *http.Cookie {
	t.Helper()
	f.auth.Secure = false
	defer func() { f.auth.Secure = true }()
	return plainCookie(f.signIn(t, sub, []string{"contractors"}, login).Value)
}

func TestASessionFromBeforeThePrefixGoesOn(t *testing.T) {
	t.Parallel()
	const page, prefixed = "/api/runs?repo=o/web", "__Host-mitoshi_session"
	f := newSSOFixture(t)
	f.allow("alice", "o/web")
	f.allow("bob", "o/web")
	alice, bob := f.signInBefore(t, "alice", "alice"), f.signInBefore(t, "bob", "bob")

	first := do(f.h, http.MethodGet, page, asBrowser(alice))
	sent := first.Result().Cookies()
	if first.Code != http.StatusOK || len(sent) != 1 || sent[0].Name != prefixed || sent[0].Value != alice.Value || !sent[0].Secure || !sent[0].HttpOnly {
		t.Fatalf("the first request after the update: %d, cookies %v; want the page and the same session under the new name", first.Code, sent)
	}
	taken := sent[0]
	for name, cookies := range map[string][]*http.Cookie{"both names": {alice, taken}, "the new name alone": {taken}} {
		if rec := do(f.h, http.MethodGet, page, asBrowser(cookies...)); rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: %d, cookies %v; want the page and nothing new", name, rec.Code, rec.Result().Cookies())
		}
	}
	if rec := do(f.h, http.MethodGet, page, asBrowser(alice, bob)); rec.Code != http.StatusUnauthorized {
		t.Errorf("two sessions under the old name: %d, want neither, because this host sets one", rec.Code)
	}
	if rec := do(f.h, http.MethodPost, "/api/refresh?repo=o/web", govWrite(alice, "https://wiki.example.com")); rec.Code != http.StatusForbidden {
		t.Errorf("a write from another site with the old name: %d, want 403", rec.Code)
	}

	out := do(f.h, http.MethodPost, "/auth/logout", func(r *http.Request) {
		govWrite(alice, ssoPublicURL)(r)
		r.AddCookie(taken)
	})
	gone := map[string]bool{}
	for _, c := range out.Result().Cookies() {
		gone[c.Name] = c.MaxAge < 0 && c.Secure && c.Path == "/"
	}
	if out.Code != http.StatusOK || !gone[prefixed] || !gone[auth.SessionCookie] {
		t.Errorf("signing out: %d, takes back %v, want both names", out.Code, gone)
	}
	if rec := do(f.h, http.MethodGet, page, asBrowser(alice)); rec.Code != http.StatusUnauthorized {
		t.Errorf("the old name after signing out: %d", rec.Code)
	}
	if rec := do(f.h, http.MethodGet, page, asBrowser(bob)); rec.Code != http.StatusOK {
		t.Errorf("another person with a session from before: %d", rec.Code)
	}
}

func TestANewSessionIdCountsOnlyBehindThePrefix(t *testing.T) {
	t.Parallel()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	f.auth.Secure = false
	before := plainCookie(login(t, f.authFixture, f.h).Value)
	f.auth.Secure = true
	if err := f.auth.Bindings.Replace([]rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "maintainer"}}); err != nil {
		t.Fatal(err)
	}
	const page = "/api/runs?repo=o/web"
	rec := do(f.h, http.MethodGet, page, asBrowser(before))
	fresh := cookieNamed(rec, auth.SessionCookie)
	if rec.Code != http.StatusOK || fresh == nil || fresh.Value == before.Value {
		t.Fatalf("a session from before whose role changed: %d, %v; want a new id", rec.Code, fresh)
	}
	for _, tc := range []struct {
		name string
		c    *http.Cookie
		want int
	}{{"behind the prefix", fresh, http.StatusOK}, {"under the plain name", plainCookie(fresh.Value), http.StatusUnauthorized}} {
		if rec := do(f.h, http.MethodGet, page, asBrowser(tc.c)); rec.Code != tc.want {
			t.Errorf("the new id %s: %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}

func TestACookieWithoutHTTPSHasNoPrefix(t *testing.T) {
	t.Parallel()
	var sent []*http.Cookie
	f := newSSOFixtureTweaked(t, ssoPolicy, func(a *auth.Auth, o *Options) { a.Secure, o.SecureCookies = false, false })
	f.h = noteCookies(t, f.h, &sent)
	do(f.h, http.MethodGet, "/auth/login", nil)
	do(f.h, http.MethodPost, "/auth/logout", govWrite(nil, ssoPublicURL))
	if got, want := namesOf(sent), []string{"mitoshi_oauth", "mitoshi_session"}; !slices.Equal(got, want) {
		t.Errorf("the cookies are named %v, want %v: a browser refuses the prefix without HTTPS", got, want)
	}
	for _, c := range sent {
		if c.Secure {
			t.Errorf("a browser drops this cookie without HTTPS: %s", c.Raw)
		}
	}
}
