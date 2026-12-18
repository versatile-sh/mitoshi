package store

import (
	"context"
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
