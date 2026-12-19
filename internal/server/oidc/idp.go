package oidc

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
)

const (
	idpMaxAge       = 12 * time.Hour
	idpDiscoveryTTL = time.Hour
	// MaxGroups caps the groups kept from an ID token.
	MaxGroups       = 500
	maxClaimLen     = 256
	maxStringClaims = 64
)

var errIDToken = errors.New("invalid id token")

// IDP is a generic OpenID Connect provider (Okta, Keycloak, Entra ID, Google) used for sign-in.
type IDP struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	PublicURL    string
	GroupsClaim  string
	Scopes       []string
	CallbackPath string
	HTTP         *http.Client
	Now          func() time.Time

	mu      sync.Mutex
	disc    *idpDiscovery
	discAt  time.Time
	keys    map[string]crypto.PublicKey
	fetched time.Time
	tried   time.Time
}

type idpDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

// Identity is the verified result of an IDP sign-in.
type Identity = auth.Identity

func (p *IDP) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *IDP) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (p *IDP) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := p.client().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxJWKSBodyBytes)).Decode(v)
}

func sameScheme(issuer, endpoint string) bool {
	iu, err1 := url.Parse(issuer)
	eu, err2 := url.Parse(endpoint)
	return err1 == nil && err2 == nil && eu.Host != "" && eu.Scheme == iu.Scheme
}

func (p *IDP) discovery(ctx context.Context) (*idpDiscovery, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.disc != nil && p.now().Sub(p.discAt) < idpDiscoveryTTL {
		return p.disc, nil
	}
	var d idpDiscovery
	if err := p.getJSON(ctx, strings.TrimRight(p.Issuer, "/")+"/.well-known/openid-configuration", &d); err != nil {
		return nil, err
	}
	if d.Issuer != p.Issuer || !sameScheme(p.Issuer, d.AuthorizationEndpoint) ||
		!sameScheme(p.Issuer, d.TokenEndpoint) || !sameScheme(p.Issuer, d.JWKSURI) {
		return nil, errors.New("idp discovery document does not match the configured issuer")
	}
	p.disc, p.discAt = &d, p.now()
	return p.disc, nil
}

func (p *IDP) redirectURI() string {
	callback := p.CallbackPath
	if callback == "" {
		callback = "/auth/callback"
	}
	return strings.TrimRight(p.PublicURL, "/") + callback
}

// AuthorizeURL returns the IDP authorization URL for the code flow with PKCE S256, state and nonce.
func (p *IDP) AuthorizeURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	d, err := p.discovery(ctx)
	if err != nil {
		return "", err
	}
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", p.ClientID)
	q.Set("redirect_uri", p.redirectURI())
	q.Set("scope", strings.Join(p.Scopes, " "))
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", auth.PKCEChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	q.Set("max_age", fmt.Sprint(int(idpMaxAge.Seconds())))
	sep := "?"
	if strings.Contains(d.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	return d.AuthorizationEndpoint + sep + q.Encode(), nil
}

// Exchange trades the authorization code for an ID token and verifies it against nonce.
func (p *IDP) Exchange(ctx context.Context, code, verifier, nonce string) (Identity, error) {
	d, err := p.discovery(ctx)
	if err != nil {
		return Identity{}, err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", p.redirectURI())
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	form.Set("code_verifier", verifier)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Identity{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := p.client().Do(req)
	if err != nil {
		return Identity{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJWKSBodyBytes)).Decode(&out); err != nil {
		return Identity{}, err
	}
	if resp.StatusCode != http.StatusOK || out.Error != "" || out.IDToken == "" {
		return Identity{}, errors.New("token exchange refused")
	}
	return p.VerifyIDToken(ctx, out.IDToken, nonce)
}

// VerifyIDToken checks signature (RS256 or ES256), iss, aud, azp, exp, nbf, iat, nonce and auth_time.
func (p *IDP) VerifyIDToken(ctx context.Context, token, nonce string) (Identity, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, errIDToken
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &hdr); err != nil || (hdr.Alg != "RS256" && hdr.Alg != "ES256") || hdr.Kid == "" {
		return Identity{}, errIDToken
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil {
		return Identity{}, errIDToken
	}
	key, err := p.key(ctx, hdr.Kid)
	if err != nil {
		return Identity{}, errIDToken
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !verifySig(hdr.Alg, key, digest[:], sig) {
		return Identity{}, errIDToken
	}
	var raw map[string]json.RawMessage
	if err := decodeSegment(parts[1], &raw); err != nil {
		return Identity{}, errIDToken
	}
	return p.claims(raw, nonce)
}

func verifySig(alg string, key crypto.PublicKey, digest, sig []byte) bool {
	switch k := key.(type) {
	case *rsa.PublicKey:
		return alg == "RS256" && rsa.VerifyPKCS1v15(k, crypto.SHA256, digest, sig) == nil
	case *ecdsa.PublicKey:
		if alg != "ES256" || len(sig) != 64 {
			return false
		}
		der, err := asn1.Marshal(struct{ R, S *big.Int }{new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])})
		return err == nil && ecdsa.VerifyASN1(k, digest, der)
	}
	return false
}

func str(raw map[string]json.RawMessage, name string) string {
	var s string
	_ = json.Unmarshal(raw[name], &s)
	return s
}

func num(raw map[string]json.RawMessage, name string) float64 {
	var f float64
	_ = json.Unmarshal(raw[name], &f)
	return f
}

func (p *IDP) claims(raw map[string]json.RawMessage, nonce string) (Identity, error) {
	now := p.now()
	if str(raw, "iss") != p.Issuer || !audMatches(raw["aud"], p.ClientID) {
		return Identity{}, errIDToken
	}
	var auds []string
	if json.Unmarshal(raw["aud"], &auds) == nil && len(auds) > 1 && str(raw, "azp") != p.ClientID {
		return Identity{}, errIDToken
	}
	if a := str(raw, "azp"); a != "" && a != p.ClientID {
		return Identity{}, errIDToken
	}
	exp := num(raw, "exp")
	if exp == 0 || now.After(time.Unix(int64(exp), 0).Add(oidcSkew)) {
		return Identity{}, errIDToken
	}
	if n := num(raw, "nbf"); n != 0 && now.Add(oidcSkew).Before(time.Unix(int64(n), 0)) {
		return Identity{}, errIDToken
	}
	if i := num(raw, "iat"); i != 0 && now.Add(oidcSkew).Before(time.Unix(int64(i), 0)) {
		return Identity{}, errIDToken
	}
	got := str(raw, "nonce")
	if nonce == "" || !hmac.Equal([]byte(got), []byte(nonce)) {
		return Identity{}, errIDToken
	}
	sub := str(raw, "sub")
	if sub == "" || len(sub) > maxClaimLen {
		return Identity{}, errIDToken
	}
	at := num(raw, "auth_time")
	if at == 0 {
		return Identity{}, errIDToken
	}
	id := Identity{Subject: sub, Claims: map[string]string{}, AuthTime: time.Unix(int64(at), 0)}
	if now.Sub(id.AuthTime) > idpMaxAge+oidcSkew {
		return Identity{}, errIDToken
	}
	var verified bool
	if json.Unmarshal(raw["email_verified"], &verified) == nil && verified && len(str(raw, "email")) <= maxClaimLen {
		id.Email = strings.ToLower(str(raw, "email"))
	}
	id.Groups = p.groups(raw)
	for _, k := range slices.Sorted(maps.Keys(raw)) {
		var s string
		if len(id.Claims) < maxStringClaims && json.Unmarshal(raw[k], &s) == nil && len(s) <= maxClaimLen && k != "nonce" && k != "email" {
			id.Claims[k] = s
		}
	}
	return id, nil
}

func (p *IDP) groups(raw map[string]json.RawMessage) []string {
	name := p.GroupsClaim
	if name == "" {
		name = "groups"
	}
	var list []string
	if json.Unmarshal(raw[name], &list) != nil {
		var one string
		if json.Unmarshal(raw[name], &one) != nil || one == "" {
			return nil
		}
		list = []string{one}
	}
	out := make([]string, 0, len(list))
	for _, g := range list {
		if g != "" && len(g) <= maxClaimLen && len(out) < MaxGroups {
			out = append(out, g)
		}
	}
	return out
}

func (p *IDP) key(ctx context.Context, kid string) (crypto.PublicKey, error) {
	d, err := p.discovery(ctx)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	fresh := p.keys != nil && now.Sub(p.fetched) < jwksTTL
	if k, ok := p.keys[kid]; ok && fresh {
		return k, nil
	}
	if fresh && now.Sub(p.tried) < JWKSMinRefetch {
		return nil, errIDToken
	}
	p.tried = now
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Crv string `json:"crv"`
			N   string `json:"n"`
			E   string `json:"e"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"keys"`
	}
	if err := p.getJSON(ctx, d.JWKSURI, &doc); err != nil {
		return nil, err
	}
	keys := map[string]crypto.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kid == "" {
			continue
		}
		if pub := parseJWK(k.Kty, k.Crv, k.N, k.E, k.X, k.Y); pub != nil {
			keys[k.Kid] = pub
		}
	}
	p.keys, p.fetched = keys, now
	k, ok := keys[kid]
	if !ok {
		return nil, errIDToken
	}
	return k, nil
}

func parseJWK(kty, crv, n, e, x, y string) crypto.PublicKey {
	switch kty {
	case "RSA":
		nb, err1 := base64.RawURLEncoding.DecodeString(n)
		eb, err2 := base64.RawURLEncoding.DecodeString(e)
		if err1 != nil || err2 != nil || len(nb) == 0 || len(eb) == 0 || len(eb) > 4 {
			return nil
		}
		ev := int(new(big.Int).SetBytes(eb).Int64())
		if ev < 3 {
			return nil
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: ev}
	case "EC":
		xb, err1 := base64.RawURLEncoding.DecodeString(x)
		yb, err2 := base64.RawURLEncoding.DecodeString(y)
		if crv != "P-256" || err1 != nil || err2 != nil || len(xb) != 32 || len(yb) != 32 {
			return nil
		}
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, xb...), yb...))
		if err != nil {
			return nil
		}
		return pub
	}
	return nil
}
