package httpx

import (
	"net/http"
	"strings"
)

// Bearer returns the token of a Bearer Authorization header, or an empty string.
func Bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}
