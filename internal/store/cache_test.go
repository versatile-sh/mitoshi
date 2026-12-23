package store

import (
	"context"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestCacheRoundTripAndRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	in := model.CacheEntry{ETag: `"v1"`, Next: "n", Immutable: true, Body: []byte(`{"a":1}`), At: time.Unix(10, 0).UTC()}
	for _, dsn := range []string{"memory", "file:" + dir} {
		s, err := Open(dsn)
		must(t, err)
		c := s.(model.Cache)
		if _, ok, err := c.GetCache(ctx, "http", "k"); err != nil || ok {
			t.Fatalf("%s: miss expected, got ok=%v err=%v", dsn, ok, err)
		}
		must(t, c.PutCache(ctx, "http", "k", in))
		got, ok, err := c.GetCache(ctx, "http", "k")
		if err != nil || !ok || got.ETag != in.ETag || got.Next != in.Next || !got.Immutable || string(got.Body) != string(in.Body) || !got.At.Equal(in.At) {
			t.Fatalf("%s: got %+v ok=%v err=%v", dsn, got, ok, err)
		}
		must(t, s.Close())
	}
	s, err := Open("file:" + dir)
	must(t, err)
	defer func() { _ = s.Close() }()
	if got, ok, _ := s.(model.Cache).GetCache(ctx, "http", "k"); !ok || string(got.Body) != string(in.Body) {
		t.Fatalf("entry lost across reopen: %+v ok=%v", got, ok)
	}
}

func TestCacheRejectsInvalidKind(t *testing.T) {
	s, err := Open("memory")
	must(t, err)
	if err := s.(model.Cache).PutCache(context.Background(), "../x", "k", model.CacheEntry{}); err == nil {
		t.Fatal("invalid kind accepted")
	}
}

func TestPruneCacheKeepsTheNewestWithinTheBudget(t *testing.T) {
	ctx := context.Background()
	for _, dsn := range []string{"memory", "file:" + t.TempDir()} {
		s, err := Open(dsn)
		must(t, err)
		c := s.(model.Cache)
		if _, err := s.(model.CachePruner).PruneCache(ctx, "../x", 0); err == nil {
			t.Fatalf("%s: invalid kind accepted", dsn)
		}
		for i, key := range []string{"old", "mid", "new"} {
			must(t, c.PutCache(ctx, "http", key, model.CacheEntry{Body: noise(100), At: time.Unix(int64(100+i), 0).UTC()}))
			time.Sleep(20 * time.Millisecond)
		}
		removed, err := s.(model.CachePruner).PruneCache(ctx, "", 250)
		must(t, err)
		if removed == 0 {
			t.Fatalf("%s: nothing pruned", dsn)
		}
		if _, ok, _ := c.GetCache(ctx, "http", "new"); !ok {
			t.Fatalf("%s: newest entry was pruned", dsn)
		}
		if _, ok, _ := c.GetCache(ctx, "http", "old"); ok {
			t.Fatalf("%s: oldest entry survived", dsn)
		}
		must(t, s.Close())
	}
}

func noise(size int) []byte {
	body := make([]byte, size)
	_, _ = rand.NewChaCha8([32]byte{1}).Read(body)
	return body
}

func putAged(t *testing.T, s model.Store, kind, key string, size int, at time.Time) {
	t.Helper()
	must(t, s.(model.Cache).PutCache(t.Context(), kind, key, model.CacheEntry{Body: noise(size), At: at}))
	if f, ok := s.(*fileStore); ok {
		path, err := f.cachePath(kind, key)
		must(t, err)
		must(t, os.Chtimes(path+packedCacheExt, at, at))
	}
}

func testTrimsOneKindAlone(t *testing.T, s model.Store) {
	t.Helper()
	const size = 10_000
	logs, answers := "log-"+freshOwner(), "http-"+freshOwner()
	putAged(t, s, answers, "page", size, base)
	for i, key := range []string{"old", "mid", "new"} {
		putAged(t, s, logs, key, size, base.Add(time.Duration(i+1)*time.Hour))
	}
	kept := func() (keys []string) {
		for _, slot := range [][2]string{{answers, "page"}, {logs, "old"}, {logs, "mid"}, {logs, "new"}} {
			_, ok, err := s.(model.Cache).GetCache(t.Context(), slot[0], slot[1])
			must(t, err)
			if ok {
				keys = append(keys, slot[1])
			}
		}
		return keys
	}
	for _, step := range []struct {
		kind    string
		budget  int64
		removed int
		kept    []string
	}{
		{logs, 100 * size, 0, []string{"page", "old", "mid", "new"}},
		{logs, 3*size - size/5, 1, []string{"page", "mid", "new"}},
		{answers, 3*size - size/5, 0, []string{"page", "mid", "new"}},
	} {
		n, err := s.(model.CachePruner).PruneCache(t.Context(), step.kind, step.budget)
		must(t, err)
		if got := kept(); n != step.removed || !slices.Equal(got, step.kept) {
			t.Fatalf("trimming to %d bytes removed %d and kept %v, want %d and %v", step.budget, n, got, step.removed, step.kept)
		}
	}
}

func TestPruneCacheTrimsOneKindAlone(t *testing.T) {
	for name, dsn := range map[string]string{"memory": "memory", "file": "file:" + t.TempDir()} {
		t.Run(name, func(t *testing.T) { testTrimsOneKindAlone(t, mustOpen(t, dsn)) })
	}
	t.Run("postgres", func(t *testing.T) { testTrimsOneKindAlone(t, openAppRoleStore(t)) })
}
