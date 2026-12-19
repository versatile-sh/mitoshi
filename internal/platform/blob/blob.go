// Package blob is the port to object storage: content-addressed keys, ranged reads, prefix listing and optional presigned downloads.
package blob

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"iter"
	"strings"
	"time"
)

var (
	// ErrNotFound reports a key that holds no object.
	ErrNotFound = errors.New("blob: not found")
	// ErrUnsupported reports an operation the backend cannot do, such as presigning on the file adapter.
	ErrUnsupported = errors.New("blob: unsupported")
	// ErrInvalidKey reports a key that is empty, too long, absolute, or holds a traversal or a forbidden character.
	ErrInvalidKey = errors.New("blob: invalid key")
	// ErrRange reports a byte range that starts at or beyond the end of the object.
	ErrRange = errors.New("blob: range not satisfiable")
)

const (
	maxKeyLen    = 1024
	keyRoot      = "t"
	maxKindLen   = 32
	maxTenantLen = 100
)

// RootPrefix is the key prefix that holds every tenant's objects.
const RootPrefix = keyRoot + "/"

// Info describes one stored object.
type Info struct {
	Key     string
	Size    int64
	ModTime time.Time
}

// Range selects Len bytes from offset Off; the zero value is the whole object and a zero Len reads to the end.
type Range struct {
	Off int64
	Len int64
}

// PutOptions describe the object being written.
type PutOptions struct {
	ContentType string
}

// PresignOptions fix the response headers of a presigned download; the server, never the caller, sets them.
type PresignOptions struct {
	ContentType string
	Filename    string
}

// Store keeps immutable objects under validated keys; every method refuses an invalid key with ErrInvalidKey.
type Store interface {
	Put(ctx context.Context, key string, r io.Reader, opt PutOptions) (Info, error)
	Get(ctx context.Context, key string, rg Range) (io.ReadCloser, Info, error)
	Head(ctx context.Context, key string) (Info, error)
	Delete(ctx context.Context, key string) error
	List(ctx context.Context, prefix string) iter.Seq2[Info, error]
	Presign(ctx context.Context, key string, ttl time.Duration, opt PresignOptions) (string, error)
}

// ValidKey accepts keys of slash-separated segments of letters, digits and . _ - = and refuses empty segments, "." and "..".
func ValidKey(key string) error {
	if key == "" || len(key) > maxKeyLen {
		return ErrInvalidKey
	}
	for seg := range strings.SplitSeq(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return ErrInvalidKey
		}
		for _, c := range seg {
			switch {
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-', c == '=':
			default:
				return ErrInvalidKey
			}
		}
	}
	return nil
}

// ValidPrefix accepts "" and any key, optionally with a trailing slash.
func ValidPrefix(prefix string) error {
	if prefix == "" {
		return nil
	}
	return ValidKey(strings.TrimSuffix(prefix, "/"))
}

func validTenant(s string) bool {
	if s == "" || len(s) > maxTenantLen || s == "." || s == ".." {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
		default:
			return false
		}
	}
	return true
}

func validKind(s string) bool {
	if s == "" || len(s) > maxKindLen {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// KeyFor returns the content-addressed key t/<tenant>/<kind>/<sha256 hex>; content is never shared across tenants.
func KeyFor(tenant, kind string, sum [32]byte) (string, error) {
	if !validTenant(tenant) || !validKind(kind) {
		return "", fmt.Errorf("%w: tenant or kind", ErrInvalidKey)
	}
	return keyRoot + "/" + tenant + "/" + kind + "/" + hex.EncodeToString(sum[:]), nil
}

// TenantOf returns the tenant a key of the form t/<tenant>/... belongs to.
func TenantOf(key string) (string, bool) {
	parts := strings.SplitN(key, "/", 3)
	if len(parts) < 3 || parts[0] != keyRoot || !validTenant(parts[1]) {
		return "", false
	}
	return parts[1], true
}

// ClampRange resolves rg against an object of size and returns the offset and length to read.
func ClampRange(rg Range, size int64) (off, n int64, err error) {
	if rg.Off < 0 || rg.Len < 0 {
		return 0, 0, ErrRange
	}
	if rg.Off == 0 && rg.Len == 0 {
		return 0, size, nil
	}
	if rg.Off >= size {
		return 0, 0, ErrRange
	}
	n = size - rg.Off
	if rg.Len > 0 && rg.Len < n {
		n = rg.Len
	}
	return rg.Off, n, nil
}
