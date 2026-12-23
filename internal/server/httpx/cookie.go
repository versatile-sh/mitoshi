package httpx

import (
	"net/http"
	"strings"
)

const (
	hostPrefix = "__Host-"
	hostMark   = "h."
)

// CookieName is the name a cookie goes by: base, and over HTTPS base behind __Host-. A browser takes a cookie of that name from this host itself and from no other.
func CookieName(base string, secure bool) string {
	if secure {
		return hostPrefix + base
	}
	return base
}

// CookieToken returns a random token of n bytes for a cookie. One made for HTTPS carries a mark, so that ShownCookie.Covers knows it under a name without the prefix.
func CookieToken(n int, secure bool) string {
	if secure {
		return hostMark + RandomToken(n)
	}
	return RandomToken(n)
}

// ShownCookie is the value a request shows for a cookie. Plain says that it came without the prefix although this server uses it, as every cookie did before the server began to.
type ShownCookie struct {
	Value string
	Plain bool
}

// CookieOf returns the cookie r shows for base. Over HTTPS the one with the prefix counts alone; without it the plain name does,
// but only when the browser sends it once: this host never sets two, so the second one is from another host of the domain.
func CookieOf(r *http.Request, base string, secure bool) (ShownCookie, bool) {
	if c, err := r.Cookie(CookieName(base, secure)); err == nil {
		return ShownCookie{Value: c.Value}, true
	}
	if plain := r.CookiesNamed(base); secure && len(plain) == 1 {
		return ShownCookie{Value: plain[0].Value, Plain: true}, true
	}
	return ShownCookie{}, false
}

// Covers reports whether token counts in this cookie: one made for HTTPS does so only behind the prefix, because every host of the domain can set the plain name.
func (c ShownCookie) Covers(token string) bool {
	return !c.Plain || !strings.HasPrefix(token, hostMark)
}
