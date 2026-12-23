// Package outbound holds what every HTTP client of Mitoshi has in common.
package outbound

import "net/http"

// NoRedirect is the CheckRedirect of a client that takes a redirect for the answer, so what it sends stays with the host it was written for.
func NoRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
