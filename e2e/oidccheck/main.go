// Command oidccheck requests a GitHub Actions OIDC token and validates it against the GitHub JWKS.
package main

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"time"
)

const (
	issuer  = "https://token.actions.githubusercontent.com"
	jwksURL = issuer + "/.well-known/jwks"
)

type expected struct {
	Issuer     string
	Audience   string
	Repository string
	RunID      string
	Now        time.Time
}

type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

var claimNames = []string{"iss", "aud", "exp", "repository", "run_id"}

func main() {
	audience := flag.String("audience", "versatile-actions", "audience to request and require")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	want := expected{
		Issuer:     issuer,
		Audience:   *audience,
		Repository: os.Getenv("GITHUB_REPOSITORY"),
		RunID:      os.Getenv("GITHUB_RUN_ID"),
		Now:        time.Now(),
	}
	if err := run(ctx, http.DefaultClient, os.Getenv, want, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "oidccheck:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, hc *http.Client, getenv func(string) string, want expected, out io.Writer) error {
	token, err := requestToken(ctx, hc, getenv, want.Audience)
	if err != nil {
		return err
	}
	keys, err := fetchKeys(ctx, hc, jwksURL)
	if err != nil {
		return err
	}
	results, err := verify(token, keys, want)
	for _, name := range claimNames {
		status := "pass"
		if results[name] != "" {
			status = "fail"
		}
		fmt.Fprintf(out, "claim %s: %s\n", name, status)
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "signature RS256: pass")
	return nil
}

func requestToken(ctx context.Context, hc *http.Client, getenv func(string) string, audience string) (string, error) {
	base, bearer := getenv("ACTIONS_ID_TOKEN_REQUEST_URL"), getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	if base == "" || bearer == "" {
		return "", errors.New("ACTIONS_ID_TOKEN_REQUEST_URL is not set (the job needs permissions: id-token: write)")
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", errors.New("invalid ACTIONS_ID_TOKEN_REQUEST_URL")
	}
	q := u.Query()
	q.Set("audience", audience)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := hc.Do(req)
	if err != nil {
		return "", errors.New("token request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token request returned HTTP %d", resp.StatusCode)
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || body.Value == "" {
		return "", errors.New("token response has no value")
	}
	return body.Value, nil
}

func fetchKeys(ctx context.Context, hc *http.Client, rawURL string) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("jwks fetch failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks fetch returned HTTP %d", resp.StatusCode)
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("jwks decode: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kty != "RSA" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return nil, errors.New("jwks holds no RSA key")
	}
	return keys, nil
}

func split3(token string) (parts [3]string, ok bool) {
	start, n := 0, 0
	for i := 0; i <= len(token); i++ {
		if i == len(token) || token[i] == '.' {
			if n > 2 {
				return parts, false
			}
			parts[n] = token[start:i]
			n++
			start = i + 1
		}
	}
	return parts, n == 3
}

func verify(token string, keys map[string]*rsa.PublicKey, want expected) (map[string]string, error) {
	failures := map[string]string{}
	parts, ok := split3(token)
	if !ok {
		return failures, errors.New("token is not a JWT")
	}
	var h header
	hb, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(hb, &h) != nil {
		return failures, errors.New("invalid JWT header")
	}
	if h.Alg != "RS256" {
		return failures, fmt.Errorf("unexpected alg %q", h.Alg)
	}
	key, ok := keys[h.Kid]
	if !ok {
		return failures, errors.New("signing key not in the JWKS")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return failures, errors.New("invalid JWT signature encoding")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig); err != nil {
		return failures, errors.New("signature RS256: fail")
	}
	pb, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return failures, errors.New("invalid JWT payload encoding")
	}
	var c map[string]any
	if err := json.Unmarshal(pb, &c); err != nil {
		return failures, errors.New("invalid JWT payload")
	}
	if s, _ := c["iss"].(string); s != want.Issuer {
		failures["iss"] = "mismatch"
	}
	if !hasAudience(c["aud"], want.Audience) {
		failures["aud"] = "mismatch"
	}
	if exp, _ := c["exp"].(float64); exp <= float64(want.Now.Unix()) {
		failures["exp"] = "expired"
	}
	if s, _ := c["repository"].(string); want.Repository == "" || s != want.Repository {
		failures["repository"] = "mismatch"
	}
	if s := stringOf(c["run_id"]); want.RunID == "" || s != want.RunID {
		failures["run_id"] = "mismatch"
	}
	if len(failures) > 0 {
		return failures, errors.New("claim validation failed")
	}
	return failures, nil
}

func hasAudience(v any, want string) bool {
	switch a := v.(type) {
	case string:
		return a == want
	case []any:
		for _, x := range a {
			if s, _ := x.(string); s == want {
				return true
			}
		}
	}
	return false
}

func stringOf(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return fmt.Sprintf("%.0f", x)
	}
	return ""
}
