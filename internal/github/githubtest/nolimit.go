package githubtest

import (
	"io"
	"net/http"
	"strings"
)

// WithoutLimit answers the questions for the limit of requests and for the version as a GitHub Enterprise Server does that counts no requests; it reports whether r was one of them.
func WithoutLimit(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case strings.HasSuffix(r.URL.Path, "/rate_limit"):
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"Rate limiting is not enabled."}`)
	case strings.HasSuffix(r.URL.Path, "/meta"):
		_, _ = io.WriteString(w, `{"verifiable_password_authentication":true,"installed_version":"3.18.0"}`)
	default:
		return false
	}
	return true
}
