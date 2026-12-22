// Package zipfetch reads zip archives over byte ranges with hard limits; every byte of an archive is treated as hostile.
package zipfetch

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"io"
	"os"
	"sync"
)

const (
	blockSize = 256 << 10
	maxBlocks = 64
	maxAhead  = 16
)

var (
	// ErrTooLarge reports content over the limit the caller set.
	ErrTooLarge = errors.New("zipfetch: content too large")
	// ErrNoRange reports a storage that answered a range request with something else.
	ErrNoRange = errors.New("zipfetch: ranges not honoured")
)

// Fetch returns exactly the bytes from..to of an archive, both inclusive.
type Fetch func(ctx context.Context, from, to int64) ([]byte, error)

// File is an archive opened for random reads; Close frees what backs it.
type File interface {
	io.ReaderAt
	io.Closer
	Size() int64
}

// Remote is an archive read in cached blocks; sequential reads fetch growing spans so a long member costs few requests.
type Remote struct {
	ctx   context.Context
	fetch Fetch
	size  int64

	mu     sync.Mutex
	blocks map[int64]*list.Element
	order  *list.List
	next   int64
	ahead  int64
}

type block struct {
	n    int64
	data []byte
}

// NewRemote returns a File over fetch; ctx bounds every read, because io.ReaderAt carries none.
func NewRemote(ctx context.Context, size int64, fetch Fetch) *Remote {
	return &Remote{ctx: ctx, fetch: fetch, size: size, blocks: map[int64]*list.Element{}, order: list.New(), next: -1, ahead: 1}
}

// Size is the length of the archive.
func (r *Remote) Size() int64 { return r.size }

// Close drops the cached blocks.
func (r *Remote) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.blocks)
	r.order.Init()
	return nil
}

// ReadAt implements io.ReaderAt.
func (r *Remote) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("zipfetch: negative offset")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	done := 0
	for done < len(p) {
		at := off + int64(done)
		if at >= r.size {
			return done, io.EOF
		}
		data, err := r.block(at / blockSize)
		if err != nil {
			return done, err
		}
		done += copy(p[done:], data[at%blockSize:])
	}
	return done, nil
}

func (r *Remote) block(n int64) ([]byte, error) {
	if el, ok := r.blocks[n]; ok {
		r.order.MoveToFront(el)
		return el.Value.(block).data, nil
	}
	if n == r.next {
		r.ahead = min(r.ahead*2, maxAhead)
	} else {
		r.ahead = 1
	}
	last := (r.size - 1) / blockSize
	count := min(r.ahead, last-n+1)
	from, to := n*blockSize, min((n+count)*blockSize, r.size)-1
	raw, err := r.fetch(r.ctx, from, to)
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != to-from+1 {
		return nil, io.ErrUnexpectedEOF
	}
	r.next = n + count
	for i := count - 1; i >= 0; i-- {
		end := min((i+1)*blockSize, int64(len(raw)))
		r.keep(block{n: n + i, data: raw[i*blockSize : end : end]})
	}
	return r.blocks[n].Value.(block).data, nil
}

func (r *Remote) keep(b block) {
	if el, ok := r.blocks[b.n]; ok {
		r.order.Remove(el)
	}
	r.blocks[b.n] = r.order.PushFront(b)
	for r.order.Len() > maxBlocks {
		el := r.order.Back()
		delete(r.blocks, el.Value.(block).n)
		r.order.Remove(el)
	}
}

type inMemory struct{ *bytes.Reader }

func (inMemory) Close() error { return nil }

// Bytes returns a File over content that is already in memory.
func Bytes(raw []byte) File { return inMemory{bytes.NewReader(raw)} }

type spooled struct {
	*os.File
	size    int64
	removed bool
}

func (s *spooled) Size() int64 { return s.size }

func (s *spooled) Close() error {
	err := s.File.Close()
	if s.removed {
		return err
	}
	return errors.Join(err, os.Remove(s.Name()))
}

// Spool copies at most limit bytes of r to a private temporary file; longer content is ErrTooLarge. Close frees the file, and where the system
// can remove an open file so does the end of the process.
func Spool(r io.Reader, limit int64) (File, error) {
	f, err := os.CreateTemp("", "mitoshi-archive-*")
	if err != nil {
		return nil, err
	}
	s := &spooled{File: f, removed: os.Remove(f.Name()) == nil}
	s.size, err = io.Copy(f, io.LimitReader(r, limit+1))
	if err == nil && s.size > limit {
		err = ErrTooLarge
	}
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}
