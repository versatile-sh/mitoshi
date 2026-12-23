package extension

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	maxFolders  = 64
	maxFiles    = 256
	maxDepth    = 4
	maxFileName = 200
	maxBytes    = 64 << 20
)

type file struct {
	name string
	mode fs.FileMode
	size int64
	at   int64
	data []byte
}

func (f file) runs() bool { return f.mode&0o111 != 0 }

type image struct {
	files  []file
	open   string
	digest string
}

func (im *image) file(name string) (file, bool) {
	i := slices.IndexFunc(im.files, func(f file) bool { return f.name == name })
	if i < 0 {
		return file{}, false
	}
	return im.files[i], true
}

func folders(dir string) ([]string, error) {
	list, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the folder %s cannot be read", dir)
	}
	var out []string
	for _, e := range list {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if st, err := os.Stat(filepath.Join(dir, e.Name())); err == nil && st.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func walk(dir string, visit func(name string, st fs.FileInfo) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.New("the folder cannot be read")
	}
	defer func() { _ = root.Close() }()
	seen := 0
	var into func(at string, depth int) error
	into = func(at string, depth int) error {
		d, err := root.Open(at)
		if err != nil {
			return fmt.Errorf("the folder %s cannot be read", at)
		}
		names, err := d.Readdirnames(-1)
		_ = d.Close()
		if err != nil {
			return fmt.Errorf("the folder %s cannot be read", at)
		}
		slices.Sort(names)
		for _, n := range names {
			if strings.HasPrefix(n, ".") {
				continue
			}
			name := path.Join(at, n)
			st, err := root.Stat(name)
			switch {
			case err != nil:
				return fmt.Errorf("%s cannot be read, or it leaves the folder of the extension", name)
			case len(name) > maxFileName:
				return fmt.Errorf("the name of %s is longer than %d characters", name[:40], maxFileName)
			case st.IsDir() && depth == maxDepth:
				return fmt.Errorf("%s is more than %d folders deep", name, maxDepth)
			case st.IsDir():
				if err := into(name, depth+1); err != nil {
					return err
				}
				continue
			case !st.Mode().IsRegular():
				return fmt.Errorf("%s is not a file", name)
			}
			if seen++; seen > maxFiles {
				return fmt.Errorf("there are more than %d files", maxFiles)
			}
			if err := visit(name, st); err != nil {
				return err
			}
		}
		return nil
	}
	return into(".", 1)
}

func stamp(dir string) string {
	h := sha256.New()
	err := walk(dir, func(name string, st fs.FileInfo) error {
		_, _ = fmt.Fprintf(h, "%s\x00%o\x00%d\x00%d\n", name, st.Mode(), st.Size(), st.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		_, _ = io.WriteString(h, err.Error())
	}
	return string(h.Sum(nil))
}

func read(dir string) (*image, error) {
	root, err := os.OpenRoot(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, errors.New("there is no folder " + dir)
	case err != nil:
		return nil, errors.New("the folder cannot be read")
	}
	defer func() { _ = root.Close() }()
	im := &image{open: openToAll(dir)}
	total := int64(0)
	err = walk(dir, func(name string, st fs.FileInfo) error {
		f, err := root.Open(name)
		if err != nil {
			return fmt.Errorf("%s cannot be read", name)
		}
		defer func() { _ = f.Close() }()
		data, err := io.ReadAll(io.LimitReader(f, maxBytes-total+1))
		if err != nil {
			return fmt.Errorf("%s cannot be read", name)
		}
		if total += int64(len(data)); total > maxBytes {
			return fmt.Errorf("the files hold more than %d MiB", maxBytes>>20)
		}
		im.files = append(im.files, file{name: name, mode: st.Mode(), size: int64(len(data)), at: st.ModTime().UnixNano(), data: data})
		if im.open == "" {
			im.open = openToAll(filepath.Join(dir, filepath.FromSlash(name)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	im.digest = digestOf(im.files)
	return im, nil
}

func digestOf(files []file) string {
	h := sha256.New()
	for _, f := range files {
		kind := "-"
		if f.runs() {
			kind = "x"
		}
		_, _ = io.WriteString(h, f.name+"\x00"+kind+"\x00"+strconv.FormatInt(f.size, 10)+"\x00")
		_, _ = h.Write(f.data)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

type copied struct {
	dir string

	mu   sync.Mutex
	runs int
	gone bool
}

func (im *image) copyTo(work, name string) (*copied, error) {
	dir, err := makeDir(work, name)
	if err != nil {
		return nil, errors.New("there is no place for a copy of its programs")
	}
	for _, f := range im.files {
		to := filepath.Join(dir, filepath.FromSlash(f.name))
		mode := fs.FileMode(0o600)
		if f.runs() {
			mode = 0o700
		}
		err := os.MkdirAll(filepath.Dir(to), 0o700)
		if err == nil {
			err = os.WriteFile(to, f.data, mode)
		}
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, errors.New("a copy of its programs could not be written")
		}
	}
	return &copied{dir: dir}, nil
}

func makeDir(work, name string) (string, error) {
	if err := os.MkdirAll(work, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(work, name+"-")
}

func (c *copied) use() (dir string, done func(), ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone {
		return "", nil, false
	}
	c.runs++
	return c.dir, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.runs--; c.gone && c.runs == 0 {
			_ = os.RemoveAll(c.dir)
		}
	}, true
}

func (c *copied) drop() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone = true; c.runs == 0 {
		_ = os.RemoveAll(c.dir)
	}
}
