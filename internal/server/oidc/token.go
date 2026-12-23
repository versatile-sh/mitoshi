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
	"maps"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
)

const (
	idpMaxAge = 12 * time.Hour
	// MaxGroups caps the groups kept from an ID token.
	MaxGroups       = 500
	maxClaimLen     = 256
	maxStringClaims = 64
	maxTokenLen     = 64 << 10
	minRSABits      = 2048
	logoutEvent     = "http://schemas.openid.net/event/backchannel-logout"
)

type claimSet map[string]json.RawMessage

func (c claimSet) str(name string) string {
	var s string
	_ = json.Unmarshal(c[name], &s)
	return s
}

func (c claimSet) num(name string) float64 {
	var f float64
	_ = json.Unmarshal(c[name], &f)
	return f
}

func (c claimSet) list(name string) []string {
	var many []string
	if json.Unmarshal(c[name], &many) == nil {
		return many
	}
	if one := c.str(name); one != "" {
		return []string{one}
	}
	return nil
}

func (p *IDP) verify(ctx context.Context, token string) (claimSet, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(token) > maxTokenLen {
		return nil, refused(auth.ReasonToken, "the token is not a signed token")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &hdr); err != nil {
		return nil, refused(auth.ReasonToken, "the token has no header")
	}
	if hdr.Alg != "RS256" && hdr.Alg != "ES256" {
		return nil, refused(auth.ReasonToken, "the token is signed with %s; the client must use RS256 or ES256", auth.ErrorWord(hdr.Alg))
	}
	if hdr.Kid == "" {
		return nil, refused(auth.ReasonToken, "the token does not name its key")
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil {
		return nil, refused(auth.ReasonToken, "the signature is not readable")
	}
	key, err := p.key(ctx, hdr.Kid)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !verifySig(hdr.Alg, key, digest[:], sig) {
		return nil, refused(auth.ReasonToken, "the signature does not match the keys of the provider")
	}
	var raw claimSet
	if err := decodeSegment(parts[1], &raw); err != nil {
		return nil, refused(auth.ReasonToken, "the claims are not readable")
	}
	return raw, p.addressed(raw)
}

func (p *IDP) addressed(raw claimSet) error {
	if raw.str("iss") != p.Issuer {
		return refused(auth.ReasonIssuer, "the token comes from %q", auth.ErrorText(raw.str("iss")))
	}
	if !audMatches(raw["aud"], p.ClientID) {
		return refused(auth.ReasonToken, "the token is for another client")
	}
	azp := raw.str("azp")
	if (len(raw.list("aud")) > 1 || azp != "") && azp != p.ClientID {
		return refused(auth.ReasonToken, "the token was issued to another client")
	}
	now := p.now()
	exp := raw.num("exp")
	if exp == 0 || now.After(time.Unix(int64(exp), 0).Add(oidcSkew)) {
		return refused(auth.ReasonClock, "the token has expired; compare the clock of this server with the clock of the provider")
	}
	for _, name := range []string{"nbf", "iat"} {
		if at := raw.num(name); at != 0 && now.Add(oidcSkew).Before(time.Unix(int64(at), 0)) {
			return refused(auth.ReasonClock, "the token starts in the future; compare the clock of this server with the clock of the provider")
		}
	}
	return nil
}

// VerifyIDToken checks signature (RS256 or ES256), iss, aud, azp, exp, nbf, iat, nonce and auth_time.
func (p *IDP) VerifyIDToken(ctx context.Context, token, nonce string) (Identity, error) {
	raw, err := p.verify(ctx, token)
	if err != nil {
		return Identity{}, err
	}
	if nonce == "" || !hmac.Equal([]byte(raw.str("nonce")), []byte(nonce)) {
		return Identity{}, refused(auth.ReasonNonce, "the token does not belong to this sign-in")
	}
	sub := raw.str("sub")
	if sub == "" || len(sub) > maxClaimLen {
		return Identity{}, refused(auth.ReasonToken, "the token does not say who signed in")
	}
	at := raw.num("auth_time")
	if at == 0 {
		return Identity{}, refused(auth.ReasonNoAuthTime, "the ID token has no auth_time; turn the claim on at the provider")
	}
	id := Identity{
		Issuer: p.Issuer, Subject: sub, Claims: map[string]string{}, AuthTime: time.Unix(int64(at), 0), Token: token,
		ACR: clip(raw.str("acr")), AMR: capped(raw.list("amr"), maxStringClaims), SID: clip(raw.str("sid")),
	}
	if p.now().Sub(id.AuthTime) > idpMaxAge+oidcSkew {
		return Identity{}, refused(auth.ReasonTooOld, "the person signed in at the provider more than %s ago", idpMaxAge)
	}
	var verified bool
	if json.Unmarshal(raw["email_verified"], &verified) == nil && verified && len(raw.str("email")) <= maxClaimLen {
		id.Email = strings.ToLower(raw.str("email"))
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

// VerifyLogout checks a logout token of OpenID Connect Back-Channel Logout 1.0; an ID token never passes for one.
func (p *IDP) VerifyLogout(ctx context.Context, token string) (auth.LogoutNotice, error) {
	raw, err := p.verify(ctx, token)
	if err != nil {
		return auth.LogoutNotice{}, err
	}
	var events map[string]json.RawMessage
	var event map[string]json.RawMessage
	if json.Unmarshal(raw["events"], &events) != nil || json.Unmarshal(events[logoutEvent], &event) != nil || event == nil {
		return auth.LogoutNotice{}, refused(auth.ReasonToken, "the token is not a logout token")
	}
	if _, has := raw["nonce"]; has {
		return auth.LogoutNotice{}, refused(auth.ReasonToken, "a logout token never has a nonce")
	}
	out := auth.LogoutNotice{Subject: clip(raw.str("sub")), SID: clip(raw.str("sid"))}
	iat := raw.num("iat")
	if (out.Subject == "" && out.SID == "") || iat == 0 || raw.str("jti") == "" {
		return auth.LogoutNotice{}, refused(auth.ReasonToken, "a logout token needs iat, jti and a sub or a sid")
	}
	out.IssuedAt = time.Unix(int64(iat), 0)
	return out, nil
}

func clip(s string) string {
	if len(s) > maxClaimLen {
		return ""
	}
	return s
}

func capped(list []string, limit int) []string {
	out := make([]string, 0, min(len(list), limit))
	for _, v := range list {
		if v != "" && len(v) <= maxClaimLen && len(out) < limit {
			out = append(out, v)
		}
	}
	return out
}

func (p *IDP) groups(raw claimSet) []string {
	name := p.GroupsClaim
	if name == "" {
		name = "groups"
	}
	raw, name = nested(raw, name)
	if list := raw.list(name); list != nil {
		return capped(list, MaxGroups)
	}
	if p.GroupKeys {
		return capped(keysOf(raw[name]), MaxGroups)
	}
	return nil
}

func nested(raw claimSet, name string) (claimSet, string) {
	for {
		if _, ok := raw[name]; ok {
			return raw, name
		}
		head, rest, ok := strings.Cut(name, ".")
		var inner claimSet
		if !ok || json.Unmarshal(raw[head], &inner) != nil || inner == nil {
			return raw, name
		}
		raw, name = inner, rest
	}
}

func keysOf(raw json.RawMessage) []string {
	var one map[string]json.RawMessage
	if json.Unmarshal(raw, &one) == nil {
		return slices.Sorted(maps.Keys(one))
	}
	var many []map[string]json.RawMessage
	_ = json.Unmarshal(raw, &many)
	var out []string
	for _, m := range many {
		out = append(out, slices.Sorted(maps.Keys(m))...)
	}
	return out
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
	unknown := refused(auth.ReasonToken, "the provider does not publish the key that signed the token")
	if fresh && now.Sub(p.tried) < JWKSMinRefetch {
		return nil, unknown
	}
	p.tried = now
	keys, err := p.fetchKeys(ctx, d)
	if err != nil {
		return nil, err
	}
	p.keys, p.fetched = keys, now
	k, ok := keys[kid]
	if !ok {
		return nil, unknown
	}
	return k, nil
}

func (p *IDP) fetchKeys(ctx context.Context, d *idpDiscovery) (map[string]crypto.PublicKey, error) {
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Crv string `json:"crv"`
			N   string `json:"n"`
			E   string `json:"e"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"keys"`
	}
	if err := p.getJSON(ctx, d.JWKSURI, &doc); err != nil {
		return nil, refused(auth.ReasonUnreachable, "%v", err)
	}
	keys := map[string]crypto.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kid == "" || k.Use == "enc" {
			continue
		}
		if pub := parseJWK(k.Kty, k.Crv, k.N, k.E, k.X, k.Y); pub != nil {
			keys[k.Kid] = pub
		}
	}
	return keys, nil
}

func parseJWK(kty, crv, n, e, x, y string) crypto.PublicKey {
	switch kty {
	case "RSA":
		nb, err1 := base64.RawURLEncoding.DecodeString(n)
		eb, err2 := base64.RawURLEncoding.DecodeString(e)
		if err1 != nil || err2 != nil || len(eb) == 0 || len(eb) > 4 {
			return nil
		}
		mod, ev := new(big.Int).SetBytes(nb), int(new(big.Int).SetBytes(eb).Int64())
		if mod.BitLen() < minRSABits || ev < 3 {
			return nil
		}
		return &rsa.PublicKey{N: mod, E: ev}
	case "EC":
		xb, err1 := base64.RawURLEncoding.DecodeString(x)
		yb, err2 := base64.RawURLEncoding.DecodeString(y)
		if crv != "P-256" || err1 != nil || err2 != nil || len(xb) != 32 || len(yb) != 32 {
			return nil
		}
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), slices.Concat([]byte{4}, xb, yb))
		if err != nil {
			return nil
		}
		return pub
	}
	return nil
}
