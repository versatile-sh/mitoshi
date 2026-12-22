package server

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

func newIDPUnderTest(t *testing.T, groupsClaim string) (*oidc.IDP, *idpServer) {
	t.Helper()
	srv := newIDPServer(t)
	p := &oidc.IDP{
		Issuer: srv.URL, ClientID: ssoClientID, ClientSecret: secrets.Fixed(ssoClientSecret), PublicURL: ssoPublicURL,
		GroupsClaim: groupsClaim, Scopes: []string{"openid"}, Now: func() time.Time { return oidcNow },
	}
	return p, srv
}

func baseIDClaims(issuer string) map[string]any {
	return map[string]any{
		"iss": issuer, "aud": ssoClientID, "sub": "u-1", "nonce": "n-1", "email": "Ann@Corp.Example", "email_verified": true,
		"groups": []string{"platform", "devs"}, "exp": oidcNow.Add(time.Hour).Unix(), "iat": oidcNow.Add(-time.Minute).Unix(),
		"auth_time": oidcNow.Add(-time.Minute).Unix(), "department": "eng", "level": 7,
	}
}

func TestVerifyIDTokenAcceptsRS256AndES256(t *testing.T) {
	t.Parallel()
	p, srv := newIDPUnderTest(t, "groups")
	for _, alg := range []string{"rsa", "ec"} {
		id, err := p.VerifyIDToken(context.Background(), srv.sign(baseIDClaims(srv.URL), alg), "n-1")
		if err != nil {
			t.Fatalf("%s: %v", alg, err)
		}
		if id.Subject != "u-1" || id.Email != "ann@corp.example" || strings.Join(id.Groups, ",") != "platform,devs" ||
			id.Claims["department"] != "eng" {
			t.Fatalf("%s: identity = %+v", alg, id)
		}
		if _, leaked := id.Claims["email"]; leaked {
			t.Fatalf("%s: raw email exposed as a claim", alg)
		}
		if _, number := id.Claims["level"]; number {
			t.Fatalf("%s: non-string claim exposed", alg)
		}
	}
}

func TestVerifyIDTokenRejects(t *testing.T) {
	t.Parallel()
	p, srv := newIDPUnderTest(t, "groups")
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	good := baseIDClaims(srv.URL)
	valid := srv.sign(good, "rsa")
	parts := strings.Split(valid, ".")
	tests := []struct {
		name  string
		token string
	}{
		{"bad nonce", srv.sign(with(good, "nonce", "other"), "rsa")},
		{"wrong audience", srv.sign(with(good, "aud", "someone-else"), "rsa")},
		{"audience list without azp", srv.sign(with(good, "aud", []string{ssoClientID, "x"}), "rsa")},
		{"wrong issuer", srv.sign(with(good, "iss", "https://evil.example"), "rsa")},
		{"expired", srv.sign(with(good, "exp", oidcNow.Add(-time.Hour).Unix()), "ec")},
		{"no exp", srv.sign(with(good, "exp", nil), "rsa")},
		{"iat in the future", srv.sign(with(good, "iat", oidcNow.Add(time.Hour).Unix()), "rsa")},
		{"no subject", srv.sign(with(good, "sub", nil), "rsa")},
		{"tampered payload", parts[0] + "." + b64([]byte(`{"iss":"`+srv.URL+`","aud":"`+ssoClientID+`","sub":"admin","nonce":"n-1","exp":9999999999}`)) + "." + parts[2]},
		{"truncated", parts[0] + "." + parts[1]},
		{"garbage", "a.b.c"},
		{"none algorithm", b64([]byte(`{"alg":"none","kid":"rsa-1"}`)) + "." + parts[1] + "."},
		{"hs256 with public key as secret", b64([]byte(`{"alg":"HS256","kid":"rsa-1"}`)) + "." + parts[1] + "." + parts[2]},
		{"es256 header on rsa key", b64([]byte(`{"alg":"ES256","kid":"rsa-1"}`)) + "." + parts[1] + "." + parts[2]},
		{"unknown kid", mint(t, srv.rsaKey, "nope", good)},
		{"signed by another key", mint(t, otherKey, "rsa-1", good)},
	}
	for _, tc := range tests {
		if _, err := p.VerifyIDToken(context.Background(), tc.token, "n-1"); err == nil {
			t.Errorf("%s: accepted", tc.name)
		}
	}
	if _, err := p.VerifyIDToken(context.Background(), valid, ""); err == nil {
		t.Error("empty expected nonce accepted")
	}
}

func TestVerifyIDTokenRSAKeySubstitutionWithRS256Header(t *testing.T) {
	t.Parallel()
	p, srv := newIDPUnderTest(t, "groups")
	hdr := b64([]byte(`{"alg":"RS256","kid":"ec-1"}`))
	pl, _ := json.Marshal(baseIDClaims(srv.URL))
	signing := hdr + "." + b64(pl)
	sum := sha256.Sum256([]byte(signing))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, srv.rsaKey, crypto.SHA256, sum[:])
	if _, err := p.VerifyIDToken(context.Background(), signing+"."+b64(sig), "n-1"); err == nil {
		t.Fatal("RS256 header accepted against an EC key")
	}
}

func TestEmailOnlyTrustedWhenVerified(t *testing.T) {
	t.Parallel()
	p, srv := newIDPUnderTest(t, "groups")
	for name, c := range map[string]map[string]any{
		"false":   with(baseIDClaims(srv.URL), "email_verified", false),
		"missing": with(baseIDClaims(srv.URL), "email_verified", nil),
		"string":  with(baseIDClaims(srv.URL), "email_verified", "true"),
	} {
		id, err := p.VerifyIDToken(context.Background(), srv.sign(c, "rsa"), "n-1")
		if err != nil || id.Email != "" {
			t.Errorf("%s: email=%q err=%v", name, id.Email, err)
		}
	}
}

func TestGroupsClaimIsConfigurable(t *testing.T) {
	t.Parallel()
	p, srv := newIDPUnderTest(t, "roles")
	one := with(baseIDClaims(srv.URL), "roles", "solo")
	id, err := p.VerifyIDToken(context.Background(), srv.sign(one, "rsa"), "n-1")
	if err != nil || strings.Join(id.Groups, ",") != "solo" {
		t.Fatalf("string claim: %+v %v", id, err)
	}
	many := with(baseIDClaims(srv.URL), "roles", []string{"a", "", "b"})
	id, _ = p.VerifyIDToken(context.Background(), srv.sign(many, "rsa"), "n-1")
	if strings.Join(id.Groups, ",") != "a,b" {
		t.Fatalf("list claim: %+v", id.Groups)
	}
	id, _ = p.VerifyIDToken(context.Background(), srv.sign(baseIDClaims(srv.URL), "rsa"), "n-1")
	if len(id.Groups) != 0 {
		t.Fatalf("the default groups claim must be ignored when another is configured: %v", id.Groups)
	}
	huge := make([]string, oidc.MaxGroups+50)
	for i := range huge {
		huge[i] = "g"
	}
	id, _ = p.VerifyIDToken(context.Background(), srv.sign(with(baseIDClaims(srv.URL), "roles", huge), "rsa"), "n-1")
	if len(id.Groups) != oidc.MaxGroups {
		t.Fatalf("groups = %d, want capped at %d", len(id.Groups), oidc.MaxGroups)
	}
}

func TestDiscoveryMustMatchIssuerAndScheme(t *testing.T) {
	t.Parallel()
	var issuerInDoc, tokenEndpoint string
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer": issuerInDoc, "authorization_endpoint": ts.URL + "/a", "token_endpoint": tokenEndpoint, "jwks_uri": ts.URL + "/j",
		})
	}))
	t.Cleanup(ts.Close)
	p := &oidc.IDP{Issuer: ts.URL, ClientID: "c", PublicURL: ssoPublicURL, Scopes: []string{"openid"}}
	issuerInDoc, tokenEndpoint = "https://other.example", ts.URL+"/t"
	if _, err := p.AuthorizeURL(context.Background(), "s", "n", "v"); err == nil {
		t.Fatal("discovery with a different issuer accepted")
	}
	issuerInDoc, tokenEndpoint = ts.URL, "https://downgrade.example/t"
	if _, err := p.AuthorizeURL(context.Background(), "s", "n", "v"); err == nil {
		t.Fatal("discovery with a token endpoint on another scheme accepted")
	}
	issuerInDoc, tokenEndpoint = ts.URL, ts.URL+"/t"
	u, err := p.AuthorizeURL(context.Background(), "s", "n", "v")
	if err != nil || !strings.Contains(u, "code_challenge_method=S256") || !strings.Contains(u, "nonce=n") || !strings.Contains(u, "max_age=43200") {
		t.Fatalf("authorize url = %q err=%v", u, err)
	}
}

func TestExchangeRefusesBadCodeAndVerifier(t *testing.T) {
	t.Parallel()
	p, srv := newIDPUnderTest(t, "groups")
	code := srv.register("n-1", auth.PKCEChallenge("verifier-1"), baseIDClaims(srv.URL))
	if _, err := p.Exchange(context.Background(), code, "wrong-verifier", "n-1"); err == nil {
		t.Fatal("PKCE verifier mismatch accepted")
	}
	if _, err := p.Exchange(context.Background(), "unknown", "verifier-1", "n-1"); err == nil {
		t.Fatal("unknown code accepted")
	}
	code = srv.register("n-1", auth.PKCEChallenge("verifier-1"), baseIDClaims(srv.URL))
	if id, err := p.Exchange(context.Background(), code, "verifier-1", "n-1"); err != nil || id.Subject != "u-1" {
		t.Fatalf("exchange: %+v %v", id, err)
	}
	if _, err := p.Exchange(context.Background(), code, "verifier-1", "n-1"); err == nil {
		t.Fatal("authorization code replay accepted")
	}
}
