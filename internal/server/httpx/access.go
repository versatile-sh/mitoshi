package httpx

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/settings"
)

const (
	accessCookie = "mitoshi_access"
	accessParam  = "access"
	accessTTL    = 30 * 24 * time.Hour
	accessKept   = 64
	signInCSP    = plainCSP + "; form-action 'none'"
)

//go:embed signin.html
var signInHTML string

var signInPage = plainBytes(signInHTML)

// AccessGate guards the UI with a one-time link that becomes a cookie; the browsers it let in are kept as hashes.
type AccessGate struct {
	mu       sync.Mutex
	once     string
	used     bool
	browsers map[string]time.Time
	file     string
	secure   bool
	guest    func(w http.ResponseWriter, r *http.Request, page []byte) bool
	now      func() time.Time
}

// AccessOptions says where the browsers let in are kept over a restart, and how their cookie is sent; without a File they last as long as the process.
// Guest may answer a caller the gate does not know in place of the refusal, with the page of the refusal, and reports whether it did; it never spends the link.
type AccessOptions struct {
	File   string
	Secure bool
	Guest  func(w http.ResponseWriter, r *http.Request, page []byte) bool
	Now    func() time.Time
}

// NewAccessGate returns a gate that redeems token once and still knows the browsers let in before.
func NewAccessGate(token string, o AccessOptions) *AccessGate {
	if o.Now == nil {
		o.Now = time.Now
	}
	g := &AccessGate{once: token, file: o.File, secure: o.Secure, guest: o.Guest, now: o.Now}
	g.browsers = g.load()
	return g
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
	return path == "/api/ingest" || path == "/api/ingest/tests" || path == "/mcp" || path == "/api/webhook" || path == "/healthz" || path == "/readyz" || strings.HasPrefix(path, "/badge/") || strings.HasPrefix(path, "/card/")
}

func (g *AccessGate) load() map[string]time.Time {
	kept := map[string]time.Time{}
	if g.file == "" {
		return kept
	}
	data, err := os.ReadFile(g.file)
	if err != nil || json.Unmarshal(data, &kept) != nil || kept == nil {
		return map[string]time.Time{}
	}
	return kept
}

func (g *AccessGate) saveLocked() {
	if g.file == "" {
		return
	}
	data, err := json.Marshal(g.browsers)
	if err != nil {
		return
	}
	_ = settings.WriteFileAtomic(g.file, data, 0o600)
}

func (g *AccessGate) forgetLocked() {
	now := g.now()
	for hash, until := range g.browsers {
		if !until.After(now) {
			delete(g.browsers, hash)
		}
	}
	for len(g.browsers) >= accessKept {
		oldest := ""
		for hash, until := range g.browsers {
			if oldest == "" || until.Before(g.browsers[oldest]) {
				oldest = hash
			}
		}
		delete(g.browsers, oldest)
	}
}

func hashOf(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (g *AccessGate) cookieFor(r *http.Request) string {
	name := accessCookie
	if _, port, err := net.SplitHostPort(r.Host); err == nil && port != "" {
		name += "_" + port
	}
	return CookieName(name, g.secure)
}

func (g *AccessGate) valid(r *http.Request) bool {
	c, err := r.Cookie(g.cookieFor(r))
	if err != nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.browsers[hashOf(c.Value)].After(g.now())
}

func (g *AccessGate) redeem(candidate string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.used || subtle.ConstantTimeCompare([]byte(candidate), []byte(g.once)) != 1 {
		return "", false
	}
	g.used = true
	g.forgetLocked()
	v := RandomToken(32)
	g.browsers[hashOf(v)] = g.now().Add(accessTTL)
	g.saveLocked()
	return v, true
}

func wantsPage(r *http.Request) bool {
	return r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/api/") && strings.Contains(r.Header.Get("Accept"), "text/html")
}

func refuse(w http.ResponseWriter, r *http.Request) {
	if !wantsPage(r) {
		WriteProblem(w, r, http.StatusUnauthorized, "access token required")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", signInCSP)
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write(signInPage)
}

func withoutLink(u url.URL) string {
	q := u.Query()
	q.Del(accessParam)
	u.RawQuery = q.Encode()
	return u.RequestURI()
}

// Wrap lets through a browser it knows, turns the one-time link to any page into a cookie, and answers the rest with 401: a page for a browser, a problem for a program.
func (g *AccessGate) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gateExempt(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		known := g.valid(r)
		link := ""
		if r.Method == http.MethodGet && IsPage(r.URL.Path) {
			link = r.URL.Query().Get(accessParam)
		}
		if known && link == "" {
			next.ServeHTTP(w, r)
			return
		}
		if !known {
			if g.guest != nil && g.guest(w, r, signInPage) {
				return
			}
			v, ok := g.redeem(link)
			if !ok {
				refuse(w, r)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name: g.cookieFor(r), Value: v, Path: "/", HttpOnly: true, MaxAge: int(accessTTL / time.Second),
				Secure: g.secure, SameSite: http.SameSiteStrictMode,
			})
		}
		http.Redirect(w, r, withoutLink(*r.URL), http.StatusSeeOther)
	})
}
