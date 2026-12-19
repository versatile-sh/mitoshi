package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestOpenStoreFileDSNUsesFileStore(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "history")
	dsn, err := openStore("file:" + dir)
	if err != nil || dsn != "file:"+dir {
		t.Fatalf("dsn = %q err=%v", dsn, err)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("directory not created: %v", err)
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	if _, ok := st.(store.Pruner); !ok {
		t.Fatal("file store cannot prune analyses")
	}
	if got, err := openStore("memory"); err != nil || got != "memory" {
		t.Fatalf("memory dsn = %q %v", got, err)
	}
	if _, err := openStore("file:"); err == nil {
		t.Fatal("empty directory accepted")
	}
}
