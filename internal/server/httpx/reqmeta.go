package httpx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
)

// ReqMeta holds the request ID and client IP of one request.
type ReqMeta struct {
	ID string
	IP string
}

// ReqMetaKey is the context key of the ReqMeta value.
type ReqMetaKey struct{}

// ViaKey is the context key of the label that names how a request arrived.
type ViaKey struct{}

// MetaSuffix renders the request metadata and via label stored in ctx as a detail suffix.
func MetaSuffix(ctx context.Context) string {
	out := ""
	if m, ok := ctx.Value(ReqMetaKey{}).(ReqMeta); ok {
		out = "req=" + m.ID + " ip=" + m.IP
	}
	if via, ok := ctx.Value(ViaKey{}).(string); ok {
		out = JoinDetail(out, via)
	}
	return out
}

// JoinDetail joins detail and suffix with a space, using whichever side is not empty.
func JoinDetail(detail, suffix string) string {
	switch {
	case suffix == "":
		return detail
	case detail == "":
		return suffix
	}
	return detail + " " + suffix
}

// DigestOf returns the first 8 bytes of the SHA-256 of v's JSON as hex, or unavailable when v cannot be marshalled.
func DigestOf(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "unavailable"
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// Fingerprint returns the first 6 bytes of the SHA-256 of secret as hex, or none when secret is empty.
func Fingerprint(secret string) string {
	if secret == "" {
		return "none"
	}
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:6])
}

// CookieSlotKey is the context key of the CookieSlot value.
type CookieSlotKey struct{}

// CookieSlot holds one cookie that is written to the response when its headers are first sent.
type CookieSlot struct {
	mu sync.Mutex
	c  *http.Cookie
}

// Set stores v as the cookie to send with the response, replacing any earlier one.
func (c *CookieSlot) Set(v *http.Cookie) {
	c.mu.Lock()
	c.c = v
	c.mu.Unlock()
}

func (c *CookieSlot) take() *http.Cookie {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.c
	c.c = nil
	return v
}

type slotWriter struct {
	http.ResponseWriter
	slot *CookieSlot
	done bool
}

func (w *slotWriter) flush() {
	if w.done {
		return
	}
	w.done = true
	if c := w.slot.take(); c != nil {
		http.SetCookie(w.ResponseWriter, c)
	}
}

func (w *slotWriter) WriteHeader(code int) {
	w.flush()
	w.ResponseWriter.WriteHeader(code)
}

func (w *slotWriter) Write(p []byte) (int, error) {
	w.flush()
	return w.ResponseWriter.Write(p)
}

func (w *slotWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// WithCookieSlot puts a CookieSlot in the request context and writes its cookie before the response headers go out.
func WithCookieSlot(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slot := &CookieSlot{}
		sw := &slotWriter{ResponseWriter: w, slot: slot}
		next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), CookieSlotKey{}, slot)))
		sw.flush()
	})
}
