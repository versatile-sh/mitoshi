package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Result labels of mitoshi_blob_ops_total.
const (
	ResultOK       = "ok"
	ResultNotFound = "not_found"
	ResultError    = "error"
)

// Meter receives one observation per store operation and the bytes moved.
type Meter interface {
	Op(op, result string)
	Bytes(dir string, n int64)
}

type opKey struct{ op, result string }

// Counters is a Meter that renders mitoshi_blob_ops_total and mitoshi_blob_bytes_total in the Prometheus text format.
type Counters struct {
	mu  sync.Mutex
	ops map[opKey]uint64
	in  atomic.Int64
	out atomic.Int64
}

// NewCounters returns empty counters.
func NewCounters() *Counters { return &Counters{ops: map[opKey]uint64{}} }

// Op counts one operation.
func (c *Counters) Op(op, result string) {
	c.mu.Lock()
	c.ops[opKey{op, result}]++
	c.mu.Unlock()
}

// Bytes adds n to the "in" (written to the store) or "out" (read from it) total.
func (c *Counters) Bytes(dir string, n int64) {
	if dir == "in" {
		c.in.Add(n)
		return
	}
	c.out.Add(n)
}

// WriteProm writes both metric families.
func (c *Counters) WriteProm(w io.Writer) {
	c.mu.Lock()
	keys := make([]opKey, 0, len(c.ops))
	for k := range c.ops {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].op != keys[j].op {
			return keys[i].op < keys[j].op
		}
		return keys[i].result < keys[j].result
	})
	fmt.Fprintln(w, "# HELP mitoshi_blob_ops_total Blob store operations by operation and result.")
	fmt.Fprintln(w, "# TYPE mitoshi_blob_ops_total counter")
	for _, k := range keys {
		fmt.Fprintf(w, "mitoshi_blob_ops_total{op=%q,result=%q} %d\n", k.op, k.result, c.ops[k])
	}
	c.mu.Unlock()
	fmt.Fprintln(w, "# HELP mitoshi_blob_bytes_total Bytes moved to (in) and from (out) the blob store.")
	fmt.Fprintln(w, "# TYPE mitoshi_blob_bytes_total counter")
	fmt.Fprintf(w, "mitoshi_blob_bytes_total{dir=\"in\"} %d\n", c.in.Load())
	fmt.Fprintf(w, "mitoshi_blob_bytes_total{dir=\"out\"} %d\n", c.out.Load())
}

type metered struct {
	inner Store
	m     Meter
}

// Metered wraps s so every operation and byte count reaches m.
func Metered(s Store, m Meter) Store { return &metered{inner: s, m: m} }

func resultOf(err error) string {
	switch {
	case err == nil:
		return ResultOK
	case errors.Is(err, ErrNotFound):
		return ResultNotFound
	}
	return ResultError
}

type countReader struct {
	io.Reader
	n  int64
	fn func(int64)
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *countReader) flush() { c.fn(c.n) }

type countReadCloser struct {
	io.ReadCloser
	m Meter
}

func (c countReadCloser) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if n > 0 {
		c.m.Bytes("out", int64(n))
	}
	return n, err
}

func (s *metered) Put(ctx context.Context, key string, r io.Reader, opt PutOptions) (Info, error) {
	cr := &countReader{Reader: r, fn: func(n int64) { s.m.Bytes("in", n) }}
	info, err := s.inner.Put(ctx, key, cr, opt)
	if err == nil {
		cr.flush()
	}
	s.m.Op("put", resultOf(err))
	return info, err
}

func (s *metered) Get(ctx context.Context, key string, rg Range) (io.ReadCloser, Info, error) {
	rc, info, err := s.inner.Get(ctx, key, rg)
	s.m.Op("get", resultOf(err))
	if err != nil {
		return nil, info, err
	}
	return countReadCloser{ReadCloser: rc, m: s.m}, info, nil
}

func (s *metered) Head(ctx context.Context, key string) (Info, error) {
	info, err := s.inner.Head(ctx, key)
	s.m.Op("head", resultOf(err))
	return info, err
}

func (s *metered) Delete(ctx context.Context, key string) error {
	err := s.inner.Delete(ctx, key)
	s.m.Op("delete", resultOf(err))
	return err
}

func (s *metered) List(ctx context.Context, prefix string) iter.Seq2[Info, error] {
	return func(yield func(Info, error) bool) {
		var failed error
		for info, err := range s.inner.List(ctx, prefix) {
			if err != nil {
				failed = err
			}
			if !yield(info, err) {
				break
			}
		}
		s.m.Op("list", resultOf(failed))
	}
}

func (s *metered) Presign(ctx context.Context, key string, ttl time.Duration, opt PresignOptions) (string, error) {
	u, err := s.inner.Presign(ctx, key, ttl, opt)
	s.m.Op("presign", resultOf(err))
	return u, err
}
