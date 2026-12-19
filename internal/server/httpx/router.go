package httpx

import "net/http"

// Router registers HTTP handlers by URL pattern.
type Router interface {
	Handle(pattern string, h http.Handler)
	HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request))
}
