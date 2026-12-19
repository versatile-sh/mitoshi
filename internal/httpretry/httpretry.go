// Package httpretry parses the Retry-After response header.
package httpretry

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// MaxAfter caps any delay a server asks for.
const MaxAfter = time.Hour

// After reads Retry-After as delay-seconds or an HTTP-date relative to now, in [0, MaxAfter]; an absent or malformed header gives 0.
func After(h http.Header, now time.Time) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		if n <= 0 {
			return 0
		}
		if n > int64(MaxAfter/time.Second) {
			return MaxAfter
		}
		return time.Duration(n) * time.Second
	}
	t, err := http.ParseTime(v)
	if err != nil {
		return 0
	}
	return min(max(t.Sub(now), 0), MaxAfter)
}
