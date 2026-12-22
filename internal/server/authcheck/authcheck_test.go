package authcheck

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

const (
	clientID     = "mitoshi"
	clientSecret = "test-value-of-the-client"
	publicURL    = "https://mitoshi.example.com"
)

type provider struct {
	*httptest.Server
	doc      map[string]any
	date     time.Time
	redirect string
	page     func(http.ResponseWriter, *http.Request) bool
}

func newProvider(t *testing.T) *provider {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	p := &provider{doc: map[string]any{}, redirect: publicURL + "/auth/callback/corp"}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		if !p.date.IsZero() {
			w.Header().Set("Date", p.date.UTC().Format(http.TimeFormat))
		}
		doc := map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token", "jwks_uri": p.URL + "/keys",
			"scopes_supported": []string{"openid", "email", "profile", "groups"}, "claims_supported": []string{"sub", "email", "auth_time", "groups", "acr", "amr"},
			"id_token_signing_alg_values_supported": []string{"ES256"}, "end_session_endpoint": p.URL + "/end", "backchannel_logout_supported": true,
			"acr_values_supported": []string{"gold", "silver"},
		}
		maps.Copy(doc, p.doc)
		_ = json.NewEncoder(w).Encode(doc)
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{
			{"kty": "EC", "crv": "P-256", "kid": "k1", "use": "sig", "x": b64(raw[1:33]), "y": b64(raw[33:])},
		}})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth()
		word, code := "invalid_grant", http.StatusBadRequest
		if id != clientID || secret != clientSecret {
			word, code = "invalid_client", http.StatusUnauthorized
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": word, "error_description": "\x1b[31mhostile\x1b[0m " + secret})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		if p.page != nil && p.page(w, r) {
			return
		}
		q := r.URL.Query()
		if q.Get("redirect_uri") != p.redirect || q.Get("prompt") != "none" {
			http.Error(w, "Invalid parameter: redirect_uri", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, p.redirect+"?error=login_required&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (p *provider) entry() auth.ProviderConfig {
	return auth.ProviderConfig{
		ID: "corp", Kind: "oidc", DisplayName: "Corp", Issuer: p.URL, ClientID: clientID, ClientSecretEnv: "CORP_SECRET",
		Scopes: []string{"openid", "email", "groups"}, GroupsClaim: "groups", Logout: auth.LogoutHere,
	}
}

func check(t *testing.T, e auth.ProviderConfig, env map[string]string, bindings []rbac.Binding) Result {
	t.Helper()
	cfg := srvconfig.Config{PublicURL: publicURL + "/", Auth: srvconfig.AuthConfig{Providers: []auth.ProviderConfig{e}}}
	out := Run(context.Background(), cfg, Options{Getenv: func(k string) string { return env[k] }, Bindings: bindings})
	if len(out) != 1 {
		t.Fatalf("results = %+v", out)
	}
	return out[0]
}

func (r Result) step(t *testing.T, name string) auth.CheckStep {
	t.Helper()
	for _, s := range r.Steps {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no step %q in %+v", name, r.Steps)
	return auth.CheckStep{}
}

var goodEnv = map[string]string{"CORP_SECRET": clientSecret}

func TestAHealthyProviderIsReady(t *testing.T) {
	t.Parallel()
	p := newProvider(t)
	r := check(t, p.entry(), goodEnv, []rbac.Binding{{Provider: "corp", Group: "eng", Role: "viewer"}, {Provider: "corp", Group: "ops", Role: "admin"}})
	if r.Failed() {
		t.Fatalf("steps = %+v", r.Steps)
	}
	for _, name := range []string{"secret", "discovery", "clock", "keys", "client", "redirect", "scopes", "claims", "sign-out", "roles"} {
		if s := r.step(t, name); s.Status != auth.CheckOK || s.Fix != "" {
			t.Errorf("%s = %+v", name, s)
		}
	}
	if got := r.step(t, "roles").Found; got != "bindings give admin, viewer" {
		t.Errorf("roles = %q", got)
	}
	want := map[string]string{"Redirect address": publicURL + "/auth/callback/corp", "Back-channel logout": publicURL + "/auth/backchannel-logout/corp"}
	for _, a := range r.Register {
		if want[a.Use] != a.URL {
			t.Errorf("register %q = %q", a.Use, a.URL)
		}
		delete(want, a.Use)
	}
	if len(want) != 0 {
		t.Errorf("not told to register %v", want)
	}
}

func TestEachMistakeNamesItsFix(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, step, status, found, fix string
		change                         func(*provider, *auth.ProviderConfig, map[string]string)
	}{
		{"no secret", "secret", auth.CheckFail, "CORP_SECRET is empty", "the variable CORP_SECRET", func(_ *provider, _ *auth.ProviderConfig, env map[string]string) { delete(env, "CORP_SECRET") }},
		{"space around the secret", "secret", auth.CheckWarn, "space", "Remove the space", func(_ *provider, _ *auth.ProviderConfig, env map[string]string) {
			env["CORP_SECRET"] = clientSecret + " "
		}},
		{"wrong secret", "client", auth.CheckFail, "401 invalid_client", "CORP_SECRET", func(_ *provider, _ *auth.ProviderConfig, env map[string]string) { env["CORP_SECRET"] = "x" }},
		{"another issuer", "discovery", auth.CheckFail, "https://other.example", "exactly", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.doc["issuer"] = "https://other.example"
		}},
		{"provider down", "discovery", auth.CheckFail, "", "/.well-known/openid-configuration", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) { p.Close() }},
		{"clock", "clock", auth.CheckFail, "the clocks are 5m", "time server", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.date = time.Now().Add(-5 * time.Minute)
		}},
		{"algorithm", "keys", auth.CheckFail, "neither RS256 nor ES256", "RS256 or ES256", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.doc["id_token_signing_alg_values_supported"] = []string{"HS256"}
		}},
		{"redirect not registered", "redirect", auth.CheckFail, "400", publicURL + "/auth/callback/corp", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.redirect = "https://elsewhere.example"
		}},
		{"redirect to a page that says error", "redirect", auth.CheckFail, "302", "Register exactly", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.page = func(w http.ResponseWriter, r *http.Request) bool {
				http.Redirect(w, r, "/signin/oauth/error?x=1", http.StatusFound)
				return true
			}
		}},
		{"a login page", "redirect", auth.CheckWarn, "page of its own", "sign in once", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.page = func(w http.ResponseWriter, _ *http.Request) bool { _, _ = w.Write([]byte("<form>")); return true }
		}},
		{"scope refused", "redirect", auth.CheckFail, "refuses the scopes", "Allow these scopes", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.page = func(w http.ResponseWriter, r *http.Request) bool {
				http.Redirect(w, r, p.redirect+"?error=invalid_scope", http.StatusFound)
				return true
			}
		}},
		{"scope not listed", "scopes", auth.CheckWarn, "groups", "Add the scope", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.doc["scopes_supported"] = []string{"openid", "email"}
		}},
		{"claims not listed", "claims", auth.CheckWarn, "auth_time, groups", "AUTH-PROVIDERS.md", func(p *provider, _ *auth.ProviderConfig, _ map[string]string) {
			p.doc["claims_supported"] = []string{"sub", "email"}
		}},
		{"level that nobody meets", "level", auth.CheckFail, "none of the values", "gold, silver", func(_ *provider, e *auth.ProviderConfig, _ map[string]string) { e.Require.ACR = []string{"platinum"} }},
		{"level without its claim", "level", auth.CheckWarn, "amr", "Nobody signs in", func(p *provider, e *auth.ProviderConfig, _ map[string]string) {
			e.Require.AMR = []string{"mfa"}
			p.doc["claims_supported"] = []string{"sub", "auth_time"}
		}},
		{"sign-out without an address", "sign-out", auth.CheckFail, "no address", "Set logout to mitoshi", func(p *provider, e *auth.ProviderConfig, _ map[string]string) {
			e.Logout = auth.LogoutProvider
			p.doc["end_session_endpoint"] = ""
		}},
		{"nobody has a role", "roles", auth.CheckWarn, "nobody", "Add a binding", func(*provider, *auth.ProviderConfig, map[string]string) {}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newProvider(t)
			e, env := p.entry(), maps.Clone(goodEnv)
			tc.change(p, &e, env)
			r := check(t, e, env, []rbac.Binding{})
			s := r.step(t, tc.step)
			if s.Status != tc.status || !strings.Contains(s.Found, tc.found) || !strings.Contains(s.Fix, tc.fix) {
				t.Fatalf("%s = %+v", tc.step, s)
			}
			if tc.step != "secret" && r.Failed() != (tc.status == auth.CheckFail) {
				t.Fatalf("failed = %v with %+v", r.Failed(), r.Steps)
			}
		})
	}
}

func TestACheckNeverShowsASecretNorTheTextOfTheProvider(t *testing.T) {
	t.Parallel()
	p := newProvider(t)
	p.page = func(w http.ResponseWriter, r *http.Request) bool {
		http.Redirect(w, r, p.redirect+"?error="+url.QueryEscape("\x1b]0;x\x07<b>"), http.StatusFound)
		return true
	}
	p.doc["issuer"] = "\x1b[2J" + strings.Repeat("a", 5000)
	for _, secret := range []string{clientSecret, "wrong-but-secret-value"} {
		for _, issuer := range []any{p.doc["issuer"], p.URL} {
			p.doc["issuer"] = issuer
			raw, err := json.Marshal(check(t, p.entry(), map[string]string{"CORP_SECRET": secret}, nil))
			if err != nil {
				t.Fatal(err)
			}
			if text := string(raw); strings.Contains(text, secret) || strings.Contains(text, `\u001b`) || strings.Contains(text, "hostile") || len(text) > 8<<10 {
				t.Fatalf("result = %s", text)
			}
		}
	}
}

func TestGitHubAloneIsChecked(t *testing.T) {
	t.Parallel()
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		word := "bad_verification_code"
		if r.PostForm.Get("client_secret") != clientSecret {
			word = "incorrect_client_credentials"
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"error": word})
	}))
	t.Cleanup(gh.Close)
	cfg := srvconfig.Config{PublicURL: publicURL, GitHub: srvconfig.GitHubConfig{APIURL: gh.URL, ClientID: clientID, ClientSecretEnv: "GH_SECRET"}}
	for secret, want := range map[string]string{clientSecret: auth.CheckOK, "wrong": auth.CheckFail} {
		out := Run(context.Background(), cfg, Options{Getenv: func(string) string { return secret }})
		if len(out) != 1 || out[0].ID != "github" || out[0].step(t, "client").Status != want {
			t.Errorf("%s: %+v", want, out)
		}
	}
}

func TestOneProviderCanBeAskedFor(t *testing.T) {
	t.Parallel()
	cfg := srvconfig.Config{PublicURL: publicURL, Auth: srvconfig.AuthConfig{Providers: []auth.ProviderConfig{{ID: "a", Kind: "oidc", Issuer: "http://127.0.0.1:1"}, {ID: "b", Kind: "oidc", Issuer: "http://127.0.0.1:1"}}}}
	if out := Run(context.Background(), cfg, Options{Getenv: func(string) string { return "" }, Only: "b"}); len(out) != 1 || out[0].ID != "b" {
		t.Fatalf("results = %+v", out)
	}
}
