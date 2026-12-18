package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func sign(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	hb, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid})
	cb, _ := json.Marshal(claims)
	signing := enc(hb) + "." + enc(cb)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + enc(sig)
}

func TestVerify(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	want := expected{Issuer: issuer, Audience: "versatile-actions", Repository: "versatile-sh/versatile-actions", RunID: "42", Now: now}
	good := func() map[string]any {
		return map[string]any{
			"iss": issuer, "aud": "versatile-actions", "exp": float64(now.Add(time.Hour).Unix()),
			"repository": "versatile-sh/versatile-actions", "run_id": "42",
		}
	}
	mutate := func(k string, v any) map[string]any {
		c := good()
		c[k] = v
		return c
	}
	keys := map[string]*rsa.PublicKey{"k1": &key.PublicKey}
	tests := []struct {
		name    string
		token   string
		wantErr bool
		failed  string
	}{
		{"valid", sign(t, key, "k1", good()), false, ""},
		{"audience as array", sign(t, key, "k1", mutate("aud", []any{"x", "versatile-actions"})), false, ""},
		{"wrong audience", sign(t, key, "k1", mutate("aud", "other")), true, "aud"},
		{"wrong issuer", sign(t, key, "k1", mutate("iss", "https://evil.example")), true, "iss"},
		{"expired", sign(t, key, "k1", mutate("exp", float64(now.Add(-time.Minute).Unix()))), true, "exp"},
		{"wrong repository", sign(t, key, "k1", mutate("repository", "a/b")), true, "repository"},
		{"wrong run id", sign(t, key, "k1", mutate("run_id", "7")), true, "run_id"},
		{"unknown key", sign(t, key, "k2", good()), true, ""},
		{"bad signature", sign(t, other, "k1", good()), true, ""},
		{"not a jwt", "abc", true, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			failures, err := verify(tc.token, keys, want)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.failed != "" && failures[tc.failed] == "" {
				t.Fatalf("claim %s not reported, got %v", tc.failed, failures)
			}
		})
	}
}
