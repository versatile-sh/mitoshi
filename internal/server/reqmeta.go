package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

type reqMeta struct {
	id string
	ip string
}

type reqMetaKey struct{}

type viaKey struct{}

func (s *Server) withRequestMeta(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := reqMeta{id: w.Header().Get(requestIDHeader), ip: s.clientIP(r)}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), reqMetaKey{}, m)))
	})
}

func metaSuffix(ctx context.Context) string {
	out := ""
	if m, ok := ctx.Value(reqMetaKey{}).(reqMeta); ok {
		out = "req=" + m.id + " ip=" + m.ip
	}
	if via, ok := ctx.Value(viaKey{}).(string); ok {
		out = joinDetail(out, via)
	}
	return out
}

func joinDetail(detail, suffix string) string {
	switch {
	case suffix == "":
		return detail
	case detail == "":
		return suffix
	}
	return detail + " " + suffix
}

func digestOf(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "unavailable"
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

func fingerprint(secret string) string {
	if secret == "" {
		return "none"
	}
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:6])
}

func (s *Server) auditDenied(r *http.Request, actor, action, target, detail string) {
	if !s.denyLimiter.allow(s.clientIP(r) + "\x00" + action) {
		s.metrics.auditDropped.Add(1)
		return
	}
	s.audit(r.Context(), actor, action, target, strings.TrimSpace(detail))
}

type cookieSlotKey struct{}

type cookieSlot struct {
	mu sync.Mutex
	c  *http.Cookie
}

func (c *cookieSlot) set(v *http.Cookie) {
	c.mu.Lock()
	c.c = v
	c.mu.Unlock()
}

func (c *cookieSlot) take() *http.Cookie {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.c
	c.c = nil
	return v
}

type slotWriter struct {
	http.ResponseWriter
	slot *cookieSlot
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

func withCookieSlot(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slot := &cookieSlot{}
		sw := &slotWriter{ResponseWriter: w, slot: slot}
		next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), cookieSlotKey{}, slot)))
		sw.flush()
	})
}
