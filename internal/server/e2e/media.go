package e2e

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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

// Media opens one media item of a run by its id, which only the stored index of that run resolves.
func (s *Service) Media(ctx context.Context, run model.Run, id string) (MediaFile, error) {
	rec, err := s.load(ctx, run)
	if err != nil {
		return MediaFile{}, err
	}
	var m model.E2EMedia
	ok := false
	if rec != nil {
		m, ok = rec.FindMedia(id)
	} else {
		m, ok, err = s.store.E2EMedia(ctx, run.RunRef, id)
	}
	if err != nil {
		return MediaFile{}, err
	}
	src := s.source(run.Repo)
	if !ok || src == nil || !m.Available || m.Loc.ArtifactID <= 0 {
		if ok && m.Reason == model.E2EMediaExpired {
			return MediaFile{}, ErrMediaExpired
		}
		return MediaFile{}, ErrNoMedia
	}
	switch s.refusal(m) {
	case model.E2EMediaDisabled:
		return MediaFile{}, ErrMediaDisabled
	case model.E2EMediaExpired:
		return MediaFile{}, ErrMediaExpired
	case model.E2EMediaTooLarge:
		return MediaFile{}, ErrMediaTooLarge
	}
	f, err := s.media.open(ctx, src, run.Repo, m)
	if err != nil {
		if errors.Is(err, zipfetch.ErrTooLarge) {
			err = ErrMediaTooLarge
		}
		if errors.Is(err, zipfetch.ErrNotFound) {
			err = ErrNoMedia
		}
		return MediaFile{}, err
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

// sniff names the type of the few formats that may be shown in the page, empty for everything else.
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

// mediaCache keeps extracted files in a private directory, least recently used first out; names are hashes, never names from an artifact.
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
	return &mediaCache{parent: parent, budget: cacheBytes, slots: make(chan struct{}, mediaSlots), order: list.New(), items: map[string]*list.Element{}}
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
	if c.dir == "" {
		if c.parent != "" {
			if err := os.MkdirAll(c.parent, 0o700); err != nil {
				return nil, err
			}
			c.sweep()
		}
		dir, err := os.MkdirTemp(c.parent, dirPrefix)
		if err != nil {
			return nil, err
		}
		c.dir = dir
	}
	return os.CreateTemp(c.dir, "part-")
}

// sweep removes what a process that did not end cleanly left in the directory this cache owns.
func (c *mediaCache) sweep() {
	entries, err := os.ReadDir(c.parent)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && e.IsDir() && strings.HasPrefix(e.Name(), dirPrefix) && time.Since(info.ModTime()) > staleDir {
			_ = os.RemoveAll(filepath.Join(c.parent, e.Name()))
		}
	}
}

// save writes at most limit bytes of r under key and makes room by dropping the least recently used files.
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
	for c.used > c.budget && c.order.Len() > 1 {
		c.drop(c.order.Back())
	}
	return nil
}

func cacheKey(repo string, artifact int64, names ...string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%q %d %q", repo, artifact, names))
	return hex.EncodeToString(sum[:])
}

func (c *mediaCache) open(ctx context.Context, src model.E2ESource, repo string, m model.E2EMedia) (*os.File, error) {
	key := cacheKey(repo, m.Loc.ArtifactID, m.Loc.Entry, m.Loc.Inner)
	for range 2 {
		if f := c.held(key); f != nil {
			return f, nil
		}
		_, err := c.flight.Do(ctx, key, func() (struct{}, error) {
			own, cancel := context.WithTimeout(context.WithoutCancel(ctx), extractTimeout)
			defer cancel()
			return struct{}{}, c.extract(own, src, repo, m, key)
		})
		if err != nil {
			return nil, err
		}
	}
	if f := c.held(key); f != nil {
		return f, nil
	}
	return nil, errors.New("e2e: the media cache is under pressure")
}

func (c *mediaCache) extract(ctx context.Context, src model.E2ESource, repo string, m model.E2EMedia, key string) error {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	limit := mediaLimit(m.Kind)
	if m.Loc.Inner == "" {
		return c.fromArtifact(ctx, src, repo, m.Loc, key, limit)
	}
	outer := cacheKey(repo, m.Loc.ArtifactID, m.Loc.Entry)
	f := c.held(outer)
	if f == nil {
		loc := m.Loc
		loc.Inner = ""
		if err := c.fromArtifact(ctx, src, repo, loc, outer, maxContainer); err != nil {
			return err
		}
		if f = c.held(outer); f == nil {
			return errors.New("e2e: the media cache is under pressure")
		}
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	return c.member(sized{f, info.Size()}, m.Loc.Inner, key, limit)
}

type sized struct {
	*os.File
	size int64
}

func (s sized) Size() int64 { return s.size }

func (c *mediaCache) fromArtifact(ctx context.Context, src model.E2ESource, repo string, loc model.E2EMediaLoc, key string, limit int64) error {
	f, err := src.OpenArtifact(ctx, repo, loc.ArtifactID, loc.ArtifactSize)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return c.member(f, loc.Entry, key, limit)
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
