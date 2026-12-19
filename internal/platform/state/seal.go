package state

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

const (
	sealVersion = 1
	keyIDLen    = 4
	sealInfo    = "mitoshi/state/aead/v1"
)

var errSealed = errors.New("state: sealed value cannot be opened")

type sealKey struct {
	id   []byte
	aead cipher.AEAD
}

// Sealer encrypts secrets at rest with AES-256-GCM; each key is derived with HKDF from a secret and named by a short id so a rotated secret can still open older rows.
type Sealer struct {
	current sealKey
	keys    []sealKey
}

func deriveKey(secret []byte) (sealKey, error) {
	if len(secret) < 16 {
		return sealKey{}, errors.New("state: the sealing secret must be at least 16 bytes")
	}
	raw, err := hkdf.Key(sha256.New, secret, nil, sealInfo, 32)
	if err != nil {
		return sealKey{}, err
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return sealKey{}, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return sealKey{}, err
	}
	id := sha256.Sum256(append([]byte("kid:"), raw...))
	return sealKey{id: id[:keyIDLen], aead: aead}, nil
}

// NewSealer seals with secret and opens with secret or any of previous.
func NewSealer(secret []byte, previous ...[]byte) (*Sealer, error) {
	cur, err := deriveKey(secret)
	if err != nil {
		return nil, err
	}
	s := &Sealer{current: cur, keys: []sealKey{cur}}
	for _, p := range previous {
		k, err := deriveKey(p)
		if err != nil {
			return nil, fmt.Errorf("previous key: %w", err)
		}
		s.keys = append(s.keys, k)
	}
	return s, nil
}

// Seal encrypts plain and binds it to aad, so a value copied to another row fails to open.
func (s *Sealer) Seal(plain string, aad string) []byte {
	nonce := make([]byte, s.current.aead.NonceSize())
	_, _ = rand.Read(nonce)
	out := append([]byte{sealVersion}, s.current.id...)
	out = append(out, nonce...)
	return s.current.aead.Seal(out, nonce, []byte(plain), []byte(aad))
}

// Open decrypts a value sealed by Seal under the same aad.
func (s *Sealer) Open(blob []byte, aad string) (string, error) {
	if len(blob) < 1+keyIDLen || blob[0] != sealVersion {
		return "", errSealed
	}
	id, rest := blob[1:1+keyIDLen], blob[1+keyIDLen:]
	for _, k := range s.keys {
		if !bytes.Equal(k.id, id) {
			continue
		}
		n := k.aead.NonceSize()
		if len(rest) < n {
			return "", errSealed
		}
		plain, err := k.aead.Open(nil, rest[:n], rest[n:], []byte(aad))
		if err != nil {
			return "", errSealed
		}
		return string(plain), nil
	}
	return "", errSealed
}
