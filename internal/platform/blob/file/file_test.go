package file

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/blobtest"
)

func TestFileStoreMeetsTheContract(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	blobtest.Run(t, func(t *testing.T) blob.Store {
		s, err := New(dir)
		if err != nil {
			t.Fatal(err)
		}
		return s
	})
}

func TestFileStoreModes(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	dir := filepath.Join(t.TempDir(), "blobs")
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(context.Background(), "t/o/logs/abc", bytes.NewReader([]byte("x")), blob.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{
		dir:                                  0o700,
		filepath.Join(dir, "t", "o", "logs"): 0o700,
		filepath.Join(dir, "t", "o", "logs", "abc"): 0o600,
	} {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := st.Mode().Perm(); got != want {
			t.Errorf("%s mode %o, want %o", path, got, want)
		}
	}
}

func TestFileStoreIgnoresTemporaryFilesAndSymlinks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.Put(ctx, "t/o/k/real", bytes.NewReader([]byte("x")), blob.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "t", "o", "k", tmpMark+"123"), []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "t", "o", "k", "link")); err != nil {
		t.Skip("symlinks unavailable")
	}
	var got []string
	for info, err := range s.List(ctx, "t/o/") {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, info.Key)
	}
	if len(got) != 1 || got[0] != "t/o/k/real" {
		t.Fatalf("List = %v, want only the real object", got)
	}
	if _, err := s.Head(ctx, "t/o/k/link"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("Head of a symlink: %v, want ErrNotFound", err)
	}
	if _, _, err := s.Get(ctx, "t/o/k/link", blob.Range{}); err == nil {
		t.Fatal("Get followed a symlink out of the root")
	}
}

func TestFileStorePutHonoursACancelledContext(t *testing.T) {
	t.Parallel()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Put(ctx, "t/o/k/x", bytes.NewReader([]byte("x")), blob.PutOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Put = %v, want context.Canceled", err)
	}
	if _, err := s.Head(context.Background(), "t/o/k/x"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("a cancelled Put left an object: %v", err)
	}
}

func TestFileStorePresignIsUnsupported(t *testing.T) {
	t.Parallel()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Presign(context.Background(), "t/o/k/x", time.Minute, blob.PresignOptions{}); !errors.Is(err, blob.ErrUnsupported) {
		t.Fatalf("Presign = %v", err)
	}
}
