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
	"slices"
	"sync"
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
	ring func() [][]byte

	mu   sync.Mutex
	from [][]byte
	keys []sealKey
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
	ring := append([][]byte{secret}, previous...)
	return NewRingSealer(func() [][]byte { return ring })
}

// NewRingSealer follows ring: its first secret seals and every one opens; a ring that cannot be used leaves the last good one in place.
func NewRingSealer(ring func() [][]byte) (*Sealer, error) {
	s := &Sealer{ring: ring}
	from := ring()
	keys, err := deriveAll(from)
	if err != nil {
		return nil, err
	}
	s.from, s.keys = from, keys
	return s, nil
}

func deriveAll(ring [][]byte) ([]sealKey, error) {
	if len(ring) == 0 {
		return nil, errors.New("state: no sealing secret")
	}
	out := make([]sealKey, 0, len(ring))
	for i, secret := range ring {
		k, err := deriveKey(secret)
		if err != nil && i > 0 {
			return nil, fmt.Errorf("previous key: %w", err)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, nil
}

func (s *Sealer) current() []sealKey {
	ring := s.ring()
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.EqualFunc(ring, s.from, bytes.Equal) {
		return s.keys
	}
	if keys, err := deriveAll(ring); err == nil {
		s.from, s.keys = ring, keys
	}
	return s.keys
}

func (s *Sealer) older() [][]byte {
	keys := s.current()
	var out [][]byte
	for _, k := range keys[1:] {
		if !bytes.Equal(k.id, keys[0].id) {
			out = append(out, k.id)
		}
	}
	return out
}

// Seal encrypts plain and binds it to aad, so a value copied to another row fails to open.
func (s *Sealer) Seal(plain string, aad string) []byte {
	key := s.current()[0]
	nonce := make([]byte, key.aead.NonceSize())
	_, _ = rand.Read(nonce)
	out := append([]byte{sealVersion}, key.id...)
	out = append(out, nonce...)
	return key.aead.Seal(out, nonce, []byte(plain), []byte(aad))
}

// Open decrypts a value sealed by Seal under the same aad.
func (s *Sealer) Open(blob []byte, aad string) (string, error) {
	if len(blob) < 1+keyIDLen || blob[0] != sealVersion {
		return "", errSealed
	}
	id, rest := blob[1:1+keyIDLen], blob[1+keyIDLen:]
	for _, k := range s.current() {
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
