package httpx

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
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

const accessCookie = "mitoshi_access"

// AccessGate guards the UI with a one-time access token that becomes a session cookie.
type AccessGate struct {
	mu      sync.Mutex
	once    string
	used    bool
	cookies map[string]struct{}
	secure  bool
}

// NewAccessGate returns a gate that redeems token once; secure sets the Secure flag on its cookie.
func NewAccessGate(token string, secure bool) *AccessGate {
	return &AccessGate{once: token, cookies: map[string]struct{}{}, secure: secure}
}

// RandomToken returns n random bytes as an unpadded base64url string, and panics when the random source fails.
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func gateExempt(path string) bool {
	return path == "/api/ingest" || path == "/api/ingest/tests" || path == "/mcp" || path == "/api/webhook" || path == "/healthz" || path == "/readyz" || strings.HasPrefix(path, "/badge/")
}

func (g *AccessGate) valid(r *http.Request) bool {
	c, err := r.Cookie(accessCookie)
	if err != nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.cookies[c.Value]
	return ok
}

func (g *AccessGate) redeem(candidate string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.used || subtle.ConstantTimeCompare([]byte(candidate), []byte(g.once)) != 1 {
		return "", false
	}
	g.used = true
	v := RandomToken(32)
	g.cookies[v] = struct{}{}
	return v, true
}

// Wrap lets through requests with a valid session cookie or a first-use token and rejects the rest with 401.
func (g *AccessGate) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gateExempt(r.URL.Path) || g.valid(r) {
			next.ServeHTTP(w, r)
			return
		}
		if cand := r.URL.Query().Get("access"); cand != "" && r.Method == http.MethodGet {
			if v, ok := g.redeem(cand); ok {
				http.SetCookie(w, &http.Cookie{
					Name: accessCookie, Value: v, Path: "/", HttpOnly: true,
					Secure: g.secure, SameSite: http.SameSiteStrictMode,
				})
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		WriteProblem(w, r, http.StatusUnauthorized, "access token required")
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
