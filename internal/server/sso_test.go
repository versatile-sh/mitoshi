package server

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	ssoClientID     = "mitoshi-client"
	ssoClientSecret = "idp-secret"
	ssoPublicURL    = "https://va.example.com"
	ssoScimToken    = "scim-token-0123456789abcdef012345678"
)

var (
	ecOnce sync.Once
	ecKey  *ecdsa.PrivateKey
)

func testECKey() *ecdsa.PrivateKey {
	ecOnce.Do(func() {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			panic(err)
		}
		ecKey = k
	})
	return ecKey
}

func ecJWK(kid string, k *ecdsa.PublicKey) map[string]string {
	raw, _ := k.Bytes()
	return map[string]string{
		"kty": "EC", "kid": kid, "crv": "P-256", "alg": "ES256", "use": "sig",
		"x": b64(raw[1:33]), "y": b64(raw[33:65]),
	}
}

func signES256(key *ecdsa.PrivateKey, kid string, claims map[string]any) (string, error) {
	hdr, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": kid, "typ": "JWT"})
	pl, _ := json.Marshal(claims)
	signing := b64(hdr) + "." + b64(pl)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", err
	}
	sig := append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	return signing + "." + b64(sig), nil
}

type idpCode struct {
	back      string
	nonce     string
	challenge string
	claims    map[string]any
}

type idpServer struct {
	*httptest.Server
	rsaKey *rsa.PrivateKey
	mu     sync.Mutex
	codes  map[string]idpCode
	seq    int
	issuer string
	secret string
	extra  map[string]any
	asked  map[string]int
}

func (s *idpServer) set(field string, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extra[field] = v
}

func (s *idpServer) times(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[path]
}

func (s *idpServer) client(r *http.Request) (id, secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if methods, _ := s.extra["token_endpoint_auth_methods_supported"].([]string); slices.Contains(methods, "client_secret_post") {
		if r.Header.Get("Authorization") != "" {
			return "", ""
		}
		return r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if r.PostForm.Has("client_secret") {
		return "", ""
	}
	id, secret, _ = r.BasicAuth()
	return id, secret
}

func newIDPServer(t *testing.T) *idpServer {
	t.Helper()
	rk, _ := testKeys(t)
	s := &idpServer{rsaKey: rk, codes: map[string]idpCode{}, secret: ssoClientSecret, extra: map[string]any{}, asked: map[string]int{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		doc := map[string]any{
			"issuer": s.issuer, "authorization_endpoint": s.URL + "/authorize",
			"token_endpoint": s.URL + "/token", "jwks_uri": s.URL + "/jwks",
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asked[r.URL.Path]++
		maps.Copy(doc, s.extra)
		_ = json.NewEncoder(w).Encode(doc)
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{jwk("rsa-1", &s.rsaKey.PublicKey), ecJWK("ec-1", &testECKey().PublicKey)}})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		s.mu.Lock()
		c, ok := s.codes[r.PostForm.Get("code")]
		delete(s.codes, r.PostForm.Get("code"))
		s.mu.Unlock()
		if id, secret := s.client(r); id != ssoClientID || secret != s.secret {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_client"})
			return
		}
		if !ok ||
			r.PostForm.Get("redirect_uri") != c.back || auth.PKCEChallenge(r.PostForm.Get("code_verifier")) != c.challenge {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": s.sign(c.claims, "rsa")})
	})
	s.Server = httptest.NewServer(mux)
	s.issuer = s.URL
	t.Cleanup(s.Close)
	return s
}

func (s *idpServer) sign(claims map[string]any, alg string) string {
	if alg == "ec" {
		tok, _ := signES256(testECKey(), "ec-1", claims)
		return tok
	}
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "rsa-1", "typ": "JWT"})
	pl, _ := json.Marshal(claims)
	signing := b64(hdr) + "." + b64(pl)
	sum := sha256.Sum256([]byte(signing))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, s.rsaKey, crypto.SHA256, sum[:])
	return signing + "." + b64(sig)
}

func (s *idpServer) register(nonce, challenge string, claims map[string]any) string {
	return s.registerFor(ssoPublicURL+"/auth/callback", nonce, challenge, claims)
}

func (s *idpServer) registerFor(back, nonce, challenge string, claims map[string]any) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	code := fmt.Sprintf("idp-code-%d", s.seq)
	s.codes[code] = idpCode{back: back, nonce: nonce, challenge: challenge, claims: claims}
	return code
}

type ghRepo struct {
	Visibility string
	Topics     []string
}

type ssoFixture struct {
	idp      *idpServer
	gh       *httptest.Server
	auth     *auth.Auth
	store    model.Store
	hub      *fakeHub
	srv      *Server
	h        http.Handler
	policy   *rbac.Policy
	now      time.Time
	mu       sync.Mutex
	readable map[string]bool
	repos    map[string]ghRepo
	calls    map[string]int
}

type ghClient struct {
	f     *ssoFixture
	token string
}

func (c ghClient) GetJSON(ctx context.Context, path string, v any) error {
	c.f.mu.Lock()
	c.f.calls[c.token+path]++
	c.f.mu.Unlock()
	if path == "/user" {
		return json.Unmarshal([]byte(`{"login":"`+strings.TrimPrefix(c.token, "tok-")+`"}`), v)
	}
	repo := strings.TrimPrefix(path, "/repos/")
	c.f.mu.Lock()
	ok := c.f.readable[c.token+"|"+repo]
	meta, known := c.f.repos[strings.ToLower(repo)]
	c.f.mu.Unlock()
	if !ok {
		return errors.New("not found")
	}
	doc := map[string]any{"full_name": repo}
	if known {
		doc["visibility"] = meta.Visibility
		doc["topics"] = meta.Topics
	}
	b, _ := json.Marshal(doc)
	return json.Unmarshal(b, v)
}

const ssoPolicy = `{
  "version": 1,
  "roles": {"admin": ["platform"], "auditor": ["auditors"]},
  "rules": [
    {"id": "admins", "effect": "allow", "subject": {"roles": ["admin"]}, "resource": {"owners": ["o"]}},
    {"id": "infra-lock", "effect": "deny", "subject": {"not_groups": ["platform"]}, "resource": {"repos": ["infra-*"]}},
    {"id": "contractors-public-ci", "effect": "allow", "subject": {"groups": ["contractors"]},
     "resource": {"topics": ["public-ci"]}, "actions": ["read_runs", "read_samples", "read_analysis"]},
    {"id": "auditors", "effect": "allow", "subject": {"roles": ["auditor"]}}
  ],
  "links": {"erin@corp.example": "erin-gh"}
}`

const ssoSystemPolicy = `{
  "version": 1,
  "roles": {"admin": ["platform"], "auditor": ["auditors"]},
  "rules": [
    {"id": "admins", "effect": "allow", "subject": {"roles": ["admin"]}, "resource": {"owners": ["o", "_system"]}},
    {"id": "infra-lock", "effect": "deny", "subject": {"not_groups": ["platform"]}, "resource": {"repos": ["infra-*"]}},
    {"id": "contractors-public-ci", "effect": "allow", "subject": {"groups": ["contractors"]},
     "resource": {"topics": ["public-ci"]}, "actions": ["read_runs", "read_samples", "read_analysis"]},
    {"id": "auditors", "effect": "allow", "subject": {"roles": ["auditor"]}}
  ],
  "links": {"erin@corp.example": "erin-gh"}
}`

func newSSOFixture(t *testing.T) *ssoFixture {
	t.Helper()
	return newSSOFixtureWith(t, ssoPolicy)
}

func newSSOFixtureWith(t *testing.T, policyJSON string) *ssoFixture {
	t.Helper()
	return newSSOFixtureTweaked(t, policyJSON, nil)
}

func newSSOFixtureTweaked(t *testing.T, policyJSON string, tweak func(*auth.Auth, *Options)) *ssoFixture {
	t.Helper()
	f := &ssoFixture{
		now: time.Unix(1700000000, 0), readable: map[string]bool{}, calls: map[string]int{},
		repos: map[string]ghRepo{
			"o/infra-core": {Visibility: "private", Topics: []string{}},
			"o/web":        {Visibility: "public", Topics: []string{"public-ci", "web"}},
			"o/secret":     {Visibility: "private", Topics: []string{}},
		},
	}
	f.idp = newIDPServer(t)
	f.gh = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		code := r.PostForm.Get("code")
		if !strings.HasPrefix(code, "gh-") || r.PostForm.Get("code_verifier") == "" {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-" + strings.TrimPrefix(code, "gh-")})
	}))
	t.Cleanup(f.gh.Close)
	var err error
	if f.policy, err = rbac.ParsePolicy(strings.NewReader(policyJSON)); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return f.now }
	f.auth = &auth.Auth{
		Keys: secrets.FixedRing(testKey), ClientID: "cid", ClientSecret: secrets.Fixed("csecret"), PublicURL: ssoPublicURL, WebBase: f.gh.URL,
		Secure: true, Now: now, StaticLinks: f.policy.Links,
		NewClient: func(token string) core.RepoReader { return ghClient{f: f, token: token} },
		IDP: &oidc.IDP{
			Issuer: f.idp.URL, ClientID: ssoClientID, ClientSecret: secrets.Fixed(ssoClientSecret), PublicURL: ssoPublicURL,
			GroupsClaim: "groups", Scopes: []string{"openid", "email", "profile"}, Now: now,
		},
	}
	f.store, err = store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	f.hub = newFakeHub()
	opt := Options{
		Mode: core.ModeServer, Auth: f.auth, Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: f.policy}, Policy: f.policy,
		Repos: []string{"o/*"}, SecureCookies: true, SCIMToken: secrets.Fixed(ssoScimToken),
	}
	if tweak != nil {
		tweak(f.auth, &opt)
	}
	f.srv = newTestServer(t, f.hub, f.store, opt)
	f.h = f.srv.Handler()
	return f
}

func (f *ssoFixture) allow(user string, repos ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range repos {
		f.readable["tok-"+user+"|"+r] = true
	}
}

func (f *ssoFixture) revoke(user, repo string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.readable, "tok-"+user+"|"+repo)
}

func (f *ssoFixture) repoCalls(user, repo string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls["tok-"+user+"/repos/"+repo]
}

func cookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	var out *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == httpx.CookieName(name, c.Secure) && c.MaxAge >= 0 && c.Value != "" {
			out = c
		}
	}
	return out
}

func (f *ssoFixture) idToken(sub string, groups []string, mutate func(map[string]any)) func(nonce string) map[string]any {
	return func(nonce string) map[string]any {
		c := map[string]any{
			"iss": f.idp.URL, "aud": ssoClientID, "sub": sub, "email": sub + "@corp.example", "email_verified": true,
			"groups": groups, "nonce": nonce, "exp": f.now.Add(time.Hour).Unix(), "iat": f.now.Add(-time.Minute).Unix(),
			"auth_time": f.now.Add(-time.Minute).Unix(), "department": "eng",
		}
		if mutate != nil {
			mutate(c)
		}
		return c
	}
}

type loginResult struct {
	code    int
	session *http.Cookie
	query   url.Values
}

func (f *ssoFixture) idpLogin(t *testing.T, planted *http.Cookie, claims func(nonce string) map[string]any) loginResult {
	t.Helper()
	rec := do(f.h, http.MethodGet, "/auth/login", nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("login: %d %s", rec.Code, rec.Body.String())
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(loc.String(), f.idp.URL+"/authorize?") {
		t.Fatalf("authorize url = %v", loc)
	}
	q := loc.Query()
	if q.Get("response_type") != "code" || q.Get("client_id") != ssoClientID || q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("nonce") == "" ||
		q.Get("redirect_uri") != ssoPublicURL+"/auth/callback" || !strings.Contains(q.Get("scope"), "openid") {
		t.Fatalf("authorize query = %v", q)
	}
	oauth := cookieNamed(rec, auth.OAuthCookie)
	if oauth == nil || !oauth.HttpOnly || oauth.Secure != f.auth.Secure {
		t.Fatalf("oauth cookie = %+v", oauth)
	}
	code := f.idp.register(q.Get("nonce"), q.Get("code_challenge"), claims(q.Get("nonce")))
	cb := do(f.h, http.MethodGet, "/auth/callback?code="+code+"&state="+url.QueryEscape(q.Get("state")), func(r *http.Request) {
		r.AddCookie(oauth)
		if planted != nil {
			r.AddCookie(planted)
		}
	})
	return loginResult{code: cb.Code, session: cookieNamed(cb, auth.SessionCookie), query: q}
}

func (f *ssoFixture) link(t *testing.T, pre *http.Cookie, ghUser string) (*http.Cookie, int) {
	t.Helper()
	rec := do(f.h, http.MethodGet, "/auth/link", func(r *http.Request) { r.AddCookie(pre) })
	if rec.Code != http.StatusFound {
		return nil, rec.Code
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	q := loc.Query()
	if !strings.HasPrefix(loc.String(), f.gh.URL+"/login/oauth/authorize?") || q.Get("code_challenge_method") != "S256" ||
		q.Get("redirect_uri") != ssoPublicURL+"/auth/link/callback" {
		t.Fatalf("github authorize url = %v", loc)
	}
	oauth := cookieNamed(rec, auth.OAuthCookie)
	cb := do(f.h, http.MethodGet, "/auth/link/callback?code=gh-"+ghUser+"&state="+url.QueryEscape(q.Get("state")), func(r *http.Request) {
		r.AddCookie(oauth)
		r.AddCookie(pre)
	})
	return cookieNamed(cb, auth.SessionCookie), cb.Code
}

func (f *ssoFixture) signIn(t *testing.T, sub string, groups []string, ghUser string) *http.Cookie {
	t.Helper()
	res := f.idpLogin(t, nil, f.idToken(sub, groups, nil))
	if res.code != http.StatusSeeOther || res.session == nil {
		t.Fatalf("idp login: %d", res.code)
	}
	c, code := f.link(t, res.session, ghUser)
	if code != http.StatusSeeOther || c == nil {
		t.Fatalf("link: %d", code)
	}
	return c
}

func (f *ssoFixture) get(target string, c *http.Cookie) *httptest.ResponseRecorder {
	return do(f.h, http.MethodGet, target, func(r *http.Request) {
		if c != nil {
			r.AddCookie(c)
		}
	})
}

func (f *ssoFixture) auditRows(t *testing.T, tenant string) []model.AuditEntry {
	t.Helper()
	rows, err := f.store.(store.Reader).AuditEntries(context.Background(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
