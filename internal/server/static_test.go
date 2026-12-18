package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func newStatic() *staticHandler {
	big := strings.Repeat("console.log(1);", 200)
	return &staticHandler{fsys: fstest.MapFS{
		"index.html":             {Data: []byte("<html></html>")},
		"assets/app-AbCd1234.js": {Data: []byte(big)},
	}}
}

func TestStaticCacheControl(t *testing.T) {
	h := newStatic()
	cases := map[string]string{
		"/":                       "no-cache",
		"/assets/app-AbCd1234.js": "public, max-age=31536000, immutable",
		"/runs/x":                 "no-cache",
	}
	for url, want := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if got := rec.Header().Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control = %q, want %q", url, got, want)
		}
	}
}

func TestStaticGzip(t *testing.T) {
	h := newStatic()
	req := httptest.NewRequest(http.MethodGet, "/assets/app-AbCd1234.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatal("expected gzip encoding")
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(zr)
	if !strings.HasPrefix(string(out), "console.log") {
		t.Fatalf("unexpected body %q", out[:20])
	}
}
