package httpx

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// StaticHandler serves the files of Fsys with ETags, compression and cache headers, and index.html for every page of the dashboard and every other path without an extension.
type StaticHandler struct {
	Fsys  fs.FS
	cache sync.Map
}

var contentTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".gif":         "image/gif",
	".webp":        "image/webp",
	".avif":        "image/avif",
	".webmanifest": "application/manifest+json; charset=utf-8",
	".ico":         "image/x-icon",
	".woff2":       "font/woff2",
	".txt":         "text/plain; charset=utf-8",
	".map":         "application/json; charset=utf-8",
}

// ContentType returns the MIME type of name by its extension, or application/octet-stream when unknown.
func ContentType(name string) string {
	if t, ok := contentTypes[strings.ToLower(path.Ext(name))]; ok {
		return t
	}
	return "application/octet-stream"
}

type asset struct {
	data []byte
	gz   []byte
	br   []byte
	etag string
}

var hashedAsset = regexp.MustCompile(`-[A-Za-z0-9_-]{8,}\.[a-z0-9]+$`)

func compressible(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".js", ".mjs", ".css", ".json", ".svg", ".txt", ".webmanifest":
		return true
	}
	return false
}

func cacheControl(name string) string {
	switch {
	case strings.HasPrefix(name, "assets/") && hashedAsset.MatchString(name):
		return "public, max-age=31536000, immutable"
	case strings.HasPrefix(name, "fonts/"):
		return "public, max-age=31536000, immutable"
	case name == "index.html" || name == "theme.js":
		return "no-cache"
	}
	return "public, max-age=3600"
}

func acceptsEncoding(header, coding string) bool {
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), coding) {
			continue
		}
		q := strings.ReplaceAll(strings.TrimSpace(params), " ", "")
		return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
	}
	return false
}

func gzipBytes(data []byte) []byte {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return buf.Bytes()
}

func (h *StaticHandler) load(name string) (*asset, bool) {
	if v, ok := h.cache.Load(name); ok {
		a, _ := v.(*asset)
		return a, a != nil
	}
	data, err := fs.ReadFile(h.Fsys, name)
	if err != nil {
		return nil, false
	}
	sum := sha256.Sum256(data)
	a := &asset{data: data, etag: `"` + hex.EncodeToString(sum[:16]) + `"`}
	if compressible(name) && len(data) > 512 {
		a.gz = gzipBytes(data)
		if br, err := fs.ReadFile(h.Fsys, name+".br"); err == nil && len(br) > 0 {
			a.br = br
		}
	}
	h.cache.Store(name, a)
	return a, true
}

// Page returns the first document of the dashboard, or nothing when there is none.
func (h *StaticHandler) Page() []byte {
	if h.Fsys == nil {
		return nil
	}
	a, ok := h.load("index.html")
	if !ok {
		return nil
	}
	return a.data
}

// ServeHTTP serves the requested asset, answers 304 on a matching ETag, and returns 404 for /api/ and /auth/ paths.
func (h *StaticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/auth/") {
		WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if IsPage(r.URL.Path) {
		name = "index.html"
	}
	a, ok := h.load(name)
	if !ok {
		if path.Ext(name) != "" {
			WriteProblem(w, r, http.StatusNotFound, "not found")
			return
		}
		name = "index.html"
		if a, ok = h.load(name); !ok {
			WriteProblem(w, r, http.StatusNotFound, "not found")
			return
		}
	}
	hd := w.Header()
	body, etag, encoding := a.data, a.etag, ""
	accept := r.Header.Get("Accept-Encoding")
	switch {
	case a.br != nil && acceptsEncoding(accept, "br"):
		body, etag, encoding = a.br, strings.TrimSuffix(a.etag, `"`)+`-br"`, "br"
	case a.gz != nil && acceptsEncoding(accept, "gzip"):
		body, etag, encoding = a.gz, strings.TrimSuffix(a.etag, `"`)+`-gzip"`, "gzip"
	}
	hd.Set("Content-Type", ContentType(name))
	hd.Set("ETag", etag)
	hd.Set("Cache-Control", cacheControl(name))
	hd.Add("Vary", "Accept-Encoding")
	for _, c := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimPrefix(strings.TrimSpace(c), "W/") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	if encoding != "" {
		hd.Set("Content-Encoding", encoding)
	}
	hd.Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}
