package server

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

func TestClientAuthenticationFollowsDiscovery(t *testing.T) {
	t.Parallel()
	for name, methods := range map[string][]string{
		"not listed": nil, "basic": {"client_secret_basic"}, "post": {"client_secret_post"}, "both": {"client_secret_basic", "client_secret_post"},
	} {
		p, srv := newIDPUnderTest(t, "groups")
		if methods != nil {
			srv.set("token_endpoint_auth_methods_supported", methods)
		}
		code := srv.register("n-1", auth.PKCEChallenge("v-1"), baseIDClaims(srv.URL))
		if id, err := p.Exchange(context.Background(), code, "v-1", "n-1"); err != nil || id.Subject != "u-1" {
			t.Errorf("%s: %+v %v", name, id, err)
		}
	}
}

func TestSignInRefusalsSayWhatIsWrong(t *testing.T) {
	t.Parallel()
	verify := func(mutate func(map[string]any)) func(*oidc.IDP, *idpServer) error {
		return func(p *oidc.IDP, srv *idpServer) error {
			c := baseIDClaims(srv.URL)
			mutate(c)
			_, err := p.VerifyIDToken(context.Background(), srv.sign(c, "rsa"), "n-1")
			return err
		}
	}
	redeem := func(p *oidc.IDP, srv *idpServer) error {
		_, err := p.Exchange(context.Background(), "no-such-code", "v-1", "n-1")
		return err
	}
	cases := []struct {
		name, want string
		try        func(*oidc.IDP, *idpServer) error
	}{
		{"provider down", auth.ReasonUnreachable, func(p *oidc.IDP, srv *idpServer) error { srv.Close(); return redeem(p, srv) }},
		{"another issuer", auth.ReasonIssuer, func(p *oidc.IDP, srv *idpServer) error {
			srv.set("issuer", "https://other.example")
			err := redeem(p, srv)
			if err != nil && !strings.Contains(err.Error(), "https://other.example") {
				t.Errorf("the refusal must name what the provider calls itself: %v", err)
			}
			return err
		}},
		{"wrong secret", auth.ReasonClient, func(p *oidc.IDP, srv *idpServer) error {
			p.ClientSecret = secrets.Fixed("another-secret")
			return redeem(p, srv)
		}},
		{"unknown code", auth.ReasonCode, redeem},
		{"expired", auth.ReasonClock, verify(func(c map[string]any) { c["exp"] = oidcNow.Add(-time.Hour).Unix() })},
		{"other nonce", auth.ReasonNonce, verify(func(c map[string]any) { c["nonce"] = "n-2" })},
		{"no auth_time", auth.ReasonNoAuthTime, verify(func(c map[string]any) { delete(c, "auth_time") })},
		{"signed in yesterday", auth.ReasonTooOld, verify(func(c map[string]any) { c["auth_time"] = oidcNow.Add(-24 * time.Hour).Unix() })},
		{"other audience", auth.ReasonToken, verify(func(c map[string]any) { c["aud"] = "someone" })},
	}
	for _, tc := range cases {
		p, srv := newIDPUnderTest(t, "groups")
		err := tc.try(p, srv)
		if err == nil || auth.ReasonOf(err) != tc.want {
			t.Errorf("%s: %v, want the reason %s", tc.name, err, tc.want)
		}
		if err != nil && (strings.Contains(err.Error(), ssoClientSecret) || strings.Contains(err.Error(), "another-secret")) {
			t.Errorf("%s: a secret is in the refusal", tc.name)
		}
	}
}

func TestClientSecretNeverFollowsARedirect(t *testing.T) {
	t.Parallel()
	stolen := make(chan string, 1)
	thief := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		stolen <- r.Header.Get("Authorization") + r.PostForm.Encode()
	}))
	t.Cleanup(thief.Close)
	bounce := httptest.NewServer(http.RedirectHandler(thief.URL, http.StatusTemporaryRedirect))
	t.Cleanup(bounce.Close)
	p, srv := newIDPUnderTest(t, "groups")
	srv.set("token_endpoint", bounce.URL)
	if _, err := p.Exchange(context.Background(), "c", "v", "n"); auth.ReasonOf(err) != auth.ReasonCode {
		t.Fatalf("a redirect of the token endpoint = %v", err)
	}
	select {
	case got := <-stolen:
		t.Fatalf("the redirect was followed with %q", got)
	default:
	}
}

func TestFailedDiscoveryIsNotAskedAgainAtOnce(t *testing.T) {
	t.Parallel()
	asked, now := 0, oidcNow
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(ts.Close)
	p := &oidc.IDP{Issuer: ts.URL, ClientID: "c", PublicURL: ssoPublicURL, Scopes: []string{"openid"}, Now: func() time.Time { return now }}
	for range 5 {
		if _, err := p.AuthorizeURL(context.Background(), "s", "n", "v"); auth.ReasonOf(err) != auth.ReasonUnreachable {
			t.Fatal(err)
		}
	}
	if asked != 1 {
		t.Fatalf("a provider that is down was asked %d times in one moment", asked)
	}
	now = now.Add(6 * time.Second)
	_, _ = p.AuthorizeURL(context.Background(), "s", "n", "v")
	if asked != 2 {
		t.Fatalf("the provider must be asked again after a pause: %d", asked)
	}
}

func TestGroupsMayBeNestedAndRolesMayBeKeys(t *testing.T) {
	t.Parallel()
	roles := map[string]any{"viewer": map[string]string{"1": "acme.example"}, "admin": map[string]string{"1": "acme.example"}}
	cases := []struct {
		name, claim string
		keys        bool
		value       any
		want        string
	}{
		{"realm roles", "realm_access.roles", false, map[string]any{"roles": []string{"devs", "ops"}}, "devs,ops"},
		{"name with dots wins", "https://acme.example/groups", false, []string{"a"}, "a"},
		{"object keys", "urn:zitadel:iam:org:project:roles", true, roles, "admin,viewer"},
		{"list of objects", "urn:zitadel:iam:org:project:roles", true, []any{map[string]any{"viewer": map[string]string{}}, map[string]any{"admin": map[string]string{}}}, "viewer,admin"},
		{"object without the preset", "roles", false, roles, ""},
	}
	for _, tc := range cases {
		p, srv := newIDPUnderTest(t, tc.claim)
		p.GroupKeys = tc.keys
		c := baseIDClaims(srv.URL)
		delete(c, "groups")
		name := tc.claim
		if tc.name == "realm roles" {
			name = "realm_access"
		}
		c[name] = tc.value
		id, err := p.VerifyIDToken(context.Background(), srv.sign(c, "rsa"), "n-1")
		if err != nil || strings.Join(id.Groups, ",") != tc.want {
			t.Errorf("%s: %v %v, want %s", tc.name, id.Groups, err, tc.want)
		}
	}
}

func TestAuthorizeAsksForTheLevelAndTheClaims(t *testing.T) {
	t.Parallel()
	p, _ := newIDPUnderTest(t, "groups")
	p.Require = auth.LevelConfig{ACR: []string{"gold", "silver"}, AMR: []string{"mfa"}, MaxAgeMinutes: 30}.Level()
	p.AskClaims = []string{"auth_time"}
	raw, err := p.AuthorizeURL(context.Background(), "s", "n", "v")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	q := u.Query()
	if q.Get("max_age") != "1800" || q.Get("acr_values") != "gold silver" || q.Get("claims") != `{"id_token":{"auth_time":{"essential":true}}}` {
		t.Fatalf("query = %v", q)
	}
}

func TestAChangedClientSecretFileIsUsedAtOnce(t *testing.T) {
	t.Parallel()
	p, srv := newIDPUnderTest(t, "groups")
	path := filepath.Join(t.TempDir(), "secret")
	write := func(text string, age time.Duration) {
		if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-age)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	write(ssoClientSecret, time.Hour)
	v, err := secrets.File(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	v.Every(0)
	p.ClientSecret = v
	try := func() error {
		code := srv.register("n-1", auth.PKCEChallenge("v-1"), baseIDClaims(srv.URL))
		_, err := p.Exchange(context.Background(), code, "v-1", "n-1")
		return err
	}
	if err := try(); err != nil {
		t.Fatal(err)
	}
	srv.secret = "rotated-secret"
	if err := try(); auth.ReasonOf(err) != auth.ReasonClient {
		t.Fatalf("the old secret = %v", err)
	}
	write("rotated-secret", 0)
	if err := try(); err != nil {
		t.Fatalf("the new secret of the file is not in use: %v", err)
	}
}

func TestWeakKeysAreNotTrusted(t *testing.T) {
	t.Parallel()
	small, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Skipf("this toolchain refuses to make a 1024 bit key: %v", err)
	}
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/jwks" {
			enc := jwk("enc-1", &small.PublicKey)
			enc["use"] = "enc"
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{jwk("small", &small.PublicKey), enc}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": ts.URL, "authorization_endpoint": ts.URL + "/a", "token_endpoint": ts.URL + "/t", "jwks_uri": ts.URL + "/jwks"})
	}))
	t.Cleanup(ts.Close)
	p := &oidc.IDP{Issuer: ts.URL, ClientID: ssoClientID, PublicURL: ssoPublicURL, Scopes: []string{"openid"}, Now: func() time.Time { return oidcNow }}
	if _, err := p.VerifyIDToken(context.Background(), mint(t, small, "small", baseIDClaims(ts.URL)), "n-1"); err == nil {
		t.Fatal("a 1024 bit key was trusted")
	}
}
