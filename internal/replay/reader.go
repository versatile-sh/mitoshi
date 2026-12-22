package replay

import (
	"bytes"
	"cmp"
	"container/list"
	"context"
	"errors"
	"io"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	maxFrame      = 10 << 20
	maxSource     = 2 << 20
	keptContents  = 8 << 20
	keptTrees     = 16 << 20
	recordingMark = `{"type":"replay"`
)

// Options says where the private file of a reader goes, and which spec file the test is in, so source paths can be shown from its root.
type Options struct {
	Dir  string
	Spec string
}

// Reader holds one replay open: the model is in memory, and a page, a picture or a source file is read when it is asked for. It is safe for concurrent use.
type Reader struct {
	replay *Replay
	file   *watched
	kept   *keeper
	body   body

	mu     sync.Mutex
	closed bool
}

type watched struct {
	zipfetch.File
	fault error
}

func (w *watched) ReadAt(p []byte, off int64) (int, error) {
	n, err := w.File.ReadAt(p, off)
	if err != nil && !errors.Is(err, io.EOF) {
		w.fault = err
	}
	return n, err
}

type body interface {
	page(n int) ([]byte, error)
	frame(n int) ([]byte, error)
	source(n int) ([]byte, error)
}

// Open reads the events of a trace or a recording and takes f over; Close frees both. ctx bounds this call only.
func Open(ctx context.Context, f zipfetch.File, opt Options) (*Reader, error) {
	r, err := open(ctx, f, opt)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return r, nil
}

func open(ctx context.Context, f zipfetch.File, opt Options) (*Reader, error) {
	head := make([]byte, 4<<10)
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	head = head[:n]
	kept, err := newKeeper(opt.Dir)
	if err != nil {
		return nil, err
	}
	r := &Reader{file: &watched{File: f}, kept: kept}
	switch {
	case zipfetch.IsZip(head):
		r.replay, r.body, err = openTrace(ctx, r.file, kept, opt)
	case bytes.HasPrefix(head, []byte(recordingMark)):
		r.replay, r.body, err = openRecording(ctx, r.file, kept, opt)
	default:
		err = ErrUnknown
	}
	if err = cmp.Or(r.file.fault, err); err != nil {
		kept.close()
		return nil, err
	}
	r.replay.fill()
	return r, nil
}

func (r *Replay) fill() {
	r.Steps, r.Pages, r.Frames, r.Console = filled(r.Steps), filled(r.Pages), filled(r.Frames), filled(r.Console)
	r.Requests, r.Files, r.Errors, r.Missing, r.Cut = filled(r.Requests), filled(r.Files), filled(r.Errors), filled(r.Missing), filled(r.Cut)
}

func filled[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// Replay is what the file says; the caller must not change it.
func (r *Reader) Replay() *Replay { return r.replay }

// Page returns page n, counted from 1, as one HTML document that carries its styles and pictures and can neither run nor load anything.
func (r *Reader) Page(n int) ([]byte, error) {
	return r.part(n, len(r.replay.Pages), r.body.page)
}

// Frame returns picture n of the screen, counted from 1, and the type its bytes say it has.
func (r *Reader) Frame(n int) (raw []byte, contentType string, err error) {
	raw, err = r.part(n, len(r.replay.Frames), r.body.frame)
	if err != nil {
		return nil, "", err
	}
	switch kind := pictureKind(raw); kind {
	case "image/jpeg", "image/png", "image/webp":
		return raw, kind, nil
	}
	return nil, "", ErrNotFound
}

// Source returns the text of source file n, counted from 1.
func (r *Reader) Source(n int) (string, error) {
	raw, err := r.part(n, len(r.replay.Files), r.body.source)
	if err != nil {
		return "", err
	}
	return cleanText(string(raw), maxSource, true), nil
}

func (r *Reader) part(n, count int, read func(int) ([]byte, error)) ([]byte, error) {
	if n < 1 || n > count {
		return nil, ErrNotFound
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, ErrNotFound
	}
	r.file.fault = nil
	raw, err := read(n)
	if err = cmp.Or(r.file.fault, err); err != nil {
		return nil, err
	}
	return raw, nil
}

// Close frees the file and everything read from it.
func (r *Reader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	r.kept.close()
	return r.file.Close()
}

type recentItem[K comparable, V any] struct {
	key   K
	value V
	size  int
}

type recent[K comparable, V any] struct {
	limit, used int
	order       *list.List
	items       map[K]*list.Element
}

func newRecent[K comparable, V any](limit int) *recent[K, V] {
	return &recent[K, V]{limit: limit, order: list.New(), items: map[K]*list.Element{}}
}

func (c *recent[K, V]) get(key K) (V, bool) {
	e, ok := c.items[key]
	if !ok {
		var none V
		return none, false
	}
	c.order.MoveToFront(e)
	return e.Value.(recentItem[K, V]).value, true
}

func (c *recent[K, V]) put(key K, value V, size int) {
	c.items[key] = c.order.PushFront(recentItem[K, V]{key, value, size})
	for c.used += size; c.used > c.limit && c.order.Len() > 1; {
		last := c.order.Remove(c.order.Back()).(recentItem[K, V])
		delete(c.items, last.key)
		c.used -= last.size
	}
}
