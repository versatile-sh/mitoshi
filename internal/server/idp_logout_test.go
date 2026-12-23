package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
)

const logoutEvent = "http://schemas.openid.net/event/backchannel-logout"

func (f *ssoFixture) signInAt(t *testing.T, sub, sid, ghUser string) *http.Cookie {
	t.Helper()
	res := f.idpLogin(t, nil, f.idToken(sub, []string{"platform"}, func(c map[string]any) { c["sid"] = sid }))
	if res.session == nil {
		t.Fatalf("sign-in: %d", res.code)
	}
	c, code := f.link(t, res.session, ghUser)
	if code != http.StatusSeeOther {
		t.Fatalf("link: %d", code)
	}
	return c
}

func (f *ssoFixture) logoutToken(mutate func(map[string]any)) string {
	c := map[string]any{
		"iss": f.idp.URL, "aud": ssoClientID, "iat": f.now.Unix(), "exp": f.now.Add(2 * time.Minute).Unix(), "jti": "j-1",
		"events": map[string]any{logoutEvent: map[string]any{}},
	}
	mutate(c)
	return f.idp.sign(c, "rsa")
}

func sendLogout(h http.Handler, provider, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/auth/backchannel-logout/"+provider, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.RemoteAddr = "203.0.113.9:443"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func (f *ssoFixture) providerLogout(mutate func(map[string]any)) *httptest.ResponseRecorder {
	return sendLogout(f.h, "idp", url.Values{"logout_token": {f.logoutToken(mutate)}}.Encode())
}

func (f *ssoFixture) alive(h http.Handler, c *http.Cookie) bool {
	return do(h, http.MethodGet, "/api/runs?repo=o/web", func(r *http.Request) { r.AddCookie(c) }).Code == http.StatusOK
}

func TestProviderEndsOneSessionOrEverySessionOfAPerson(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.allow("erin-gh", "o/web")
	f.allow("bob", "o/web")
	laptop, phone, other := f.signInAt(t, "erin", "s-1", "erin-gh"), f.signInAt(t, "erin", "s-2", "erin-gh"), f.signInAt(t, "bob", "s-3", "bob")
	if rec := f.providerLogout(func(c map[string]any) { c["sid"] = "s-1" }); rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("by session: %d %v", rec.Code, rec.Header())
	}
	if f.alive(f.h, laptop) || !f.alive(f.h, phone) || !f.alive(f.h, other) {
		t.Fatal("a session id must end that session only")
	}
	if got := f.lastAudit(t, "_system", "logout.provider"); !strings.Contains(got, "sessions=1") {
		t.Fatalf("audit = %q", got)
	}
	if rec := f.providerLogout(func(c map[string]any) { c["sub"] = "erin" }); rec.Code != http.StatusOK {
		t.Fatalf("by person: %d", rec.Code)
	}
	if f.alive(f.h, phone) || !f.alive(f.h, other) {
		t.Fatal("a subject must end every session of that person and of nobody else")
	}
}

func TestAnOldLogoutTokenDoesNotEndALaterSession(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.allow("erin-gh", "o/web")
	token := f.logoutToken(func(c map[string]any) { c["sub"], c["exp"] = "erin", f.now.Add(time.Hour).Unix() })
	f.now = f.now.Add(10 * time.Minute)
	c := f.signInAt(t, "erin", "s-9", "erin-gh")
	if rec := sendLogout(f.h, "idp", url.Values{"logout_token": {token}}.Encode()); rec.Code != http.StatusOK {
		t.Fatalf("replay: %d", rec.Code)
	}
	if !f.alive(f.h, c) {
		t.Fatal("a token from before the sign-in ended the session")
	}
}

func TestLogoutTokensThatAreRefused(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.allow("erin-gh", "o/web")
	c := f.signInAt(t, "erin", "s-1", "erin-gh")
	token := func(mutate func(map[string]any)) string {
		return url.Values{"logout_token": {f.logoutToken(func(c map[string]any) {
			c["sub"], c["sid"] = "erin", "s-1"
			mutate(c)
		})}}.Encode()
	}
	good := token(func(map[string]any) {})
	idToken := f.idToken("erin", nil, func(c map[string]any) { c["sid"] = "s-1" })("n-1")
	cases := map[string]string{
		"an ID token":         url.Values{"logout_token": {f.idp.sign(idToken, "rsa")}}.Encode(),
		"a nonce":             token(func(c map[string]any) { c["nonce"] = "n-1" }),
		"no event":            token(func(c map[string]any) { delete(c, "events") }),
		"another event":       token(func(c map[string]any) { c["events"] = map[string]any{"https://example.com/other": map[string]any{}} }),
		"event not an object": token(func(c map[string]any) { c["events"] = map[string]any{logoutEvent: "yes"} }),
		"another audience":    token(func(c map[string]any) { c["aud"] = "someone" }),
		"another issuer":      token(func(c map[string]any) { c["iss"] = "https://evil.example" }),
		"expired":             token(func(c map[string]any) { c["exp"] = f.now.Add(-time.Hour).Unix() }),
		"no expiry":           token(func(c map[string]any) { delete(c, "exp") }),
		"from the future":     token(func(c map[string]any) { c["iat"] = f.now.Add(time.Hour).Unix() }),
		"no issue time":       token(func(c map[string]any) { delete(c, "iat") }),
		"no id":               token(func(c map[string]any) { delete(c, "jti") }),
		"nobody":              token(func(c map[string]any) { delete(c, "sub"); delete(c, "sid") }),
		"broken signature":    good[:len(good)-6] + "AAAAAA",
		"no token":            "",
		"too large":           "logout_token=" + strings.Repeat("a", 70<<10),
	}
	for name, body := range cases {
		rec := sendLogout(f.h, "idp", body)
		var out struct{ Error string }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != http.StatusBadRequest || out.Error != "invalid_request" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		if !f.alive(f.h, c) {
			t.Fatalf("%s: ended the session", name)
		}
	}
	if rec := sendLogout(f.h, "nobody", good); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown provider: %d", rec.Code)
	}
	if rec := sendLogout(f.h, "idp", good); rec.Code != http.StatusOK || f.alive(f.h, c) {
		t.Fatalf("the good token: %d", rec.Code)
	}
}

func assertProviderLogoutOnEveryReplica(t *testing.T, shared *state.Stores) {
	t.Helper()
	f := newSSOFixtureTweaked(t, ssoPolicy, func(a *auth.Auth, _ *Options) { a.State = shared })
	id := strconv.FormatInt(time.Now().UnixNano(), 36)
	sub, sid, account := "erin-"+id, "s-"+id, "erin-gh-"+id
	f.allow(account, "o/web")
	second := &auth.Auth{
		Keys: f.auth.Keys, ClientID: f.auth.ClientID, ClientSecret: f.auth.ClientSecret, PublicURL: f.auth.PublicURL, WebBase: f.auth.WebBase,
		Secure: true, Now: f.auth.Now, StaticLinks: f.auth.StaticLinks, NewClient: f.auth.NewClient, IDP: f.auth.IDP, State: shared,
	}
	other := newTestServer(t, newFakeHub(), f.store, Options{
		Mode: core.ModeServer, Auth: second, Authz: &guard.PolicyAuthorizer{Auth: second, Policy: f.policy}, Policy: f.policy, Repos: []string{"o/*"}, SecureCookies: true,
	}).Handler()
	c := f.signInAt(t, sub, sid, account)
	if !f.alive(f.h, c) || !f.alive(other, c) {
		t.Fatal("a session must work on both replicas")
	}
	if rec := f.providerLogout(func(c map[string]any) { c["sid"] = sid }); rec.Code != http.StatusOK {
		t.Fatalf("logout: %d", rec.Code)
	}
	if f.alive(f.h, c) || f.alive(other, c) {
		t.Fatal("the session must end on both replicas")
	}
}

func TestProviderLogoutReachesEveryReplicaMemory(t *testing.T) {
	t.Parallel()
	assertProviderLogoutOnEveryReplica(t, state.NewMemory())
}

func TestProviderLogoutReachesEveryReplicaPostgres(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	assertProviderLogoutOnEveryReplica(t, postgresStatesForTest(t, dsn))
}

func (f *ssoFixture) signOut(t *testing.T, c *http.Cookie) map[string]string {
	t.Helper()
	rec := do(f.h, http.MethodPost, "/auth/logout", func(r *http.Request) {
		r.AddCookie(c)
		r.Header.Set("Origin", ssoPublicURL)
	})
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("sign out: %d %s", rec.Code, rec.Body.String())
	}
	if f.alive(f.h, c) {
		t.Fatal("the session is still alive")
	}
	return out
}

func TestSignOutStaysHereUnlessItIsAskedFor(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.idp.set("end_session_endpoint", f.idp.URL+"/end")
	f.allow("erin-gh", "o/web")
	if out := f.signOut(t, f.signInAt(t, "erin", "s-1", "erin-gh")); out["status"] != "ok" || out["redirect"] != "" {
		t.Fatalf("answer = %v", out)
	}
}

func TestSignOutGoesOnToTheProvider(t *testing.T) {
	t.Parallel()
	for name, back := range map[string]string{"standard": "post_logout_redirect_uri", "own name": "logout_uri"} {
		f := newSSOFixtureTweaked(t, ssoPolicy, func(a *auth.Auth, _ *Options) {
			p := a.IDP.(*oidc.IDP)
			p.EndSession, p.LogoutReturn = true, back
		})
		f.idp.set("end_session_endpoint", f.idp.URL+"/end?tenant=1")
		f.allow("erin-gh", "o/web")
		out := f.signOut(t, f.signInAt(t, "erin", "s-1", "erin-gh"))
		if !strings.HasPrefix(out["redirect"], "/auth/logout/continue?ticket=") || strings.Contains(out["redirect"], f.idp.URL) {
			t.Fatalf("%s: answer = %v", name, out)
		}
		rec := do(f.h, http.MethodGet, out["redirect"], nil)
		to, err := url.Parse(rec.Header().Get("Location"))
		if err != nil || rec.Code != http.StatusSeeOther || !strings.HasPrefix(to.String(), f.idp.URL+"/end?tenant=1&") {
			t.Fatalf("%s: %d %v", name, rec.Code, to)
		}
		q := to.Query()
		if q.Get("client_id") != ssoClientID || q.Get(back) != ssoPublicURL+"/" || (q.Get("id_token_hint") != "") != (name == "standard") {
			t.Fatalf("%s: query = %v", name, q)
		}
		if again := do(f.h, http.MethodGet, out["redirect"], nil); again.Header().Get("Location") != "/" {
			t.Fatalf("%s: a ticket works twice: %v", name, again.Header().Get("Location"))
		}
	}
}

func TestSignOutWorksWhileTheProviderIsDown(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureTweaked(t, ssoPolicy, func(a *auth.Auth, _ *Options) { a.IDP.(*oidc.IDP).EndSession = true })
	f.allow("erin-gh", "o/web")
	c := f.signInAt(t, "erin", "s-1", "erin-gh")
	f.now = f.now.Add(2 * time.Hour)
	f.idp.Close()
	if out := f.signOut(t, c); out["redirect"] != "" {
		t.Fatalf("answer = %v", out)
	}
}
