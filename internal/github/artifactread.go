package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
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
	// MaxE2EArtifact is the largest artifact read for browser test reports and media.
	MaxE2EArtifact = 1 << 30

	storageTimeout = 5 * time.Minute
	signedURLTTL   = 45 * time.Second
	maxSignedURLs  = 256
)

type (
	noFollowKey    struct{}
	storageHostKey struct{}
)

var errStorage = errors.New("github: artifact storage request failed")

func followRedirect(req *http.Request, via []*http.Request) error {
	if req.Context().Value(noFollowKey{}) != nil {
		return http.ErrUseLastResponse
	}
	if len(via) >= 10 {
		return errors.New("github: too many redirects")
	}
	return nil
}

type signedURL struct {
	url string
	at  time.Time
}

type storage struct {
	c    *Client
	hc   *http.Client
	asks flight.Group[string]

	mu   sync.Mutex
	urls map[string]signedURL
}

func newStorage(c *Client) *storage {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = dialPublic
	t.ResponseHeaderTimeout = 30 * time.Second
	return &storage{c: c, urls: map[string]signedURL{}, hc: &http.Client{
		Timeout: storageTimeout, Transport: t,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func dialPublic(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	host, _, err := net.SplitHostPort(addr)
	if want, ok := ctx.Value(storageHostKey{}).(string); err == nil && ok && strings.EqualFold(host, want) {
		d.Control = refusePrivate
	}
	return d.DialContext(ctx, network, addr)
}

func refusePrivate(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return errStorage
	}
	ip := ap.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || sharedSpace.Contains(ip) {
		return errStorage
	}
	return nil
}

var sharedSpace = netip.MustParsePrefix("100.64.0.0/10")

func (s *storage) signed(ctx context.Context, path string, refresh bool) (string, error) {
	s.mu.Lock()
	e, ok := s.urls[path]
	s.mu.Unlock()
	if ok && !refresh && s.c.now().Sub(e.at) < signedURLTTL {
		return e.url, nil
	}
	return together(ctx, &s.asks, path, func() (string, error) { return s.ask(ctx, path) })
}

func (s *storage) ask(ctx context.Context, path string) (string, error) {
	u, err := s.c.resolve(path)
	if err != nil {
		return "", err
	}
	resp, err := s.c.do(context.WithValue(ctx, noFollowKey{}, true), http.MethodGet, u, nil, "")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	s.c.read(u, ReadBilled)
	loc := resp.Header.Get("Location")
	if resp.StatusCode < 300 || resp.StatusCode > 399 || loc == "" {
		if resp.StatusCode < 300 {
			return "", errStorage
		}
		return "", s.c.failure(resp)
	}
	parsed, err := url.Parse(loc)
	if err != nil || parsed.Host == "" || parsed.User != nil || (parsed.Scheme != "https" && !s.c.sameHost(loc)) {
		return "", errStorage
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.urls) >= maxSignedURLs {
		clear(s.urls)
	}
	s.urls[path] = signedURL{loc, s.c.now()}
	return loc, nil
}

func (s *storage) get(ctx context.Context, path, span string) (*http.Response, error) {
	if ahead.Miss(ctx) {
		return nil, ahead.ErrNotHeld
	}
	for try := range 2 {
		raw, err := s.signed(ctx, path, try > 0)
		if err != nil {
			return nil, err
		}
		if s.c.base == defaultAPI {
			if u, err := url.Parse(raw); err == nil {
				ctx = context.WithValue(ctx, storageHostKey{}, u.Hostname())
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, errStorage
		}
		req.Header.Set("User-Agent", "mitoshi")
		req.Header.Set("Accept-Encoding", "identity")
		if span != "" {
			req.Header.Set("Range", span)
		}
		resp, err := s.hc.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errStorage
		}
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent {
			return resp, nil
		}
		_ = resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusForbidden, http.StatusUnauthorized, http.StatusBadRequest:
			continue
		case http.StatusNotFound, http.StatusGone:
			return nil, &APIError{Status: http.StatusGone, Message: "artifact content is gone"}
		}
		return nil, errStorage
	}
	return nil, errStorage
}

func (s *storage) fetch(path string, size int64) zipfetch.Fetch {
	return func(ctx context.Context, from, to int64) ([]byte, error) {
		resp, err := s.get(ctx, path, "bytes="+strconv.FormatInt(from, 10)+"-"+strconv.FormatInt(to, 10))
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusPartialContent || resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", from, to, size) {
			return nil, zipfetch.ErrNoRange
		}
		buf := make([]byte, to-from+1)
		if _, err := io.ReadFull(resp.Body, buf); err != nil {
			return nil, errStorage
		}
		return buf, nil
	}
}

func (s *storage) open(ctx context.Context, path string, size int64) (zipfetch.File, error) {
	if size > MaxE2EArtifact {
		return nil, zipfetch.ErrTooLarge
	}
	if size > 0 {
		r := zipfetch.NewRemote(ctx, size, s.fetch(path, size))
		_, err := r.ReadAt(make([]byte, 1), 0)
		if err == nil {
			return r, nil
		}
		if !errors.Is(err, zipfetch.ErrNoRange) {
			return nil, err
		}
	}
	return s.spool(ctx, path, MaxE2EArtifact)
}

func (s *storage) spool(ctx context.Context, path string, limit int64) (zipfetch.File, error) {
	resp, err := s.get(ctx, path, "")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return zipfetch.Spool(resp.Body, limit)
}

// OpenArtifact opens an artifact of repo for ranged reads; the caller closes it.
func (d *DiagSource) OpenArtifact(ctx context.Context, repo string, artifactID, size int64) (model.ArtifactFile, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	if artifactID <= 0 {
		return nil, &APIError{Status: http.StatusNotFound, Message: "Not Found"}
	}
	return d.store.open(ctx, artifactPath(base, artifactID), size)
}

func artifactPath(base string, id int64) string {
	return base + "/actions/artifacts/" + strconv.FormatInt(id, 10) + "/zip"
}
