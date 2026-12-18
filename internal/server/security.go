package server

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

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; img-src 'self' data: https://avatars.githubusercontent.com https://github.com; style-src 'self'; connect-src 'self'; font-src 'self'; object-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

const (
	permissionsPolicy = "accelerometer=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=(), interest-cohort=()"
	hstsValue         = "max-age=63072000; includeSubDomains"
	maxRequestBody    = 1 << 20
	authRate          = 2.0
	authBurst         = 60.0
	denyAuditRate     = 1.0
	denyAuditBurst    = 30.0
)

func (s *Server) tlsRequest(r *http.Request) bool {
	return r.TLS != nil || s.opt.SecureCookies || (s.opt.Auth != nil && s.opt.Auth.Secure)
}

func (s *Server) secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		csp := contentSecurityPolicy
		if s.tlsRequest(r) {
			csp += "; upgrade-insecure-requests"
			h.Set("Strict-Transport-Security", hstsValue)
		}
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", permissionsPolicy)
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/auth/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func unsafeMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

func tokenAuthPath(p string) bool {
	return p == "/api/ingest" || p == "/api/webhook" || p == "/api/mcp/report" || strings.HasPrefix(p, "/scim/")
}

func (s *Server) limitAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if unsafeMethod(r.Method) && !tokenAuthPath(p) && r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
		}
		if strings.HasPrefix(p, "/auth/") || (strings.HasPrefix(p, "/api/admin/") && unsafeMethod(r.Method)) {
			if !s.authLimit.allow(s.clientIP(r)) {
				w.Header().Set("Retry-After", "1")
				s.auditDenied(r, "anonymous", "ratelimit.auth", p, "")
				writeProblem(w, r, http.StatusTooManyRequests, "rate limited")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) csrfGuard(next http.Handler) http.Handler {
	if s.opt.Auth == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if unsafeMethod(r.Method) && !tokenAuthPath(r.URL.Path) && !strings.HasPrefix(r.URL.Path, "/auth/device/") && !s.csrfOK(r) {
			if _, err := r.Cookie(sessionCookie); err == nil {
				s.auditDenied(r, "anonymous", "csrf.denied", r.URL.Path, "")
				writeProblem(w, r, http.StatusForbidden, "origin not allowed")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func hostAllowed(host, port string) bool {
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

func hostGuard(port string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostAllowed(r.Host, port) {
			writeProblem(w, r, http.StatusForbidden, "host not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

const accessCookie = "mitoshi_access"

type accessGate struct {
	mu      sync.Mutex
	once    string
	used    bool
	cookies map[string]struct{}
	secure  bool
}

func newAccessGate(token string, secure bool) *accessGate {
	return &accessGate{once: token, cookies: map[string]struct{}{}, secure: secure}
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func gateExempt(path string) bool {
	return path == "/api/ingest" || path == "/mcp" || path == "/api/webhook" || path == "/healthz" || path == "/readyz"
}

func (g *accessGate) valid(r *http.Request) bool {
	c, err := r.Cookie(accessCookie)
	if err != nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.cookies[c.Value]
	return ok
}

func (g *accessGate) redeem(candidate string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.used || subtle.ConstantTimeCompare([]byte(candidate), []byte(g.once)) != 1 {
		return "", false
	}
	g.used = true
	v := randomToken(32)
	g.cookies[v] = struct{}{}
	return v, true
}

func (g *accessGate) wrap(next http.Handler) http.Handler {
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
		writeProblem(w, r, http.StatusUnauthorized, "access token required")
	})
}

func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if len(s.opt.TrustedProxies) == 0 || !s.trusted(host) {
		return host
	}
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		p := strings.TrimSpace(parts[i])
		if _, err := netip.ParseAddr(p); err != nil {
			continue
		}
		if !s.trusted(p) {
			return p
		}
	}
	return host
}

func (s *Server) trusted(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range s.opt.TrustedProxies {
		if p.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}

type limiter struct {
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

func newLimiter(rate, burst float64, now func() time.Time) *limiter {
	return &limiter{rate: rate, burst: burst, now: now, b: map[string]*bucket{}}
}

func (l *limiter) allow(key string) bool {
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

func (l *limiter) sweep(t time.Time) {
	for k, b := range l.b {
		if t.Sub(b.last) > time.Minute {
			delete(l.b, k)
		}
	}
	if len(l.b) >= 10000 {
		clear(l.b)
	}
}
