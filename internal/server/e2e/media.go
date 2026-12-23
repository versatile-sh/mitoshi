package e2e

import (
	"bytes"
	"cmp"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/flight"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	maxImage     = 10 << 20
	maxMedia     = 100 << 20
	maxContainer = 1 << 30
	cacheBytes   = 256 << 20
	mediaSlots   = 3
	sniffLen     = 16

	extractTimeout = 3 * time.Minute
	staleDir       = 24 * time.Hour
	dirPrefix      = "mitoshi-media-"
)

// The reasons a media item cannot be served.
var (
	ErrNoMedia       = errors.New("e2e: no such media")
	ErrMediaDisabled = errors.New("e2e: media is turned off")
	ErrMediaExpired  = errors.New("e2e: the artifact expired")
	ErrMediaTooLarge = errors.New("e2e: the media is too large")

	errPressure = errors.New("e2e: the media cache is under pressure")
)

// MediaFile is one media item extracted to a private file; ContentType is what its bytes say, never what the report claims. The caller closes File.
type MediaFile struct {
	File        *os.File
	ContentType string
	Inline      bool
	Kind        string
}

func mediaLimit(kind string) int64 {
	if kind == model.E2EMediaImage {
		return maxImage
	}
	return maxMedia
}

func (s *Service) refusal(m model.E2EMedia) string {
	switch {
	case s.cfg.Media != nil && !s.cfg.Media():
		return model.E2EMediaDisabled
	case m.ExpiresAt != nil && !s.cfg.Now().Before(*m.ExpiresAt):
		return model.E2EMediaExpired
	case m.SizeBytes > mediaLimit(m.Kind):
		return model.E2EMediaTooLarge
	}
	return ""
}

func refused(reason string) error {
	switch reason {
	case model.E2EMediaDisabled:
		return ErrMediaDisabled
	case model.E2EMediaExpired:
		return ErrMediaExpired
	case model.E2EMediaTooLarge:
		return ErrMediaTooLarge
	}
	return nil
}

func unopened(err error) error {
	switch {
	case errors.Is(err, zipfetch.ErrTooLarge):
		return ErrMediaTooLarge
	case errors.Is(err, zipfetch.ErrNotFound):
		return ErrNoMedia
	}
	return err
}

func (s *Service) item(ctx context.Context, run model.Run, id string) (model.E2EMedia, model.E2ESource, error) {
	rec, err := s.load(ctx, run)
	if err != nil {
		return model.E2EMedia{}, nil, err
	}
	var m model.E2EMedia
	ok := false
	if rec != nil {
		m, ok = rec.FindMedia(id)
	} else {
		m, ok, err = s.store.E2EMedia(ctx, run.RunRef, id)
	}
	if err != nil {
		return model.E2EMedia{}, nil, err
	}
	src := s.source(run.Repo)
	if !ok || src == nil || !m.Available || m.Loc.ArtifactID <= 0 {
		if ok && m.Reason == model.E2EMediaExpired {
			return model.E2EMedia{}, nil, ErrMediaExpired
		}
		return model.E2EMedia{}, nil, ErrNoMedia
	}
	return m, src, nil
}

// Media opens one media item of a run by its id, which only the stored index of that run resolves.
func (s *Service) Media(ctx context.Context, run model.Run, id string) (MediaFile, error) {
	m, src, err := s.item(ctx, run, id)
	if err == nil {
		err = refused(s.refusal(m))
	}
	if err != nil {
		return MediaFile{}, err
	}
	f, err := s.media.open(ctx, src, run.Repo, m)
	if err != nil {
		return MediaFile{}, unopened(err)
	}
	head := make([]byte, sniffLen)
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		_ = f.Close()
		return MediaFile{}, err
	}
	out := MediaFile{File: f, ContentType: sniff(head[:n]), Kind: m.Kind}
	out.Inline = out.ContentType != ""
	if !out.Inline {
		out.ContentType = "application/octet-stream"
	}
	return out, nil
}

func sniff(head []byte) string {
	is := func(off int, magic string) bool {
		return len(head) >= off+len(magic) && bytes.Equal(head[off:off+len(magic)], []byte(magic))
	}
	switch {
	case is(0, "\x89PNG\r\n\x1a\n"):
		return "image/png"
	case is(0, "\xff\xd8\xff"):
		return "image/jpeg"
	case is(0, "GIF87a"), is(0, "GIF89a"):
		return "image/gif"
	case is(0, "RIFF") && is(8, "WEBP"):
		return "image/webp"
	case is(0, "\x1a\x45\xdf\xa3"):
		return "video/webm"
	case is(4, "ftyp"):
		return "video/mp4"
	}
	return ""
}

type mediaItem struct {
	key  string
	path string
	size int64
}

type mediaCache struct {
	parent string
	budget int64
	slots  chan struct{}
	flight flight.Group[struct{}]

	mu    sync.Mutex
	dir   string
	used  int64
	order *list.List
	items map[string]*list.Element
}

func newMediaCache(parent string) *mediaCache {
	return &mediaCache{parent: cmp.Or(parent, os.TempDir()), budget: cacheBytes, slots: make(chan struct{}, mediaSlots), order: list.New(), items: map[string]*list.Element{}}
}

func (c *mediaCache) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dir != "" {
		_ = os.RemoveAll(c.dir)
	}
	c.dir, c.used = "", 0
	c.order.Init()
	clear(c.items)
}

func (c *mediaCache) held(key string) *os.File {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok {
		return nil
	}
	f, err := os.Open(e.Value.(mediaItem).path)
	if err != nil {
		c.drop(e)
		return nil
	}
	c.order.MoveToFront(e)
	return f
}

func (c *mediaCache) drop(e *list.Element) {
	it := e.Value.(mediaItem)
	_ = os.Remove(it.path)
	c.used -= it.size
	delete(c.items, it.key)
	c.order.Remove(e)
}

func (c *mediaCache) temp() (*os.File, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dir != "" {
		if f, err := os.CreateTemp(c.dir, "part-"); !errors.Is(err, fs.ErrNotExist) {
			return f, err
		}
	}
	if err := os.MkdirAll(c.parent, 0o700); err != nil {
		return nil, err
	}
	c.sweep()
	dir, err := os.MkdirTemp(c.parent, dirPrefix)
	if err != nil {
		return nil, err
	}
	c.dir = dir
	return os.CreateTemp(c.dir, "part-")
}

func (c *mediaCache) sweep() {
	entries, err := os.ReadDir(c.parent)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), dirPrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > staleDir {
			_ = os.RemoveAll(filepath.Join(c.parent, e.Name()))
		}
	}
}

func (c *mediaCache) save(key string, r io.Reader, limit int64) error {
	f, err := c.temp()
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = zipfetch.ErrTooLarge
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	final := filepath.Join(c.dir, key)
	if err == nil {
		err = os.Rename(f.Name(), final)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	if e, ok := c.items[key]; ok {
		c.used -= e.Value.(mediaItem).size
		c.order.Remove(e)
	}
	c.items[key] = c.order.PushFront(mediaItem{key: key, path: final, size: n})
	c.used += n
	c.trim(c.budget, 1)
	return nil
}

func (c *mediaCache) trim(size int64, items int) {
	for c.used > size && c.order.Len() > items {
		c.drop(c.order.Back())
	}
}

func (c *mediaCache) withRoom(ctx context.Context, build func(context.Context) error) error {
	err := build(ctx)
	for _, percent := range []int64{50, 0} {
		if !errors.Is(err, syscall.ENOSPC) {
			break
		}
		c.mu.Lock()
		c.trim(c.used*percent/100, 0)
		c.mu.Unlock()
		err = build(ctx)
	}
	return err
}

func cacheKey(repo string, artifact int64, names ...string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%q %d %q", repo, artifact, names))
	return hex.EncodeToString(sum[:])
}

func (c *mediaCache) fetch(ctx context.Context, key string, build func(context.Context) error) (*os.File, error) {
	for range 2 {
		if f := c.held(key); f != nil {
			return f, nil
		}
		if ahead.Miss(ctx) {
			return nil, ahead.ErrNotHeld
		}
		_, err := c.flight.Do(ctx, key, func() (struct{}, error) {
			own, cancel := context.WithTimeout(context.WithoutCancel(ctx), extractTimeout)
			defer cancel()
			return struct{}{}, c.withRoom(own, build)
		})
		if err != nil {
			return nil, err
		}
	}
	if f := c.held(key); f != nil {
		return f, nil
	}
	return nil, errPressure
}

func (c *mediaCache) open(ctx context.Context, src model.E2ESource, repo string, m model.E2EMedia) (*os.File, error) {
	return c.unpack(ctx, src, repo, m.Loc, mediaLimit(m.Kind))
}

func (c *mediaCache) unpack(ctx context.Context, src model.E2ESource, repo string, loc model.E2EMediaLoc, limit int64) (*os.File, error) {
	container, key := cacheKey(repo, loc.ArtifactID, loc.Entry), cacheKey(repo, loc.ArtifactID, loc.Entry, loc.Inner)
	return c.fetch(ctx, key, func(ctx context.Context) error {
		if loc.Inner == "" {
			return c.fromArtifact(ctx, src, repo, loc, key, limit)
		}
		f, err := c.fetch(ctx, container, func(ctx context.Context) error {
			return c.fromArtifact(ctx, src, repo, loc, container, maxContainer)
		})
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		return c.working(ctx, func() error { return c.member(sized{f, info.Size()}, loc.Inner, key, limit) })
	})
}

func (c *mediaCache) working(ctx context.Context, do func() error) error {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
		return do()
	case <-ctx.Done():
		return ctx.Err()
	}
}

type sized struct {
	*os.File
	size int64
}

func (s sized) Size() int64 { return s.size }

func (c *mediaCache) fromArtifact(ctx context.Context, src model.E2ESource, repo string, loc model.E2EMediaLoc, key string, limit int64) error {
	return c.working(ctx, func() error {
		f, err := src.OpenArtifact(ctx, repo, loc.ArtifactID, loc.ArtifactSize)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		return c.member(f, loc.Entry, key, limit)
	})
}

func (c *mediaCache) member(f zipfetch.File, name, key string, limit int64) error {
	x, err := zipfetch.NewIndex(f)
	if err != nil {
		return err
	}
	rc, err := x.Open(name, limit)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	return c.save(key, rc, limit)
}
