package httpx

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"
)

const minCompressed = 1400

var gzipWriters = sync.Pool{New: func() any {
	zw, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed)
	return zw
}}

type compressWriter struct {
	http.ResponseWriter
	zw   *gzip.Writer
	held int
	sent bool
}

func (w *compressWriter) eligible(code int) bool {
	h := w.Header()
	return code == http.StatusOK && strings.HasPrefix(h.Get("Content-Type"), "application/json") && h.Get("Content-Encoding") == "" && h.Get("ETag") == ""
}

func (w *compressWriter) send(code int, compress bool) {
	w.sent = true
	if compress {
		h := w.Header()
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		w.zw, _ = gzipWriters.Get().(*gzip.Writer)
		w.zw.Reset(w.ResponseWriter)
	}
	w.ResponseWriter.WriteHeader(code)
}

// WriteHeader holds the header of an answer that may be compressed until its first bytes tell the size.
func (w *compressWriter) WriteHeader(code int) {
	switch {
	case w.sent || code < http.StatusOK:
		w.ResponseWriter.WriteHeader(code)
	case w.eligible(code):
		w.held = code
	default:
		w.send(code, false)
	}
}

// Write implements io.Writer.
func (w *compressWriter) Write(p []byte) (int, error) {
	if !w.sent {
		code := max(w.held, http.StatusOK)
		w.send(code, w.eligible(code) && len(p) >= minCompressed)
	}
	if w.zw != nil {
		return w.zw.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

// FlushError sends what was written so far.
func (w *compressWriter) FlushError() error {
	if !w.sent {
		w.send(max(w.held, http.StatusOK), false)
	}
	if w.zw != nil {
		if err := w.zw.Flush(); err != nil {
			return err
		}
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap gives the writer below to http.ResponseController.
func (w *compressWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *compressWriter) finish() {
	if !w.sent && w.held != 0 {
		w.send(w.held, false)
	}
	if w.zw != nil {
		_ = w.zw.Close()
		w.zw.Reset(nil)
		gzipWriters.Put(w.zw)
	}
}

func ownPage(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	return site == "same-origin" || site == "" && r.Header.Get("Cookie") == ""
}

// CompressJSON sends the JSON answers of GET requests with gzip. A request that another site made a browser send with its cookies gets
// a plain one, so the size of an answer never tells that site what is in it (the BREACH attack).
func CompressJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !ownPage(r) || !acceptsEncoding(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		cw := &compressWriter{ResponseWriter: w}
		next.ServeHTTP(cw, r)
		cw.finish()
	})
}
