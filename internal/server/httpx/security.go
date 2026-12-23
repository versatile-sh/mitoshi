package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// HostAllowed reports whether host is localhost, 127.0.0.1 or ::1 on the given port.
func HostAllowed(host, port string) bool {
	h, p, err := net.SplitHostPort(host)
	if err != nil || p != port {
		return false
	}
	switch strings.ToLower(h) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// HostGuard rejects requests whose Host header is not a loopback host on port with 403.
func HostGuard(port string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !HostAllowed(r.Host, port) {
			WriteProblem(w, r, http.StatusForbidden, "host not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Limiter is a token bucket per key.
type Limiter struct {
	mu    sync.Mutex
	rate  float64
	burst float64
	now   func() time.Time
	b     map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewLimiter returns a Limiter that refills rate tokens per second up to burst, timed by now.
func NewLimiter(rate, burst float64, now func() time.Time) *Limiter {
	return &Limiter{rate: rate, burst: burst, now: now, b: map[string]*bucket{}}
}

// Allow spends one token of key's bucket and reports false when the bucket is empty.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	b, ok := l.b[key]
	if !ok {
		if len(l.b) >= 10000 {
			l.sweep(t)
		}
		b = &bucket{tokens: l.burst, last: t}
		l.b[key] = b
	}
	b.tokens += t.Sub(b.last).Seconds() * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.last = t
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *Limiter) sweep(t time.Time) {
	for k, b := range l.b {
		if t.Sub(b.last) > time.Minute {
			delete(l.b, k)
		}
	}
	if len(l.b) >= 10000 {
		clear(l.b)
	}
}

// ClientIP is the caller address; X-Forwarded-For is honoured only when the peer is a trusted proxy.
func ClientIP(r *http.Request, trustedProxies []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if len(trustedProxies) == 0 || !trusted(trustedProxies, host) {
		return host
	}
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		p := strings.TrimSpace(parts[i])
		if _, err := netip.ParseAddr(p); err != nil {
			continue
		}
		if !trusted(trustedProxies, p) {
			return p
		}
	}
	return host
}

// TrustedPeer reports whether the direct caller of r is a trusted proxy.
func TrustedPeer(r *http.Request, trustedProxies []netip.Prefix) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && trusted(trustedProxies, host)
}

func trusted(proxies []netip.Prefix, ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range proxies {
		if p.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}
