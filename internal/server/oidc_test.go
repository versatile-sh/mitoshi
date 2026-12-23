package server

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
)

var (
	keyOnce sync.Once
	keyA    *rsa.PrivateKey
	keyB    *rsa.PrivateKey
)

func testKeys(t *testing.T) (*rsa.PrivateKey, *rsa.PrivateKey) {
	t.Helper()
	keyOnce.Do(func() {
		var err error
		if keyA, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			panic(err)
		}
		if keyB, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			panic(err)
		}
	})
	return keyA, keyB
}

func jwk(kid string, k *rsa.PublicKey) map[string]string {
	return map[string]string{
		"kty": "RSA", "kid": kid, "alg": "RS256", "use": "sig",
		"n": base64.RawURLEncoding.EncodeToString(k.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
	}
}

type jwksServer struct {
	*httptest.Server
	keys  atomic.Pointer[[]map[string]string]
	fetch atomic.Int32
	away  atomic.Bool
}

func newJWKS(t *testing.T, initial ...map[string]string) *jwksServer {
	t.Helper()
	js := &jwksServer{}
	js.keys.Store(&initial)
	js.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/jwks" {
			http.NotFound(w, r)
			return
		}
		js.fetch.Add(1)
		if js.away.Load() {
			http.Error(w, "away", http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": *js.keys.Load()})
	}))
	t.Cleanup(js.Close)
	return js
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func mint(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid, "typ": "JWT"})
	pl, _ := json.Marshal(claims)
	signing := b64(hdr) + "." + b64(pl)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + b64(sig)
}

var oidcNow = time.Unix(1700000000, 0)

func goodClaims(issuer string) map[string]any {
	return map[string]any{
		"iss": issuer, "aud": "mitoshi",
		"exp": oidcNow.Add(5 * time.Minute).Unix(), "nbf": oidcNow.Add(-time.Minute).Unix(), "iat": oidcNow.Add(-time.Minute).Unix(),
		"repository": "o/r", "run_id": "42", "run_attempt": "2",
	}
}

func with(m map[string]any, k string, v any) map[string]any {
	out := map[string]any{}
	for kk, vv := range m {
		out[kk] = vv
	}
	if v == nil {
		delete(out, k)
	} else {
		out[k] = v
	}
	return out
}

func TestOIDCVerify(t *testing.T) {
	t.Parallel()
	a, b := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	v := &oidc.OIDCVerifier{Issuer: js.URL, Audience: "mitoshi", Now: func() time.Time { return oidcNow }}
	base := goodClaims(js.URL)
	tests := []struct {
		name  string
		token string
		ok    bool
	}{
		{"valid", mint(t, a, "kid-a", base), true},
		{"audience list", mint(t, a, "kid-a", with(base, "aud", []string{"x", "mitoshi"})), true},
		{"wrong audience", mint(t, a, "kid-a", with(base, "aud", "other")), false},
		{"wrong issuer", mint(t, a, "kid-a", with(base, "iss", "https://evil.example")), false},
		{"expired beyond skew", mint(t, a, "kid-a", with(base, "exp", oidcNow.Add(-2*time.Minute).Unix())), false},
		{"expired within skew", mint(t, a, "kid-a", with(base, "exp", oidcNow.Add(-30*time.Second).Unix())), true},
		{"not yet valid", mint(t, a, "kid-a", with(base, "nbf", oidcNow.Add(5*time.Minute).Unix())), false},
		{"issued in future", mint(t, a, "kid-a", with(base, "iat", oidcNow.Add(5*time.Minute).Unix())), false},
		{"missing exp", mint(t, a, "kid-a", with(base, "exp", nil)), false},
		{"missing run id", mint(t, a, "kid-a", with(base, "run_id", nil)), false},
		{"signed by other key", mint(t, b, "kid-a", base), false},
		{"unknown kid", mint(t, a, "kid-x", base), false},
		{"garbage", "not.a.jwt", false},
		{"empty", "", false},
	}
	for _, tc := range tests {
		c, err := v.Verify(context.Background(), tc.token)
		if (err == nil) != tc.ok {
			t.Errorf("%s: err=%v, want ok=%v", tc.name, err, tc.ok)
		}
		if tc.ok && (c.Repository != "o/r" || c.RunID() != 42 || c.RunAttempt() != 2) {
			t.Errorf("%s: claims = %+v", tc.name, c)
		}
	}
}

func TestOIDCRejectsNonRS256(t *testing.T) {
	t.Parallel()
	a, _ := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	v := &oidc.OIDCVerifier{Issuer: js.URL, Audience: "mitoshi", Now: func() time.Time { return oidcNow }}
	for _, alg := range []string{"none", "HS256"} {
		hdr, _ := json.Marshal(map[string]string{"alg": alg, "kid": "kid-a"})
		pl, _ := json.Marshal(goodClaims(js.URL))
		if _, err := v.Verify(context.Background(), b64(hdr)+"."+b64(pl)+"."+b64([]byte("x"))); err == nil {
			t.Errorf("alg %s accepted", alg)
		}
	}
}

func TestOIDCJWKSCacheAndRotation(t *testing.T) {
	t.Parallel()
	a, b := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	now := oidcNow
	v := &oidc.OIDCVerifier{Issuer: js.URL, Audience: "mitoshi", Now: func() time.Time { return now }}
	ctx := context.Background()
	tokA := mint(t, a, "kid-a", goodClaims(js.URL))
	for range 3 {
		if _, err := v.Verify(ctx, tokA); err != nil {
			t.Fatal(err)
		}
	}
	if js.fetch.Load() != 1 {
		t.Fatalf("fetches = %d, want 1 (cached)", js.fetch.Load())
	}

	tokB := mint(t, b, "kid-b", goodClaims(js.URL))
	if _, err := v.Verify(ctx, tokB); err == nil {
		t.Fatal("unknown kid accepted before rotation")
	}
	rotated := []map[string]string{jwk("kid-a", &a.PublicKey), jwk("kid-b", &b.PublicKey)}
	js.keys.Store(&rotated)
	if _, err := v.Verify(ctx, tokB); err == nil {
		t.Fatal("refetch ran inside the minimum interval")
	}
	now = now.Add(oidc.JWKSMinRefetch + time.Second)
	claims := goodClaims(js.URL)
	claims["exp"] = now.Add(time.Minute).Unix()
	claims["nbf"] = now.Add(-time.Minute).Unix()
	claims["iat"] = now.Add(-time.Minute).Unix()
	if _, err := v.Verify(ctx, mint(t, b, "kid-b", claims)); err != nil {
		t.Fatalf("rotated key rejected: %v", err)
	}
}

func TestKeysThatCannotBeReadRefuseNoJobForGood(t *testing.T) {
	t.Parallel()
	a, _ := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	js.away.Store(true)
	var logs bytes.Buffer
	now := oidcNow
	v := &oidc.OIDCVerifier{Issuer: js.URL, Audience: "mitoshi", Now: func() time.Time { return now }, Log: slog.New(slog.NewTextHandler(&logs, nil))}
	hub := newFakeHub()
	s := newTestServer(t, hub, &fakeStore{}, Options{Mode: core.ModeServer, OIDC: v, Repos: []string{"o/*"}})
	good, bad := mint(t, a, "kid-a", goodClaims(js.URL)), mint(t, a, "kid-x", goodClaims(js.URL))
	ask := func(what, token string, code int, asked int32) {
		t.Helper()
		rec := postIngest(s.Handler(), "/api/ingest", token, ndjson(`{"job_id":9}`))
		if rec.Code != code || js.fetch.Load() != asked {
			t.Errorf("%s: %d %s after %d requests to the issuer, want %d after %d", what, rec.Code, rec.Body, js.fetch.Load(), code, asked)
		}
		if again := rec.Header().Get("Retry-After"); (again != "") != (code == http.StatusServiceUnavailable) {
			t.Errorf("%s: Retry-After %q", what, again)
		}
	}
	ask("the first job", good, 503, 1)
	ask("the next one", good, 503, 1)
	js.away.Store(false)
	ask("the issuer is back, a moment later", good, 503, 1)
	now = now.Add(oidc.JWKSMinRefetch)
	ask("ten seconds later", good, 202, 2)
	ask("an unknown key", bad, 401, 2)
	js.away.Store(true)
	now = now.Add(oidc.JWKSMinRefetch)
	ask("an unknown key while the issuer is away", bad, 503, 3)
	ask("a known key while the issuer is away", good, 202, 3)
	if got := logs.String(); strings.Count(got, "\n") != 2 || strings.Count(got, js.URL+"/.well-known/jwks") != 2 || !strings.Contains(got, "status 502") {
		t.Errorf("the log:\n%s", got)
	}
}

func TestACallerWhoHangsUpKeepsNobodyOut(t *testing.T) {
	t.Parallel()
	a, _ := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	v := &oidc.OIDCVerifier{Issuer: js.URL, Audience: "mitoshi", Now: func() time.Time { return oidcNow }}
	gone, hangUp := context.WithCancel(t.Context())
	hangUp()
	good := mint(t, a, "kid-a", goodClaims(js.URL))
	_, _ = v.Verify(gone, good)
	if _, err := v.Verify(t.Context(), good); err != nil || js.fetch.Load() != 1 {
		t.Errorf("the next caller: %v after %d requests", err, js.fetch.Load())
	}
}

func TestAWeakKeySignsNoTokenOfAJob(t *testing.T) {
	t.Parallel()
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	js := newJWKS(t, jwk("weak", &weak.PublicKey))
	v := &oidc.OIDCVerifier{Issuer: js.URL, Audience: "mitoshi", Now: func() time.Time { return oidcNow }}
	if _, err := v.Verify(t.Context(), mint(t, weak, "weak", goodClaims(js.URL))); err == nil || errors.Is(err, intake.ErrKeys) {
		t.Errorf("a token signed with 1024 bits: %v", err)
	}
	if step := v.CheckKeys(t.Context()); step.Status != auth.CheckFail || step.Found != "it publishes no key that Mitoshi accepts" {
		t.Errorf("the check says %+v", step)
	}
}

func TestTheKeysOfJobsNeverComeFromARedirect(t *testing.T) {
	t.Parallel()
	a, _ := testKeys(t)
	there := newJWKS(t, jwk("kid-a", &a.PublicKey))
	here := httptest.NewServer(http.RedirectHandler(there.URL+"/.well-known/jwks", http.StatusFound))
	t.Cleanup(here.Close)
	v := &oidc.OIDCVerifier{Issuer: here.URL, Audience: "mitoshi", Now: func() time.Time { return oidcNow }}
	if _, err := v.Verify(t.Context(), mint(t, a, "kid-a", goodClaims(here.URL))); !errors.Is(err, intake.ErrKeys) || there.fetch.Load() != 0 {
		t.Errorf("%v after %d requests to another address", err, there.fetch.Load())
	}
}

func ndjson(lines ...string) *bytes.Reader {
	return bytes.NewReader([]byte(strings.Join(lines, "\n") + "\n"))
}

func ingestServer(t *testing.T, js *jwksServer, repos ...string) (*Server, *fakeHub, *fakeStore) {
	t.Helper()
	hub := newFakeHub()
	st := &fakeStore{}
	v := &oidc.OIDCVerifier{Issuer: js.URL, Audience: "mitoshi", Now: func() time.Time { return oidcNow }}
	s := newTestServer(t, hub, st, Options{Mode: core.ModeServer, OIDC: v, Repos: repos})
	return s, hub, st
}

func postIngest(h http.Handler, target, token string, body *bytes.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, body)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.RemoteAddr = "198.51.100.1:5555"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestIngestOIDC(t *testing.T) {
	t.Parallel()
	a, _ := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	s, hub, st := ingestServer(t, js, "o/*")
	h := s.Handler()
	base := goodClaims(js.URL)
	good := mint(t, a, "kid-a", base)
	sample := `{"job_id":9,"seq":1,"cpu_pct":50}`

	tests := []struct {
		name  string
		token string
		query string
		body  []string
		code  int
	}{
		{"valid", good, "", []string{sample, sample}, 202},
		{"no token", "", "", []string{sample}, 401},
		{"wrong audience", mint(t, a, "kid-a", with(base, "aud", "other")), "", []string{sample}, 401},
		{"wrong issuer", mint(t, a, "kid-a", with(base, "iss", "https://evil.example")), "", []string{sample}, 401},
		{"expired", mint(t, a, "kid-a", with(base, "exp", oidcNow.Add(-time.Hour).Unix())), "", []string{sample}, 401},
		{"repo outside allowlist", mint(t, a, "kid-a", with(base, "repository", "evil/r")), "", []string{sample}, 403},
		{"query repo differs from claim", good, "?repo=o/other", []string{sample}, 403},
		{"body run id differs", good, "", []string{`{"job_id":9,"run_id":43}`}, 403},
		{"body repo differs", good, "", []string{`{"job_id":9,"repo":"o/x"}`}, 403},
		{"body attempt differs", good, "", []string{`{"job_id":9,"run_attempt":1}`}, 403},
		{"invalid json", good, "", []string{"{nope"}, 400},
		{"empty body", good, "", nil, 400},
	}
	for _, tc := range tests {
		rec := postIngest(h, "/api/ingest"+tc.query, tc.token, ndjson(tc.body...))
		if rec.Code != tc.code {
			t.Errorf("%s: %d (%s), want %d", tc.name, rec.Code, rec.Body.String(), tc.code)
		}
	}
	if len(hub.ingested) != 1 {
		t.Fatalf("hub ingests = %d, want only the valid one", len(hub.ingested))
	}
	ref := hub.ingested[0].ref
	if ref.Repo != "o/r" || ref.ID != 42 || ref.Attempt != 2 || len(hub.ingested[0].samples) != 2 {
		t.Fatalf("ingest ref = %+v", ref)
	}
	if len(st.samples[9]) != 2 {
		t.Fatalf("stored = %d", len(st.samples[9]))
	}
}

func TestIngestLimits(t *testing.T) {
	t.Parallel()
	a, _ := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	s, _, _ := ingestServer(t, js, "o/r")
	tok := mint(t, a, "kid-a", goodClaims(js.URL))

	lines := make([]string, intake.MaxIngestSamples+1)
	for i := range lines {
		lines[i] = `{"job_id":1}`
	}
	if rec := postIngest(s.Handler(), "/api/ingest", tok, ndjson(lines...)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("too many samples: %d", rec.Code)
	}
	big := fmt.Sprintf(`{"job_id":1,"cpu_model":"%s"}`, strings.Repeat("x", intake.MaxIngestBody))
	if rec := postIngest(s.Handler(), "/api/ingest", tok, ndjson(big)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body: %d", rec.Code)
	}
}

func TestIngestLocalToken(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	s := newTestServer(t, hub, nil, Options{IngestToken: "local-tok"})
	h := s.Handler()
	q := "?repo=o/r&run_id=5&run_attempt=1"
	sample := `{"job_id":3,"seq":1}`
	tests := []struct {
		name, target, token string
		code                int
	}{
		{"valid", "/api/ingest" + q, "local-tok", 202},
		{"wrong token", "/api/ingest" + q, "nope", 401},
		{"no token", "/api/ingest" + q, "", 401},
		{"missing run", "/api/ingest?repo=o/r", "local-tok", 400},
		{"repo not served", "/api/ingest?repo=x/y&run_id=5&run_attempt=1", "local-tok", 403},
	}
	for _, tc := range tests {
		if rec := postIngest(h, tc.target, tc.token, ndjson(sample)); rec.Code != tc.code {
			t.Errorf("%s: %d, want %d", tc.name, rec.Code, tc.code)
		}
	}
	if len(hub.ingested) != 1 || hub.ingested[0].ref.ID != 5 {
		t.Fatalf("ingested = %+v", hub.ingested)
	}
}

func TestIngestRateLimitPerIP(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	s := newTestServer(t, hub, nil, Options{IngestToken: "t"})
	h := s.Handler()
	codes := map[int]int{}
	for range 25 {
		rec := postIngest(h, "/api/ingest?repo=o/r&run_id=5&run_attempt=1", "t", ndjson(`{"job_id":3}`))
		codes[rec.Code]++
	}
	if codes[202] != 20 || codes[429] != 5 {
		t.Fatalf("codes = %v, want burst of 20 then 429", codes)
	}
	other := httptest.NewRequest(http.MethodPost, "/api/ingest?repo=o/r&run_id=5&run_attempt=1", ndjson(`{"job_id":3}`))
	other.Header.Set("Authorization", "Bearer t")
	other.RemoteAddr = "198.51.100.99:1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, other)
	if rec.Code != 202 {
		t.Fatalf("other ip limited: %d", rec.Code)
	}
}
