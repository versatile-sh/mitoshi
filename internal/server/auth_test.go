package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

type fakeReader struct {
	mu       *sync.Mutex
	token    string
	readable map[string]bool
	calls    *map[string]int
}

func (f fakeReader) GetJSON(ctx context.Context, path string, v any) error {
	f.mu.Lock()
	(*f.calls)[f.token+path]++
	f.mu.Unlock()
	if path == "/user" {
		return json.Unmarshal([]byte(`{"login":"`+strings.TrimPrefix(f.token, "tok-")+`"}`), v)
	}
	repo := strings.TrimPrefix(path, "/repos/")
	if f.readable[f.token+"|"+repo] {
		return json.Unmarshal([]byte(`{"full_name":"`+repo+`"}`), v)
	}
	return errors.New("not found")
}

type authFixture struct {
	auth     *auth.Auth
	calls    map[string]int
	mu       sync.Mutex
	readable map[string]bool
	now      time.Time
	idp      *httptest.Server
	idpHits  []url.Values
}

func newAuthFixture(t *testing.T) *authFixture {
	t.Helper()
	f := &authFixture{calls: map[string]int{}, readable: map[string]bool{}, now: time.Unix(1700000000, 0)}
	f.idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.idpHits = append(f.idpHits, r.PostForm)
		f.mu.Unlock()
		if r.PostForm.Get("code") != "good-code" || r.PostForm.Get("code_verifier") == "" {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-alice"})
	}))
	t.Cleanup(f.idp.Close)
	f.auth = &auth.Auth{
		Keys: secrets.FixedRing(testKey), ClientID: "cid", ClientSecret: secrets.Fixed("csecret"), PublicURL: "https://va.example.com",
		WebBase: f.idp.URL, Secure: true, Now: func() time.Time { return f.now },
		NewClient: func(token string) core.RepoReader {
			return fakeReader{mu: &f.mu, token: token, readable: f.readable, calls: &f.calls}
		},
	}
	return f
}

func (f *authFixture) server(t *testing.T, hub *fakeHub, repos ...string) *Server {
	t.Helper()
	return newTestServer(t, hub, &fakeStore{}, Options{Mode: core.ModeServer, Auth: f.auth, Repos: repos, SecureCookies: true})
}

func login(t *testing.T, f *authFixture, h http.Handler) *http.Cookie {
	t.Helper()
	rec := do(h, http.MethodGet, "/auth/login", nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("login: %d", rec.Code)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	q := loc.Query()
	if !strings.HasPrefix(rec.Header().Get("Location"), f.idp.URL+"/login/oauth/authorize?") ||
		q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" ||
		q.Get("client_id") != "cid" || q.Get("redirect_uri") != "https://va.example.com/auth/callback" {
		t.Fatalf("authorize url = %s", loc)
	}
	var stateCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == httpx.CookieName(auth.OAuthCookie, f.auth.Secure) {
			stateCookie = c
		}
	}
	if stateCookie == nil || !stateCookie.HttpOnly || stateCookie.Secure != f.auth.Secure {
		t.Fatalf("state cookie = %+v", stateCookie)
	}
	cb := do(h, http.MethodGet, "/auth/callback?code=good-code&state="+url.QueryEscape(q.Get("state")), func(r *http.Request) { r.AddCookie(stateCookie) })
	if cb.Code != http.StatusSeeOther {
		t.Fatalf("callback: %d %s", cb.Code, cb.Body.String())
	}
	for _, c := range cb.Result().Cookies() {
		if c.Name == httpx.CookieName(auth.SessionCookie, f.auth.Secure) && c.MaxAge > 0 {
			if !c.HttpOnly || c.Secure != f.auth.Secure || c.SameSite != http.SameSiteLaxMode {
				t.Fatalf("session cookie flags = %+v", c)
			}
			if strings.Contains(c.Value, "tok-alice") {
				t.Fatal("token leaked into the cookie")
			}
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func TestOAuthFlowAndPKCE(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s := f.server(t, newFakeHub(), "o/r")
	c := login(t, f, s.Handler())
	f.mu.Lock()
	hit := f.idpHits[0]
	f.mu.Unlock()
	if hit.Get("client_secret") != "csecret" || hit.Get("redirect_uri") != "https://va.example.com/auth/callback" {
		t.Fatalf("exchange form = %v", hit)
	}
	rec := do(s.Handler(), http.MethodGet, "/api/config", func(r *http.Request) { r.AddCookie(c) })
	var cfg map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	if cfg["user"] != "alice" || cfg["mode"] != "server" {
		t.Fatalf("config = %v", cfg)
	}
}

func TestTheSecretForGitHubNeverFollowsARedirect(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	bounce := httptest.NewServer(http.RedirectHandler(f.idp.URL+"/login/oauth/access_token", http.StatusTemporaryRedirect))
	t.Cleanup(bounce.Close)
	f.auth.WebBase = bounce.URL
	h := f.server(t, newFakeHub(), "o/r").Handler()
	rec := do(h, http.MethodGet, "/auth/login", nil)
	at, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	back := do(h, http.MethodGet, "/auth/callback?code=good-code&state="+url.QueryEscape(at.Query().Get("state")), func(r *http.Request) {
		for _, c := range rec.Result().Cookies() {
			r.AddCookie(c)
		}
	})
	if back.Code != http.StatusBadRequest {
		t.Errorf("a sign-in over a redirect: %d %s", back.Code, back.Body)
	}
	if _, err := (&auth.DeviceFlow{ClientID: "cid", WebBase: bounce.URL, Now: func() time.Time { return f.now }}).Start(t.Context()); err == nil {
		t.Error("a sign-in of the terminal went over a redirect")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.idpHits) != 0 {
		t.Errorf("the other host was sent %v", f.idpHits)
	}
}

func TestCallbackRejectsBadStateAndCode(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s := f.server(t, newFakeHub(), "o/r")
	h := s.Handler()
	rec := do(h, http.MethodGet, "/auth/login", nil)
	var stateCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		stateCookie = c
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	state := loc.Query().Get("state")
	tampered := &http.Cookie{Name: stateCookie.Name, Value: stateCookie.Value[:len(stateCookie.Value)-2] + "xx"}
	tests := []struct {
		name   string
		target string
		cookie *http.Cookie
	}{
		{"no cookie", "/auth/callback?code=good-code&state=" + state, nil},
		{"tampered cookie", "/auth/callback?code=good-code&state=" + state, tampered},
		{"state mismatch", "/auth/callback?code=good-code&state=other", stateCookie},
		{"missing code", "/auth/callback?state=" + state, stateCookie},
		{"idp refuses code", "/auth/callback?code=bad&state=" + state, stateCookie},
	}
	for _, tc := range tests {
		rec := do(h, http.MethodGet, tc.target, func(r *http.Request) {
			if tc.cookie != nil {
				r.AddCookie(tc.cookie)
			}
		})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", tc.name, rec.Code)
		}
	}
}

func TestSessionCookieTamperAndExpiry(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s := f.server(t, newFakeHub(), "o/r")
	h := s.Handler()
	c := login(t, f, h)

	probe := func(cookie *http.Cookie) int {
		return do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) {
			if cookie != nil {
				r.AddCookie(cookie)
			}
		}).Code
	}
	f.readable["tok-alice|o/r"] = true
	if got := probe(c); got != 200 {
		t.Fatalf("valid session: %d", got)
	}
	flipped := *c
	last := flipped.Value[len(flipped.Value)-1]
	repl := byte('A')
	if last == 'A' {
		repl = 'B'
	}
	flipped.Value = flipped.Value[:len(flipped.Value)-1] + string(repl)
	if got := probe(&flipped); got != 401 {
		t.Fatalf("tampered signature: %d", got)
	}
	payloadTampered := *c
	payloadTampered.Value = "AAAA" + c.Value[4:]
	if got := probe(&payloadTampered); got != 401 {
		t.Fatalf("tampered payload: %d", got)
	}
	if got := probe(nil); got != 401 {
		t.Fatalf("no cookie: %d", got)
	}
	f.now = f.now.Add(auth.SessionTTL + time.Second)
	if got := probe(c); got != 401 {
		t.Fatalf("expired session: %d", got)
	}
}

func TestAuthorizationHidesUnreadableRepos(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	hub := newFakeHub()
	s := f.server(t, hub, "o/*")
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|o/open"] = true
	get := func(repo string) int {
		return do(h, http.MethodGet, "/api/runs?repo="+repo, func(r *http.Request) { r.AddCookie(c) }).Code
	}
	if got := get("o/open"); got != 200 {
		t.Fatalf("readable: %d", got)
	}
	if got := get("o/secret"); got != 404 {
		t.Fatalf("unreadable: %d", got)
	}
	if got := get("evil/open"); got != 404 {
		t.Fatalf("outside allowlist: %d", got)
	}
	if rec := do(h, http.MethodGet, "/api/stream?repo=o/secret", func(r *http.Request) { r.AddCookie(c) }); rec.Code != 404 {
		t.Fatalf("stream unreadable: %d", rec.Code)
	}
}

func TestPermissionCacheExpiresAndPurges(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s := f.server(t, newFakeHub(), "o/r")
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|o/r"] = true
	get := func() int {
		return do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.AddCookie(c) }).Code
	}
	count := func() int {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.calls["tok-alice/repos/o/r"]
	}
	get()
	get()
	if count() != 1 {
		t.Fatalf("GitHub checks = %d, want 1 within 60 s", count())
	}
	f.now = f.now.Add(auth.ReadCacheTTL + time.Second)
	f.readable["tok-alice|o/r"] = false
	if got := get(); got != 404 || count() != 2 {
		t.Fatalf("after ttl: %d checks=%d", got, count())
	}
	f.readable["tok-alice|o/r"] = true
	f.auth.PurgeAll()
	if got := get(); got != 200 || count() != 3 {
		t.Fatalf("after purge: %d checks=%d", got, count())
	}
}

func TestWebhookPurgesPermissionCache(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	hub := newFakeHub()
	s := newTestServer(t, hub, &fakeStore{}, Options{Mode: core.ModeServer, Auth: f.auth, Repos: []string{"o/r"}, WebhookSecret: webhookSecret})
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|o/r"] = true
	get := func() int {
		return do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.AddCookie(c) }).Code
	}
	if get() != 200 {
		t.Fatal("initial read denied")
	}
	f.readable["tok-alice|o/r"] = false
	if get() != 200 {
		t.Fatal("cache not used")
	}
	body := `{"action":"removed"}`
	for _, ev := range []string{"member", "membership", "repository", "installation_repositories"} {
		f.auth.PurgeAll()
		f.readable["tok-alice|o/r"] = true
		if get() != 200 {
			t.Fatalf("%s: fresh read denied", ev)
		}
		f.readable["tok-alice|o/r"] = false
		if rec := postWebhook(h, ev, "d-"+ev, sign(webhookSecret, []byte(body)), body); rec.Code != 202 {
			t.Fatalf("%s: %d", ev, rec.Code)
		}
		if got := get(); got != 404 {
			t.Fatalf("%s did not purge cache: %d", ev, got)
		}
	}
}

func TestLogoutNeedsPostOriginAndPurges(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s := f.server(t, newFakeHub(), "o/r")
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|o/r"] = true
	req := func(method, origin string) int {
		return do(h, method, "/auth/logout", func(r *http.Request) {
			r.AddCookie(c)
			if origin != "" {
				r.Header.Set("Origin", origin)
			}
		}).Code
	}
	if got := req(http.MethodGet, ""); got == 200 {
		t.Fatalf("GET logout: %d", got)
	}
	if got := req(http.MethodPost, ""); got != http.StatusForbidden {
		t.Fatalf("no origin: %d", got)
	}
	if got := req(http.MethodPost, "https://evil.example"); got != http.StatusForbidden {
		t.Fatalf("foreign origin: %d", got)
	}
	if got := req(http.MethodPost, "https://va.example.com"); got != 200 {
		t.Fatalf("logout: %d", got)
	}
	rec := do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.AddCookie(c) })
	if rec.Code != 401 {
		t.Fatalf("session survived logout: %d", rec.Code)
	}
}

type denyAll struct{}

func (denyAll) CanRead(ctx context.Context, u auth.User, repo string) (bool, error) {
	return false, nil
}

func TestAuthorizerIsPluggable(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	s := newTestServer(t, newFakeHub(), nil, Options{Mode: core.ModeServer, Auth: f.auth, Authz: denyAll{}, Repos: []string{"o/r"}})
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|o/r"] = true
	if got := do(h, http.MethodGet, "/api/runs?repo=o/r", func(r *http.Request) { r.AddCookie(c) }).Code; got != 404 {
		t.Fatalf("custom authorizer ignored: %d", got)
	}
}
