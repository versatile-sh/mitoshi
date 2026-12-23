package httpx

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func newStatic() *StaticHandler {
	big := strings.Repeat("console.log(1);", 200)
	return &StaticHandler{Fsys: fstest.MapFS{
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

func TestStaticOpensEveryPage(t *testing.T) {
	h := newStatic()
	cases := map[string]int{
		"/":                                     http.StatusOK,
		"/runs":                                 http.StatusOK,
		"/run/acme/web/12/1":                    http.StatusOK,
		"/r/acme/app.js":                        http.StatusOK,
		"/tests/results/acme/site/test/cart.ts": http.StatusOK,
		"/no-such-page":                         http.StatusOK,
		"/no-such-page/app.js":                  http.StatusNotFound,
		"/assets/gone-AbCd1234.js":              http.StatusNotFound,
		"/favicon.ico":                          http.StatusNotFound,
	}
	for url, want := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if page := rec.Body.String() == "<html></html>"; rec.Code != want || page != (want == http.StatusOK) {
			t.Errorf("%s: %d %q, want %d", url, rec.Code, rec.Body, want)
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

func TestStaticContentTypes(t *testing.T) {
	cases := map[string]string{
		"app.js":           "text/javascript; charset=utf-8",
		"font.woff2":       "font/woff2",
		"hero.webp":        "image/webp",
		"hero.avif":        "image/avif",
		"photo.jpg":        "image/jpeg",
		"site.webmanifest": "application/manifest+json; charset=utf-8",
		"unknown.bin":      "application/octet-stream",
	}
	for name, want := range cases {
		if got := ContentType(name); got != want {
			t.Errorf("%s: Content-Type = %q, want %q", name, got, want)
		}
	}
}

func TestStaticBrotli(t *testing.T) {
	big := strings.Repeat("console.log(1);", 200)
	h := &StaticHandler{Fsys: fstest.MapFS{
		"assets/app-AbCd1234.js":    {Data: []byte(big)},
		"assets/app-AbCd1234.js.br": {Data: []byte("brotli-bytes")},
	}}
	cases := []struct {
		accept, encoding, body string
	}{
		{"gzip, deflate, br", "br", "brotli-bytes"},
		{"br;q=0, gzip", "gzip", ""},
		{"identity", "", big},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/assets/app-AbCd1234.js", nil)
		req.Header.Set("Accept-Encoding", c.accept)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Content-Encoding"); got != c.encoding {
			t.Errorf("%q: Content-Encoding = %q, want %q", c.accept, got, c.encoding)
		}
		if c.body != "" && rec.Body.String() != c.body {
			t.Errorf("%q: unexpected body", c.accept)
		}
		if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
			t.Errorf("%q: missing Vary", c.accept)
		}
	}
}
