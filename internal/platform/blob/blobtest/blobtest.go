// Package blobtest is the contract test suite every blob.Store adapter must pass.
package blobtest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/blob"
)

const largeObject = 6 << 20

func randomPrefix(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "t/contract" + hex.EncodeToString(b) + "/"
}

func put(t *testing.T, s blob.Store, key string, data []byte) blob.Info {
	t.Helper()
	info, err := s.Put(context.Background(), key, bytes.NewReader(data), blob.PutOptions{ContentType: "application/octet-stream"})
	if err != nil {
		t.Fatalf("Put %s: %v", key, err)
	}
	if info.Size != int64(len(data)) {
		t.Fatalf("Put %s: size %d, want %d", key, info.Size, len(data))
	}
	return info
}

func read(t *testing.T, s blob.Store, key string, rg blob.Range) ([]byte, blob.Info) {
	t.Helper()
	rc, info, err := s.Get(context.Background(), key, rg)
	if err != nil {
		t.Fatalf("Get %s %+v: %v", key, rg, err)
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return b, info
}

func keys(t *testing.T, s blob.Store, prefix string) []string {
	t.Helper()
	var out []string
	for info, err := range s.List(context.Background(), prefix) {
		if err != nil {
			t.Fatalf("List %q: %v", prefix, err)
		}
		out = append(out, info.Key)
	}
	slices.Sort(out)
	return out
}

// Run runs the contract against stores returned by newStore; each subtest uses its own random key prefix and removes what it wrote.
func Run(t *testing.T, newStore func(t *testing.T) blob.Store) {
	t.Helper()
	run := func(name string, fn func(t *testing.T, s blob.Store, prefix string)) {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			prefix := randomPrefix(t)
			t.Cleanup(func() {
				ctx := context.Background()
				for _, k := range keys(t, s, prefix) {
					_ = s.Delete(ctx, k)
				}
			})
			fn(t, s, prefix)
		})
	}

	run("round trip", func(t *testing.T, s blob.Store, p string) {
		data := []byte("hello blob world")
		before := time.Now().Add(-time.Minute)
		put(t, s, p+"logs/a", data)
		got, info := read(t, s, p+"logs/a", blob.Range{})
		if !bytes.Equal(got, data) {
			t.Fatalf("got %q, want %q", got, data)
		}
		if info.Size != int64(len(data)) || info.ModTime.Before(before) {
			t.Fatalf("info %+v", info)
		}
		head, err := s.Head(context.Background(), p+"logs/a")
		if err != nil || head.Size != int64(len(data)) || head.Key != p+"logs/a" {
			t.Fatalf("Head = %+v, %v", head, err)
		}
	})

	run("overwrite is last write wins", func(t *testing.T, s blob.Store, p string) {
		put(t, s, p+"k", []byte("first"))
		put(t, s, p+"k", []byte("second!"))
		if got, _ := read(t, s, p+"k", blob.Range{}); string(got) != "second!" {
			t.Fatalf("got %q", got)
		}
	})

	run("empty object", func(t *testing.T, s blob.Store, p string) {
		put(t, s, p+"empty", nil)
		if got, info := read(t, s, p+"empty", blob.Range{}); len(got) != 0 || info.Size != 0 {
			t.Fatalf("got %d bytes, info %+v", len(got), info)
		}
	})

	run("range read", func(t *testing.T, s blob.Store, p string) {
		put(t, s, p+"r", []byte("0123456789"))
		cases := []struct {
			name string
			rg   blob.Range
			want string
		}{
			{"middle", blob.Range{Off: 2, Len: 4}, "2345"},
			{"to the end", blob.Range{Off: 7}, "789"},
			{"past the end is clamped", blob.Range{Off: 8, Len: 100}, "89"},
			{"first byte", blob.Range{Off: 0, Len: 1}, "0"},
			{"whole object", blob.Range{}, "0123456789"},
		}
		for _, c := range cases {
			if got, info := read(t, s, p+"r", c.rg); string(got) != c.want || info.Size != 10 {
				t.Errorf("%s: got %q size %d, want %q size 10", c.name, got, info.Size, c.want)
			}
		}
		for _, rg := range []blob.Range{{Off: 10}, {Off: 50, Len: 2}, {Off: -1}} {
			rc, _, err := s.Get(context.Background(), p+"r", rg)
			if err == nil {
				_ = rc.Close()
			}
			if !errors.Is(err, blob.ErrRange) {
				t.Errorf("Get %+v: err %v, want ErrRange", rg, err)
			}
		}
	})

	run("missing key", func(t *testing.T, s blob.Store, p string) {
		ctx := context.Background()
		if _, _, err := s.Get(ctx, p+"nope", blob.Range{}); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Get: %v, want ErrNotFound", err)
		}
		if _, err := s.Head(ctx, p+"nope"); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Head: %v, want ErrNotFound", err)
		}
		if err := s.Delete(ctx, p+"nope"); err != nil {
			t.Errorf("Delete of a missing key: %v, want nil", err)
		}
	})

	run("list by prefix", func(t *testing.T, s blob.Store, p string) {
		for _, k := range []string{"a/1", "a/2", "a/sub/3", "b/1", "ab/1"} {
			put(t, s, p+k, []byte(k))
		}
		cases := []struct {
			prefix string
			want   []string
		}{
			{p + "a/", []string{p + "a/1", p + "a/2", p + "a/sub/3"}},
			{p + "b/", []string{p + "b/1"}},
			{p + "a/sub/", []string{p + "a/sub/3"}},
			{p + "zzz/", nil},
			{p, []string{p + "a/1", p + "a/2", p + "a/sub/3", p + "ab/1", p + "b/1"}},
		}
		for _, c := range cases {
			if got := keys(t, s, c.prefix); !slices.Equal(got, c.want) {
				t.Errorf("List %q = %v, want %v", c.prefix, got, c.want)
			}
		}
		n := 0
		for _, err := range s.List(context.Background(), p) {
			if err != nil {
				t.Fatal(err)
			}
			n++
			break
		}
		if n != 1 {
			t.Fatalf("breaking out of List yielded %d items", n)
		}
	})

	run("delete", func(t *testing.T, s blob.Store, p string) {
		put(t, s, p+"gone", []byte("x"))
		if err := s.Delete(context.Background(), p+"gone"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Head(context.Background(), p+"gone"); !errors.Is(err, blob.ErrNotFound) {
			t.Fatalf("Head after Delete: %v", err)
		}
		if got := keys(t, s, p); len(got) != 0 {
			t.Fatalf("List after Delete = %v", got)
		}
	})

	run("invalid keys are rejected", func(t *testing.T, s blob.Store, p string) {
		ctx := context.Background()
		bad := []string{"", "/abs", "a/../b", "../x", "a//b", "a/./b", "a\\b", "a/b/", "a\x00b", "a b", "a/..", "é"}
		for _, k := range bad {
			if _, err := s.Put(ctx, k, bytes.NewReader([]byte("x")), blob.PutOptions{}); !errors.Is(err, blob.ErrInvalidKey) {
				t.Errorf("Put %q: %v, want ErrInvalidKey", k, err)
			}
			if _, _, err := s.Get(ctx, k, blob.Range{}); !errors.Is(err, blob.ErrInvalidKey) {
				t.Errorf("Get %q: %v, want ErrInvalidKey", k, err)
			}
			if _, err := s.Head(ctx, k); !errors.Is(err, blob.ErrInvalidKey) {
				t.Errorf("Head %q: %v, want ErrInvalidKey", k, err)
			}
			if err := s.Delete(ctx, k); !errors.Is(err, blob.ErrInvalidKey) {
				t.Errorf("Delete %q: %v, want ErrInvalidKey", k, err)
			}
		}
		for _, prefix := range []string{"../", "a/../", "/"} {
			for _, err := range s.List(ctx, prefix) {
				if !errors.Is(err, blob.ErrInvalidKey) {
					t.Errorf("List %q: %v, want ErrInvalidKey", prefix, err)
				}
				break
			}
		}
	})

	run("large object", func(t *testing.T, s blob.Store, p string) {
		data := make([]byte, largeObject)
		if _, err := rand.Read(data); err != nil {
			t.Fatal(err)
		}
		put(t, s, p+"big", data)
		got, info := read(t, s, p+"big", blob.Range{})
		if !bytes.Equal(got, data) || info.Size != largeObject {
			t.Fatalf("large object differs: %d bytes, info %+v", len(got), info)
		}
		tail, _ := read(t, s, p+"big", blob.Range{Off: largeObject - 10})
		if !bytes.Equal(tail, data[largeObject-10:]) {
			t.Fatal("tail range differs")
		}
	})

	run("presign is a URL or unsupported", func(t *testing.T, s blob.Store, p string) {
		put(t, s, p+"p", []byte("x"))
		u, err := s.Presign(context.Background(), p+"p", time.Minute, blob.PresignOptions{ContentType: "text/plain", Filename: "p.txt"})
		switch {
		case errors.Is(err, blob.ErrUnsupported):
		case err != nil:
			t.Fatalf("Presign: %v", err)
		case u == "":
			t.Fatal("Presign returned an empty URL")
		}
		if _, err := s.Presign(context.Background(), "../x", time.Minute, blob.PresignOptions{}); !errors.Is(err, blob.ErrInvalidKey) && !errors.Is(err, blob.ErrUnsupported) {
			t.Fatalf("Presign of an invalid key: %v", err)
		}
	})
}
