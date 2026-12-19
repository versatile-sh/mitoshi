package backup

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
	tmpMark  = ".tmp-"
)

type copyStats struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

func copyTree(src, dst string) (copyStats, error) {
	var st copyStats
	if err := os.MkdirAll(dst, dirMode); err != nil {
		return st, err
	}
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(out, dirMode)
		case !d.Type().IsRegular() || strings.HasPrefix(d.Name(), tmpMark):
			return nil
		}
		n, err := copyFile(path, out)
		if err != nil {
			return err
		}
		st.Files++
		st.Bytes += n
		return nil
	})
	return st, err
}

func copyFile(src, dst string) (int64, error) {
	if fi, err := os.Stat(dst); err == nil {
		if si, err := os.Stat(src); err == nil && si.Size() == fi.Size() {
			return fi.Size(), nil
		}
	}
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer func() { _ = in.Close() }()
	tmp, err := os.CreateTemp(filepath.Dir(dst), tmpMark+"*")
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(tmp, in)
	if err == nil {
		err = tmp.Chmod(fileMode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return 0, fmt.Errorf("copy %s: %w", src, err)
	}
	return n, os.Rename(tmp.Name(), dst)
}
