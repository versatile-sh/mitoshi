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
	"log/slog"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/outbound"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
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
	Log      *slog.Logger

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time
	tried   time.Time
	away    bool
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
		return Claims{}, err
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
	if k := v.held(kid, now); k != nil {
		return k, nil
	}
	if now.Sub(v.tried) >= JWKSMinRefetch {
		v.tried = now
		v.refresh(context.WithoutCancel(ctx), now)
	}
	if k := v.held(kid, now); k != nil {
		return k, nil
	}
	if v.away {
		return nil, intake.ErrKeys
	}
	return nil, errToken
}

func (v *OIDCVerifier) held(kid string, now time.Time) *rsa.PublicKey {
	if now.Sub(v.fetched) >= jwksTTL {
		return nil
	}
	return v.keys[kid]
}

func (v *OIDCVerifier) refresh(ctx context.Context, now time.Time) {
	keys, err := v.fetchJWKS(ctx)
	if err == nil {
		v.keys, v.fetched, v.away = keys, now, false
		return
	}
	if !v.away && v.Log != nil {
		v.Log.Warn("cannot read the keys that GitHub signs the tokens of jobs with, so no job can send anything until it works", "url", v.keysURL(), "err", err)
	}
	v.away = true
}

func (v *OIDCVerifier) keysURL() string {
	return strings.TrimRight(v.Issuer, "/") + "/.well-known/jwks"
}

// CheckKeys asks the issuer for its keys, and says what to fix when no token of a job could be checked with them.
func (v *OIDCVerifier) CheckKeys(ctx context.Context) auth.CheckStep {
	keys, err := v.fetchJWKS(ctx)
	switch {
	case err != nil:
		return auth.CheckStep{Name: "keys", Status: auth.CheckFail, Found: auth.ErrorText(err.Error()), Fix: "Check the DNS, the proxy and the certificate authorities of this machine: it must open " + v.keysURL() + "."}
	case len(keys) == 0:
		return auth.CheckStep{Name: "keys", Status: auth.CheckFail, Found: "it publishes no key that Mitoshi accepts", Fix: "Write in oidc.issuer who signs the tokens of the jobs on your GitHub, or leave it out."}
	}
	return auth.CheckStep{Name: "keys", Status: auth.CheckOK, Found: fmt.Sprintf("it publishes %d %s", len(keys), plural(len(keys), "key", "keys"))}
}

func (v *OIDCVerifier) fetchJWKS(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.keysURL(), nil)
	if err != nil {
		return nil, err
	}
	hc := v.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second, CheckRedirect: outbound.NoRedirect}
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
		if err1 != nil || err2 != nil || len(eb) > 4 {
			continue
		}
		n, e := new(big.Int).SetBytes(nb), int(new(big.Int).SetBytes(eb).Int64())
		if n.BitLen() < minRSABits || e < 3 {
			continue
		}
		out[k.Kid] = &rsa.PublicKey{N: n, E: e}
	}
	return out, nil
}
