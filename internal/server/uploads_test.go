package server

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

type upload struct {
	id, run int
	name    string
	zip     []byte
}

func (g *countedGitHub) upload(t *testing.T, run int, name string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for file, text := range files {
		w, err := zw.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.uploads = append(g.uploads, upload{id: 900 + len(g.uploads), run: run, name: name, zip: buf.Bytes()})
}

func (g *countedGitHub) artifactsOf(run string) []any {
	out := []any{}
	for _, u := range g.uploads {
		if fmt.Sprint(u.run) == run {
			out = append(out, map[string]any{"id": u.id, "name": u.name, "size_in_bytes": len(u.zip), "created_at": time.Now().Add(-time.Hour)})
		}
	}
	return out
}

func (g *countedGitHub) download(w http.ResponseWriter, r *http.Request) bool {
	g.mu.Lock()
	i := slices.IndexFunc(g.uploads, func(u upload) bool {
		return r.URL.Path == fmt.Sprintf("/repos/o/r/actions/artifacts/%d/zip", u.id) || r.URL.Path == fmt.Sprintf("/storage/%d", u.id)
	})
	var u upload
	if i >= 0 {
		u = g.uploads[i]
	}
	g.mu.Unlock()
	switch {
	case i < 0:
		return false
	case r.URL.Path == fmt.Sprintf("/storage/%d", u.id):
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(u.zip))
	default:
		http.Redirect(w, r, fmt.Sprintf("http://%s/storage/%d", r.Host, u.id), http.StatusFound)
	}
	return true
}
