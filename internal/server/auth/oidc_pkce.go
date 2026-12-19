package auth

import (
	"crypto/sha256"
	"encoding/base64"
)

// PKCEChallenge is the S256 code challenge of a PKCE verifier.
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
