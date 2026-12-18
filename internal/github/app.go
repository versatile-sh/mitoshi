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
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const tokenRefreshMargin = 5 * time.Minute

// AppTokens mints and caches installation tokens of a GitHub App.
type AppTokens struct {
	AppID          int64
	PrivateKeyPEM  []byte
	InstallationID int64
	APIURL         string

	mu      sync.Mutex
	token   string
	expires time.Time
	now     func() time.Time
	hc      *http.Client
}

func parseKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("github: app private key is not PEM")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("github: app private key is not PKCS1 or PKCS8")
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("github: app private key is not RSA")
	}
	return rk, nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func signJWT(key *rsa.PrivateKey, appID int64, now time.Time) (string, error) {
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"iat": now.Add(-60 * time.Second).Unix(),
		"exp": now.Add(9 * time.Minute).Unix(),
		"iss": strconv.FormatInt(appID, 10),
	})
	signing := b64(header) + "." + b64(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", errors.New("github: signing app JWT failed")
	}
	return signing + "." + b64(sig), nil
}

// Token returns a valid installation token, refreshing it before it expires.
func (a *AppTokens) Token(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now
	if a.now != nil {
		now = a.now
	}
	if a.token != "" && now().Before(a.expires.Add(-tokenRefreshMargin)) {
		return a.token, nil
	}
	key, err := parseKey(a.PrivateKeyPEM)
	if err != nil {
		return "", err
	}
	jwt, err := signJWT(key, a.AppID, now())
	if err != nil {
		return "", err
	}
	c := NewClient(jwt, a.APIURL)
	if a.hc != nil {
		c.hc = a.hc
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	err = c.Send(ctx, http.MethodPost, "/app/installations/"+strconv.FormatInt(a.InstallationID, 10)+"/access_tokens", nil, &out)
	if err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", errors.New("github: installation token missing in reply")
	}
	a.token, a.expires = out.Token, out.ExpiresAt
	return a.token, nil
}
