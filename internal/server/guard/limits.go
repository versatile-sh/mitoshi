package guard

import (
	"crypto/sha256"
	"net/http"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// Limits bound every route of a team server: how fast one address and one caller may ask, and how much is answered at once.
// Single routes have stricter ones.
type Limits struct {
	AddressRate, AddressBurst float64
	CallerRate, CallerBurst   float64
	AddressAtOnce             int
	CallerAtOnce              int
	AtOnce                    int
}

// DefaultLimits leave room for a person with many tabs and for a company behind one address.
var DefaultLimits = Limits{AddressRate: 500, AddressBurst: 5000, CallerRate: 50, CallerBurst: 600, AddressAtOnce: 1024, CallerAtOnce: 64, AtOnce: 4096}

const (
	refusedAddress       = "address_rate"
	refusedCaller        = "caller_rate"
	refusedAddressAtOnce = "address_at_once"
	refusedCallerAtOnce  = "caller_at_once"
	refusedBusy          = "server_at_once"
)

type crowd struct {
	mu        sync.Mutex
	all       int
	addresses map[string]int
	callers   map[string]int
}

func (c *crowd) enter(address, caller string, l Limits) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.addresses[address] >= l.AddressAtOnce:
		return refusedAddressAtOnce
	case caller != "" && c.callers[caller] >= l.CallerAtOnce:
		return refusedCallerAtOnce
	case c.all >= l.AtOnce:
		return refusedBusy
	}
	c.all++
	c.addresses[address]++
	if caller != "" {
		c.callers[caller]++
	}
	return ""
}

func (c *crowd) leave(address, caller string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.all--
	giveBack(c.addresses, address)
	giveBack(c.callers, caller)
}

func giveBack(held map[string]int, key string) {
	if held[key]--; held[key] <= 0 {
		delete(held, key)
	}
}

func callerOf(r *http.Request) string {
	if tokenAuthPath(r.URL.Path) {
		return ""
	}
	shown := httpx.Bearer(r)
	if c, err := r.Cookie(auth.SessionCookie); err == nil {
		shown = c.Value
	}
	if shown == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(shown))
	return string(sum[:])
}

func probe(path string) bool { return path == "/healthz" || path == "/readyz" }

// LimitRequests answers 429 to an address or a caller that asks too fast or for too much at once, and 503 when the server is full.
// Local mode has one person and no limit; the health probes always pass.
func (g *Guard) LimitRequests(next http.Handler) http.Handler {
	if g.cfg.Auth == nil {
		return next
	}
	limits := g.cfg.Limits
	addresses := httpx.NewLimiter(limits.AddressRate, limits.AddressBurst, g.cfg.Now)
	callers := httpx.NewLimiter(limits.CallerRate, limits.CallerBurst, g.cfg.Now)
	inside := &crowd{addresses: map[string]int{}, callers: map[string]int{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if probe(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		address, caller := httpx.ClientIP(r, g.cfg.TrustedProxies), callerOf(r)
		if !addresses.Allow(address) {
			g.refuse(w, r, refusedAddress)
			return
		}
		if caller != "" && !callers.Allow(caller) {
			g.refuse(w, r, refusedCaller)
			return
		}
		if why := inside.enter(address, caller, limits); why != "" {
			g.refuse(w, r, why)
			return
		}
		defer inside.leave(address, caller)
		next.ServeHTTP(w, r)
	})
}

func (g *Guard) refuse(w http.ResponseWriter, r *http.Request, why string) {
	g.cfg.Metrics.Refused(why)
	w.Header().Set("Retry-After", "1")
	if why == refusedBusy {
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "the server is busy")
		return
	}
	g.Denied(r, "anonymous", "ratelimit.request", r.URL.Path, "limit="+why)
	httpx.WriteProblem(w, r, http.StatusTooManyRequests, "too many requests from you")
}
