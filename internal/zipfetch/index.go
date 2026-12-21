package zipfetch

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"strings"
)

// MaxEntries is the most files an archive may list; the names, extra fields and comments of all of them take at most 8 MiB.
const MaxEntries = 20000

const encryptedFlag = 1

var (
	// ErrTooManyEntries reports an archive that lists more than MaxEntries files or whose list is too large.
	ErrTooManyEntries = errors.New("zipfetch: too many entries")
	// ErrNotFound reports a name the index does not hold.
	ErrNotFound = errors.New("zipfetch: no such entry")
)

// Index is the list of safe entries of an archive; unsafe, encrypted and linked names are left out and counted.
// A name listed more than once keeps its first entry when all of them hold the same content, and is left out when they differ.
type Index struct {
	Entries []*zip.File
	Skipped int
	byName  map[string]*zip.File
}

// SafeName reports whether an entry name is a plain relative path without traversal, drive, backslash or control characters.
func SafeName(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, "\\:") &&
		strings.IndexFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }) < 0
}

// IsZip reports whether the content starts like a zip archive.
func IsZip(head []byte) bool {
	return bytes.HasPrefix(head, []byte("PK\x03\x04")) || bytes.HasPrefix(head, []byte("PK\x05\x06"))
}

// NewIndex reads the central directory of f. It walks the entries first, so what the archive says about its own size is never trusted.
func NewIndex(f File) (*Index, error) {
	t, err := trimDirectory(f)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(t, t.Size())
	if err != nil {
		return nil, err
	}
	first, differ := map[string]*zip.File{}, map[string]bool{}
	for _, e := range zr.File {
		if first[e.Name] == nil {
			first[e.Name] = e
		} else if !sameContent(first[e.Name], e) {
			differ[e.Name] = true
		}
	}
	x := &Index{byName: map[string]*zip.File{}}
	for _, e := range zr.File {
		mode := e.Mode()
		if mode.IsDir() {
			continue
		}
		if !mode.IsRegular() || e.Flags&encryptedFlag != 0 || differ[e.Name] || !SafeName(e.Name) {
			x.Skipped++
			continue
		}
		if first[e.Name] == e {
			x.Entries = append(x.Entries, e)
			x.byName[e.Name] = e
		}
	}
	return x, nil
}

func sameContent(a, b *zip.File) bool {
	return a.Method == b.Method && a.CRC32 == b.CRC32 && a.CompressedSize64 == b.CompressedSize64 && a.UncompressedSize64 == b.UncompressedSize64 &&
		a.Mode() == b.Mode() && a.Flags&encryptedFlag == b.Flags&encryptedFlag
}

// Lookup returns the entry called name.
func (x *Index) Lookup(name string) (*zip.File, bool) {
	e, ok := x.byName[name]
	return e, ok
}

// Open streams the entry called name and fails with ErrTooLarge once more than limit bytes were unpacked, whatever size it declares.
func (x *Index) Open(name string, limit int64) (io.ReadCloser, error) {
	e, ok := x.byName[name]
	if !ok {
		return nil, ErrNotFound
	}
	rc, err := e.Open()
	if err != nil {
		return nil, err
	}
	return &capped{rc: rc, left: limit}, nil
}

type capped struct {
	rc   io.ReadCloser
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if int64(len(p)) > c.left+1 {
		p = p[:c.left+1]
	}
	n, err := c.rc.Read(p)
	if int64(n) > c.left {
		n, c.left = int(c.left), 0
		return n, ErrTooLarge
	}
	c.left -= int64(n)
	return n, err
}

func (c *capped) Close() error { return c.rc.Close() }
