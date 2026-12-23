package github

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
)

func keyPEM(t *testing.T) []byte {
	t.Helper()
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(testKey(t))})
}

type appServer struct {
	*httptest.Server
	mints   atomic.Int32
	lookups atomic.Int32
	noLimit atomic.Bool
	mu      sync.Mutex
	clock   time.Time
}

func newAppServer(t *testing.T, installs map[string]int64, now time.Time) *appServer {
	t.Helper()
	s := &appServer{clock: now}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case s.noLimit.Load() && githubtest.WithoutLimit(w, r):
		case strings.HasSuffix(path, "/installation"):
			s.lookups.Add(1)
			parts := strings.Split(path, "/")
			id, ok := installs[parts[2]]
			if !ok || parts[1] == "users" && parts[2] == "org-only" {
				http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
				return
			}
			if parts[1] == "orgs" && parts[2] == "user-only" {
				http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
				return
			}
			_, _ = fmt.Fprintf(w, `{"id":%d}`, id)
		case strings.HasPrefix(path, "/app/installations/") && strings.HasSuffix(path, "/access_tokens"):
			n := s.mints.Add(1)
			id := strings.Split(path, "/")[3]
			s.mu.Lock()
			exp := s.clock.Add(time.Hour)
			s.mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"token":"ghs_%s_%d","expires_at":%q}`, id, n, exp.Format(time.RFC3339))
		case path == "/rate_limit":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"resources":{"core":{"limit":5000,"remaining":4321,"reset":1800000000}}}`)
		case strings.HasPrefix(path, "/repos/"):
			_, _ = fmt.Fprintf(w, `{"auth":%q}`, r.Header.Get("Authorization"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *appServer) advance(d time.Duration) {
	s.mu.Lock()
	s.clock = s.clock.Add(d)
	s.mu.Unlock()
}

func (s *appServer) now() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clock
}

func newTestOrgTokens(t *testing.T, s *appServer) *OrgTokens {
	t.Helper()
	o, err := NewOrgTokens(AppCredentials{AppID: 12, Slug: "mitoshi-x", PrivateKeyPEM: keyPEM(t)}, s.URL)
	if err != nil {
		t.Fatal(err)
	}
	o.now = s.now
	return o
}

func TestOrgTokensMintsPerOwnerAndCaches(t *testing.T) {
	t.Parallel()
	s := newAppServer(t, map[string]int64{"acme": 1, "globex": 2}, time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	o := newTestOrgTokens(t, s)
	ctx := context.Background()
	a, err := o.TokenFor(ctx, "Acme")
	if err != nil || !strings.HasPrefix(a, "ghs_1_") {
		t.Fatalf("acme token=%q err=%v", a, err)
	}
	g, err := o.TokenFor(ctx, "globex")
	if err != nil || !strings.HasPrefix(g, "ghs_2_") {
		t.Fatalf("globex token=%q err=%v", g, err)
	}
	if again, _ := o.TokenFor(ctx, "acme"); again != a || s.mints.Load() != 2 || s.lookups.Load() != 2 {
		t.Fatalf("cache miss: again=%q mints=%d lookups=%d", again, s.mints.Load(), s.lookups.Load())
	}
	s.advance(56 * time.Minute)
	if refreshed, _ := o.TokenFor(ctx, "acme"); refreshed == a || s.mints.Load() != 3 {
		t.Fatalf("token not refreshed 5 minutes before expiry: %q mints=%d", refreshed, s.mints.Load())
	}
}

func TestOrgTokensUserOwnerFallsBackToUsersEndpoint(t *testing.T) {
	t.Parallel()
	s := newAppServer(t, map[string]int64{"user-only": 9}, time.Now())
	o := newTestOrgTokens(t, s)
	tok, err := o.TokenFor(context.Background(), "user-only")
	if err != nil || !strings.HasPrefix(tok, "ghs_9_") {
		t.Fatalf("token=%q err=%v", tok, err)
	}
}

func TestOrgTokensNotInstalledFallsBackAndRetriesLater(t *testing.T) {
	t.Parallel()
	s := newAppServer(t, map[string]int64{}, time.Now())
	o := newTestOrgTokens(t, s)
	ctx := context.Background()
	for range 3 {
		if tok, err := o.TokenFor(ctx, "nobody"); tok != "" || err != nil {
			t.Fatalf("token=%q err=%v", tok, err)
		}
	}
	if s.lookups.Load() != 2 {
		t.Fatalf("lookups=%d, want one orgs and one users call while the miss is cached", s.lookups.Load())
	}
	s.advance(6 * time.Minute)
	_, _ = o.TokenFor(ctx, "nobody")
	if s.lookups.Load() != 4 {
		t.Fatalf("lookups=%d, want a retry after the negative cache expired", s.lookups.Load())
	}
}

func TestClientUsesInstallationTokenOnlyForInstalledOwners(t *testing.T) {
	t.Parallel()
	s := newAppServer(t, map[string]int64{"acme": 1}, time.Now())
	o := newTestOrgTokens(t, s)
	c := NewClient("gh-personal", s.URL)
	c.UseApp(o)
	var out struct {
		Auth string `json:"auth"`
	}
	if err := c.GetJSON(context.Background(), "/repos/acme/web/actions/runs", &out); err != nil || !strings.HasPrefix(out.Auth, "Bearer ghs_1_") {
		t.Fatalf("installed owner auth=%q err=%v", out.Auth, err)
	}
	if err := c.GetJSON(context.Background(), "/repos/other/web/actions/runs", &out); err != nil || out.Auth != "Bearer gh-personal" {
		t.Fatalf("fallback auth=%q err=%v", out.Auth, err)
	}
}

func TestOrgTokensQuota(t *testing.T) {
	t.Parallel()
	s := newAppServer(t, map[string]int64{"acme": 1}, time.Now())
	o := newTestOrgTokens(t, s)
	q, ok, err := o.QuotaFor(context.Background(), "acme")
	if err != nil || !ok || q.Remaining != 4321 || q.Limit != 5000 {
		t.Fatalf("quota=%+v ok=%v err=%v", q, ok, err)
	}
	if _, ok, _ := o.QuotaFor(context.Background(), "nobody"); ok {
		t.Fatal("quota reported for an owner without the app")
	}
}

func TestAnAppOnAGitHubThatCountsNoRequestsHasNoLimit(t *testing.T) {
	t.Parallel()
	s := newAppServer(t, map[string]int64{"acme": 1}, time.Now())
	s.noLimit.Store(true)
	if q, ok, err := newTestOrgTokens(t, s).QuotaFor(t.Context(), "acme"); err != nil || !ok || q != (Quota{}) {
		t.Fatalf("quota=%+v ok=%v err=%v", q, ok, err)
	}
}

func TestOrgTokensErrorsNeverCarryKeyOrJWT(t *testing.T) {
	t.Parallel()
	pemBytes := keyPEM(t)
	var seen atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Store(r.Header.Get("Authorization"))
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	}))
	defer srv.Close()
	o, err := NewOrgTokens(AppCredentials{AppID: 1, Slug: "x", PrivateKeyPEM: pemBytes}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = o.TokenFor(context.Background(), "acme")
	if err == nil {
		t.Fatal("want an error")
	}
	jwt := strings.TrimPrefix(seen.Load().(string), "Bearer ")
	body := strings.Split(string(pemBytes), "\n")[1]
	for _, secret := range []string{jwt, body} {
		if secret != "" && strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaks credential material: %v", err)
		}
	}
	if _, err := NewOrgTokens(AppCredentials{AppID: 1, PrivateKeyPEM: []byte("-----BEGIN RSA PRIVATE KEY-----\nQUJD\n-----END RSA PRIVATE KEY-----\n")}, ""); err == nil || strings.Contains(err.Error(), "QUJD") {
		t.Fatalf("bad key error: %v", err)
	}
}

func TestAppCredentialsStoreIsPrivateAndNeverStringifiesKey(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "state")
	pemBytes := keyPEM(t)
	if err := SaveAppCredentials(dir, AppCredentials{AppID: 5, Slug: "mitoshi-x", PrivateKeyPEM: pemBytes}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{appMetaFile, appKeyFile} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: mode=%v err=%v", name, info.Mode().Perm(), err)
		}
	}
	meta, _ := os.ReadFile(filepath.Join(dir, appMetaFile))
	if strings.Contains(string(meta), "PRIVATE KEY") || strings.Contains(string(meta), strings.Split(string(pemBytes), "\n")[1]) {
		t.Fatal("metadata file holds key material")
	}
	got, ok, err := LoadAppCredentials(dir)
	if err != nil || !ok || got.AppID != 5 || got.Slug != "mitoshi-x" || string(got.PrivateKeyPEM) != string(pemBytes) {
		t.Fatalf("load: %+v ok=%v err=%v", got, ok, err)
	}
	for _, shown := range []string{got.String(), fmt.Sprintf("%v", got), fmt.Sprintf("%+v", got)} {
		if strings.Contains(shown, "PRIVATE KEY") || strings.Contains(shown, strings.Split(string(pemBytes), "\n")[1]) {
			t.Fatalf("credential formatting leaks the key: %q", shown)
		}
	}
	if err := os.Chmod(filepath.Join(dir, appKeyFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadAppCredentials(dir); err == nil {
		t.Fatal("a world-readable key must be refused")
	}
}

func TestLoadAppCredentialsMissing(t *testing.T) {
	t.Parallel()
	if _, ok, err := LoadAppCredentials(t.TempDir()); ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}
