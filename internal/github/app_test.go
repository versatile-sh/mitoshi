package github

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestAppTokensMintAndCache(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pems := map[string][]byte{
		"pkcs1": pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}),
		"pkcs8": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}),
	}
	for name, pemBytes := range pems {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
			var mu sync.Mutex
			clock := now
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != "/app/installations/77/access_tokens" {
					http.NotFound(w, r)
					return
				}
				if err := checkJWT(r.Header.Get("Authorization"), &key.PublicKey, now); err != nil {
					http.Error(w, err.Error(), http.StatusUnauthorized)
					return
				}
				mu.Lock()
				exp := clock.Add(time.Hour)
				mu.Unlock()
				_, _ = fmt.Fprintf(w, `{"token":"ghs_%d","expires_at":%q}`, calls.Load(), exp.Format(time.RFC3339))
			}))
			defer srv.Close()
			a := &AppTokens{AppID: 12, PrivateKeyPEM: pemBytes, InstallationID: 77, APIURL: srv.URL}
			a.now = func() time.Time {
				mu.Lock()
				defer mu.Unlock()
				return clock
			}
			ctx := context.Background()
			t1, err := a.Token(ctx)
			if err != nil || t1 != "ghs_1" {
				t.Fatalf("t1=%q err=%v", t1, err)
			}
			mu.Lock()
			clock = now.Add(54 * time.Minute)
			mu.Unlock()
			if t2, _ := a.Token(ctx); t2 != "ghs_1" || calls.Load() != 1 {
				t.Fatalf("expected cached token, got %q calls=%d", t2, calls.Load())
			}
		})
	}
}

func TestAppTokensRefreshAndConcurrency(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	var mu sync.Mutex
	clock := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		mu.Lock()
		exp := clock.Add(time.Hour)
		mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"token":"ghs_%d","expires_at":%q}`, n, exp.Format(time.RFC3339))
	}))
	defer srv.Close()
	a := &AppTokens{AppID: 1, PrivateKeyPEM: pemBytes, InstallationID: 2, APIURL: srv.URL}
	a.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return clock
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.Token(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
	mu.Lock()
	clock = clock.Add(56 * time.Minute)
	mu.Unlock()
	tok, err := a.Token(context.Background())
	if err != nil || tok != "ghs_2" {
		t.Fatalf("tok=%q err=%v", tok, err)
	}
}

func TestAppTokensBadKey(t *testing.T) {
	t.Parallel()
	a := &AppTokens{AppID: 1, PrivateKeyPEM: []byte("nope"), InstallationID: 2}
	if _, err := a.Token(context.Background()); err == nil {
		t.Fatal("want error")
	}
}

func checkJWT(header string, pub *rsa.PublicKey, now time.Time) error {
	tok, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return fmt.Errorf("no bearer")
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return fmt.Errorf("not a JWT")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		return err
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return err
	}
	var c struct {
		Iat int64  `json:"iat"`
		Exp int64  `json:"exp"`
		Iss string `json:"iss"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	if c.Iat != now.Add(-60*time.Second).Unix() || c.Exp != now.Add(9*time.Minute).Unix() || c.Iss != "12" {
		return fmt.Errorf("bad claims %+v", c)
	}
	return nil
}
