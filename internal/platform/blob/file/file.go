// Package file is the blob adapter that keeps objects as files under one directory, for local and single-node installs.
package file

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/blob"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
	tmpMark  = ".tmp-"
)

// Store keeps each object as a 0600 file inside a 0700 directory tree rooted at one directory.
type Store struct {
	root string
}

var _ blob.Store = (*Store)(nil)

// New creates dir when missing and returns a store rooted at its resolved path.
func New(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("blob file: empty directory")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("blob file: %w", err)
	}
	if err := os.MkdirAll(abs, dirMode); err != nil {
		return nil, fmt.Errorf("blob file: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("blob file: %w", err)
	}
	return &Store{root: resolved}, nil
}

func (s *Store) path(key string) (string, error) {
	if err := blob.ValidKey(key); err != nil {
		return "", err
	}
	p := filepath.Join(s.root, filepath.FromSlash(key))
	if !strings.HasPrefix(p, s.root+string(filepath.Separator)) {
		return "", blob.ErrInvalidKey
	}
	return p, nil
}

// Put writes the object atomically through a temporary file in the same directory.
func (s *Store) Put(ctx context.Context, key string, r io.Reader, _ blob.PutOptions) (blob.Info, error) {
	p, err := s.path(key)
	if err != nil {
		return blob.Info{}, err
	}
	if err := ctx.Err(); err != nil {
		return blob.Info{}, err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return blob.Info{}, err
	}
	tmp, err := os.CreateTemp(dir, tmpMark+"*")
	if err != nil {
		return blob.Info{}, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(fileMode); err != nil {
		_ = tmp.Close()
		return blob.Info{}, err
	}
	n, err := io.Copy(tmp, &ctxReader{ctx: ctx, r: r})
	if err != nil {
		_ = tmp.Close()
		return blob.Info{}, err
	}
	if err := tmp.Close(); err != nil {
		return blob.Info{}, err
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		return blob.Info{}, err
	}
	return blob.Info{Key: key, Size: n, ModTime: time.Now().UTC()}, nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

type limitedFile struct {
	io.Reader
	f *os.File
}

func (l limitedFile) Close() error { return l.f.Close() }

// Get opens the object and positions it at the range.
func (s *Store) Get(ctx context.Context, key string, rg blob.Range) (io.ReadCloser, blob.Info, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, blob.Info{}, err
	}
	if err := ctx.Err(); err != nil {
		return nil, blob.Info{}, err
	}
	ls, err := os.Lstat(p)
	if err != nil {
		return nil, blob.Info{}, mapErr(err)
	}
	if !ls.Mode().IsRegular() {
		return nil, blob.Info{}, blob.ErrNotFound
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, blob.Info{}, mapErr(err)
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || !os.SameFile(ls, st) {
		_ = f.Close()
		return nil, blob.Info{}, blob.ErrNotFound
	}
	info := blob.Info{Key: key, Size: st.Size(), ModTime: st.ModTime().UTC()}
	off, n, err := blob.ClampRange(rg, st.Size())
	if err != nil {
		_ = f.Close()
		return nil, info, err
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, info, err
	}
	return limitedFile{Reader: io.LimitReader(f, n), f: f}, info, nil
}

// Head reports the size and modification time of the object.
func (s *Store) Head(_ context.Context, key string) (blob.Info, error) {
	p, err := s.path(key)
	if err != nil {
		return blob.Info{}, err
	}
	st, err := os.Lstat(p)
	if err != nil {
		return blob.Info{}, mapErr(err)
	}
	if !st.Mode().IsRegular() {
		return blob.Info{}, blob.ErrNotFound
	}
	return blob.Info{Key: key, Size: st.Size(), ModTime: st.ModTime().UTC()}, nil
}

// Delete removes the object; a missing key is not an error.
func (s *Store) Delete(_ context.Context, key string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// List yields every object whose key starts with prefix, in key order, skipping files that are still being written.
func (s *Store) List(ctx context.Context, prefix string) iter.Seq2[blob.Info, error] {
	return func(yield func(blob.Info, error) bool) {
		if err := blob.ValidPrefix(prefix); err != nil {
			yield(blob.Info{}, err)
			return
		}
		start := s.root
		if i := strings.LastIndexByte(prefix, '/'); i > 0 {
			start = filepath.Join(s.root, filepath.FromSlash(prefix[:i]))
		}
		if _, err := os.Lstat(start); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				yield(blob.Info{}, err)
			}
			return
		}
		stop := errors.New("stop")
		err := filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			if d.IsDir() || !d.Type().IsRegular() || strings.HasPrefix(d.Name(), tmpMark) {
				return nil
			}
			rel, err := filepath.Rel(s.root, p)
			if err != nil {
				return err
			}
			key := filepath.ToSlash(rel)
			if !strings.HasPrefix(key, prefix) {
				return nil
			}
			st, err := d.Info()
			if err != nil {
				return nil
			}
			if !yield(blob.Info{Key: key, Size: st.Size(), ModTime: st.ModTime().UTC()}, nil) {
				return stop
			}
			return nil
		})
		if err != nil && !errors.Is(err, stop) {
			yield(blob.Info{}, err)
		}
	}
}

// Presign always fails with blob.ErrUnsupported: files are served through the process.
func (s *Store) Presign(context.Context, string, time.Duration, blob.PresignOptions) (string, error) {
	return "", blob.ErrUnsupported
}

func mapErr(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return blob.ErrNotFound
	}
	return err
}
