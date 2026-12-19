package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const maxFileBytes = 1 << 20

// WriteFileAtomic replaces path with data through a synced temporary file in the same directory, so a crash leaves the old or the new file, never a torn one.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

type fileDocument struct {
	mu     sync.Mutex
	path   string
	key    string
	now    func() time.Time
	loaded bool
	rec    Record
}

// NewFileDocument returns a Store for one global key kept in one JSON file, the way bindings_file always worked; it has one version at a time and no history.
func NewFileDocument(path, key string, now func() time.Time) Store {
	if now == nil {
		now = time.Now
	}
	return &fileDocument{path: path, key: key, now: now}
}

func (f *fileDocument) load() error {
	if f.loaded {
		return nil
	}
	b, err := os.ReadFile(f.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		f.loaded = true
		return nil
	case err != nil:
		return err
	case len(b) > maxFileBytes:
		return errors.New("settings: file is too large")
	}
	body, err := Canonical(b)
	if err != nil {
		return err
	}
	f.rec = Record{Scope: GlobalScope, Key: f.key, Version: 1, Body: body, Digest: Digest(body), Actor: "file", CreatedAt: f.now().UTC()}
	f.loaded = true
	return nil
}

func (f *fileDocument) serves(scope, key string) bool { return scope == GlobalScope && key == f.key }

func (f *fileDocument) Get(_ context.Context, scope, key string) (Record, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.serves(scope, key) {
		return Record{}, false, nil
	}
	if err := f.load(); err != nil {
		return Record{}, false, err
	}
	return f.rec, f.rec.Version > 0, nil
}

func (f *fileDocument) Put(_ context.Context, w Write) (Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.serves(w.Scope, w.Key) {
		return Record{}, ErrUnsupported
	}
	if err := f.load(); err != nil {
		return Record{}, err
	}
	w, err := prepare(w)
	if err != nil {
		return Record{}, err
	}
	if f.rec.Version != w.Expected {
		return f.rec, ErrConflict
	}
	next := Record{Scope: w.Scope, Key: w.Key, Version: f.rec.Version + 1, Body: w.Body, Digest: w.Digest, Actor: w.Actor, CreatedAt: f.now().UTC()}
	if w.Record != nil {
		if err := w.Record(f.rec, next); err != nil {
			return f.rec, err
		}
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, next.Body, "", "  "); err != nil {
		return f.rec, err
	}
	pretty.WriteByte('\n')
	if err := WriteFileAtomic(f.path, pretty.Bytes(), 0o600); err != nil {
		return f.rec, err
	}
	f.rec = next
	return next, nil
}

func (f *fileDocument) PutAll(ctx context.Context, ws []Write) ([]Record, error) {
	if len(ws) != 1 {
		return nil, ErrUnsupported
	}
	r, err := f.Put(ctx, ws[0])
	if err != nil {
		return nil, err
	}
	return []Record{r}, nil
}

func (f *fileDocument) History(context.Context, string, string, int) ([]Record, error) {
	return nil, ErrUnsupported
}

func (f *fileDocument) Rollback(context.Context, string, string, int, Write) (Record, error) {
	return Record{}, ErrUnsupported
}

func (f *fileDocument) Versions(_ context.Context, scope string, keys ...string) (map[string]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]int, len(keys))
	for _, k := range keys {
		out[k] = 0
		if f.serves(scope, k) {
			if err := f.load(); err != nil {
				return nil, err
			}
			out[k] = f.rec.Version
		}
	}
	return out, nil
}
