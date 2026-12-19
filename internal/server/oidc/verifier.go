package oidc

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/intake"
)

const (
	oidcSkew       = 60 * time.Second
	jwksTTL        = time.Hour
	JWKSMinRefetch = 10 * time.Second
	// DefaultIssuer is the GitHub Actions OIDC issuer.
	DefaultIssuer = "https://token.actions.githubusercontent.com"
	// DefaultAudience is the audience the server expects in run tokens.
	DefaultAudience  = "mitoshi"
	maxJWKSBodyBytes = 1 << 20
)

var errToken = errors.New("invalid token")

// Claims are the GitHub Actions OIDC claims the server trusts after verification.
type Claims struct {
	Repository string
	runID      int64
	runAttempt int
}

// RunID is the workflow run the token was issued for.
func (c Claims) RunID() int64 { return c.runID }

// RunAttempt is the attempt of that run.
func (c Claims) RunAttempt() int { return c.runAttempt }

// OIDCVerifier validates GitHub Actions OIDC JWTs against the issuer JWKS.
type OIDCVerifier struct {
	Issuer   string
	Audience string
	HTTP     *http.Client
	Now      func() time.Time

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
	tried   time.Time
}

type rawClaims struct {
	Iss        string          `json:"iss"`
	Aud        json.RawMessage `json:"aud"`
	Exp        float64         `json:"exp"`
	Nbf        float64         `json:"nbf"`
	Iat        float64         `json:"iat"`
	Repository string          `json:"repository"`
	RunID      string          `json:"run_id"`
	RunAttempt string          `json:"run_attempt"`
}

func (v *OIDCVerifier) now() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}

func audMatches(raw json.RawMessage, want string) bool {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one == want
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for _, a := range many {
			if a == want {
				return true
			}
		}
	}
	return false
}

func decodeSegment(s string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Verify checks signature, issuer, audience and time claims and returns the run identity.
func (v *OIDCVerifier) Verify(ctx context.Context, token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, errToken
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &hdr); err != nil || hdr.Alg != "RS256" || hdr.Kid == "" {
		return Claims{}, errToken
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil {
		return Claims{}, errToken
	}
	key, err := v.key(ctx, hdr.Kid)
	if err != nil {
		return Claims{}, errToken
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig) != nil {
		return Claims{}, errToken
	}
	var c rawClaims
	if err := decodeSegment(parts[1], &c); err != nil {
		return Claims{}, errToken
	}
	now := v.now()
	if c.Iss != v.Issuer || !audMatches(c.Aud, v.Audience) {
		return Claims{}, errToken
	}
	if c.Exp == 0 || now.After(time.Unix(int64(c.Exp), 0).Add(oidcSkew)) {
		return Claims{}, errToken
	}
	if c.Nbf != 0 && now.Add(oidcSkew).Before(time.Unix(int64(c.Nbf), 0)) {
		return Claims{}, errToken
	}
	if c.Iat != 0 && now.Add(oidcSkew).Before(time.Unix(int64(c.Iat), 0)) {
		return Claims{}, errToken
	}
	id, err1 := strconv.ParseInt(c.RunID, 10, 64)
	attempt, err2 := strconv.Atoi(c.RunAttempt)
	if c.Repository == "" || err1 != nil || err2 != nil || id <= 0 || attempt <= 0 {
		return Claims{}, errToken
	}
	return Claims{Repository: c.Repository, runID: id, runAttempt: attempt}, nil
}

// VerifyRun verifies token and returns the run it was issued for, satisfying the intake run verifier.
func (v *OIDCVerifier) VerifyRun(ctx context.Context, token string) (intake.Run, error) {
	c, err := v.Verify(ctx, token)
	return intake.Run{Repository: c.Repository, ID: c.runID, Attempt: c.runAttempt}, err
}

func (v *OIDCVerifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now()
	fresh := v.keys != nil && now.Sub(v.fetched) < jwksTTL
	if k, ok := v.keys[kid]; ok && fresh {
		return k, nil
	}
	if fresh && now.Sub(v.tried) < JWKSMinRefetch {
		return nil, errToken
	}
	v.tried = now
	keys, err := v.fetchJWKS(ctx)
	if err != nil {
		return nil, err
	}
	v.keys, v.fetched = keys, now
	k, ok := keys[kid]
	if !ok {
		return nil, errToken
	}
	return k, nil
}

func (v *OIDCVerifier) fetchJWKS(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(v.Issuer, "/")+"/.well-known/jwks", nil)
	if err != nil {
		return nil, err
	}
	hc := v.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks status %d", resp.StatusCode)
	}
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJWKSBodyBytes)).Decode(&doc); err != nil {
		return nil, err
	}
	out := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		nb, err1 := base64.RawURLEncoding.DecodeString(k.N)
		eb, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(nb) == 0 || len(eb) == 0 || len(eb) > 4 {
			continue
		}
		e := int(new(big.Int).SetBytes(eb).Int64())
		if e < 3 {
			continue
		}
		out[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}
	}
	return out, nil
}
