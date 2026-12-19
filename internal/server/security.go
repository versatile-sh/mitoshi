package server

import (
	"net/http"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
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
			if !s.authLimit.Allow(httpx.ClientIP(r, s.opt.TrustedProxies)) {
				w.Header().Set("Retry-After", "1")
				s.auditDenied(r, "anonymous", "ratelimit.auth", p, "")
				httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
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
			if _, err := r.Cookie(auth.SessionCookie); err == nil {
				s.auditDenied(r, "anonymous", "csrf.denied", r.URL.Path, "")
				httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
