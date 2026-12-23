package guard

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const uiStyleHashes = "'unsafe-hashes' 'sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=' 'sha256-9u2EGvpuInfY3Fk4hRaSLWaREwSEuF8lCdH1XdIbKx4=' 'sha256-aidO42mQLMrroOBpcjAiuuvS3fhAEWzqhB4ULldOSWg=' 'sha256-CLb9W4V1YksjK7ekIGscxQF0g02i4Rt2m/xwlT5Pj8Y=' 'sha256-sUqyOMYeeiyshuwgvvBO1Eybu8quEt11m1i/hcG1G50=' 'sha256-vsr/OxM6VcsnSwZP3mfvXgIpTAj251MICLsTVpOFjUM=' 'sha256-wa7SAiSC0pu2mYjIKjkGUj88Viv+nuH//krpxSUd7BA='"

const pictureHosts = " https://avatars.githubusercontent.com https://github.com"

// ContentSecurityPolicy is the policy sent with every response; style-src and style-src-attr admit by hash the fixed inline styles the UI kit sets.
const ContentSecurityPolicy = "default-src 'self'; script-src 'self'; img-src 'self' data:" + pictureHosts + "; style-src 'self' " + uiStyleHashes + "; style-src-attr " + uiStyleHashes + "; connect-src 'self'; font-src 'self'; object-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

// Limits and header values of the request-security middleware.
const (
	permissionsPolicy = "accelerometer=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=(), interest-cohort=()"
	HSTSValue         = "max-age=63072000; includeSubDomains"
	MaxRequestBody    = 1 << 20
	MaxAnyBody        = 25 << 20
	AuthRate          = 2.0
	AuthBurst         = 60.0
	LogoutRate        = 50.0
	LogoutBurst       = 1000.0
	DenyAuditRate     = 1.0
	DenyAuditBurst    = 30.0
)

var inlineStyle = regexp.MustCompile(`(?s)<style>(.*?)</style>`)

// PolicyFor is ContentSecurityPolicy that also admits, by its hash, the style written into page, which draws the first screen.
func PolicyFor(page []byte) string {
	var hashes strings.Builder
	for _, m := range inlineStyle.FindAllSubmatch(page, -1) {
		sum := sha256.Sum256(m[1])
		hashes.WriteString(" 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'")
	}
	return strings.Replace(ContentSecurityPolicy, "style-src 'self'", "style-src 'self'"+hashes.String(), 1)
}

// WithoutPictures takes the hosts of the pictures of github.com out of policy, for a server whose people are on another GitHub.
func WithoutPictures(policy string) string { return strings.Replace(policy, pictureHosts, "", 1) }

func (g *Guard) tlsRequest(r *http.Request) bool {
	return r.TLS != nil || g.cfg.SecureCookies || (g.cfg.Auth != nil && g.cfg.Auth.Secure)
}

// SecureHeaders sets the security headers on every response.
func (g *Guard) SecureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		csp := g.csp
		if g.tlsRequest(r) {
			csp += "; upgrade-insecure-requests"
			h.Set("Strict-Transport-Security", HSTSValue)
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
	return p == "/api/ingest" || p == "/api/ingest/tests" || p == "/api/webhook" || p == "/api/mcp/report" || strings.HasPrefix(p, "/scim/")
}

// LimitAuth caps request bodies and rate limits the auth and admin mutation paths.
func (g *Guard) LimitAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Body != nil {
			most := int64(MaxRequestBody)
			if tokenAuthPath(p) {
				most = MaxAnyBody
			}
			r.Body = http.MaxBytesReader(w, r.Body, most)
		}
		if strings.HasPrefix(p, "/auth/") || (strings.HasPrefix(p, "/api/admin/") && unsafeMethod(r.Method)) {
			limit := g.cfg.AuthLimit
			if strings.HasPrefix(p, "/auth/backchannel-logout/") && g.cfg.LogoutLimit != nil {
				limit = g.cfg.LogoutLimit
			}
			if !limit.Allow(httpx.ClientIP(r, g.cfg.TrustedProxies)) {
				w.Header().Set("Retry-After", "1")
				g.Denied(r, "anonymous", "ratelimit.auth", p, "")
				httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// CSRFGuard rejects unsafe cookie-authenticated requests from a foreign origin.
func (g *Guard) CSRFGuard(next http.Handler) http.Handler {
	if g.cfg.Auth == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if unsafeMethod(r.Method) && !tokenAuthPath(r.URL.Path) && !strings.HasPrefix(r.URL.Path, "/auth/device/") && !g.cfg.Sessions.CSRFOK(r) {
			if g.cfg.Auth.HasSessionCookie(r) {
				g.Denied(r, "anonymous", "csrf.denied", r.URL.Path, "")
				httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
