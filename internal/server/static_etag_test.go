package server

import (
	"net/http"
	"testing"
)

func TestStaticETagDiffersPerEncoding(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	plain := do(s.Handler(), http.MethodGet, "/assets/app.js", nil).Header().Get("ETag")
	gz := do(s.Handler(), http.MethodGet, "/assets/app.js", func(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip") })
	if gz.Header().Get("Content-Encoding") != "gzip" {
		t.Skip("asset not compressible")
	}
	if gz.Header().Get("ETag") == plain {
		t.Fatalf("gzip and identity share etag %q", plain)
	}
	again := do(s.Handler(), http.MethodGet, "/assets/app.js", func(r *http.Request) {
		r.Header.Set("Accept-Encoding", "gzip")
		r.Header.Set("If-None-Match", gz.Header().Get("ETag"))
	})
	if again.Code != http.StatusNotModified {
		t.Fatalf("code = %d", again.Code)
	}
}
