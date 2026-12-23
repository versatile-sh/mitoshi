package httpx

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strconv"
)

const framedCompressed = 1400

// FramedHeaders marks an untrusted document: a frame of this server may show it, with an opaque origin, without scripts and with nothing loaded but
// what policy allows. A browser that kept it for a frame asks again before it opens it as a page.
func FramedHeaders(h http.Header, policy string) {
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", policy+"; frame-ancestors 'self'; sandbox")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-DNS-Prefetch-Control", "off")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Add("Vary", "Sec-Fetch-Dest")
}

// Framed reports whether a request may get an untrusted document: from a frame or a script of a page, never as the page a person opens.
func Framed(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "", "empty", "iframe", "frame":
		return true
	}
	return false
}

// WriteFramed answers with an untrusted document under FramedHeaders.
func WriteFramed(w http.ResponseWriter, r *http.Request, status int, policy string, doc []byte) {
	h := w.Header()
	FramedHeaders(h, policy)
	h.Add("Vary", "Accept-Encoding")
	if len(doc) >= framedCompressed && acceptsEncoding(r.Header.Get("Accept-Encoding"), "gzip") {
		var small bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&small, gzip.BestSpeed)
		_, _ = zw.Write(doc)
		_ = zw.Close()
		h.Set("Content-Encoding", "gzip")
		doc = small.Bytes()
	}
	h.Set("Content-Length", strconv.Itoa(len(doc)))
	w.WriteHeader(status)
	_, _ = w.Write(doc)
}
