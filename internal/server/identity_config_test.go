package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type pruneStore struct {
	model.Store
	samplesBefore  time.Time
	analysesBefore time.Time
	calls          int
}

func (p *pruneStore) Prune(ctx context.Context, before time.Time) (int, error) {
	p.samplesBefore = before
	p.calls++
	return 3, nil
}

func (p *pruneStore) PruneAnalyses(ctx context.Context, before time.Time) (int, error) {
	p.analysesBefore = before
	p.calls++
	return 2, nil
}

func TestRetainAppliesSampleAndAnalysisRetention(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	st := &pruneStore{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	retention.NewSweeper(st, retention.Retention{RunsDays: 365, SamplesDays: 30}, true, newLogger(discard{}), func() time.Time { return now }).Run(ctx)
	if st.calls != 2 {
		t.Fatalf("prune calls = %d, want samples and analyses", st.calls)
	}
	if !st.samplesBefore.Equal(now.Add(-30*24*time.Hour)) || !st.analysesBefore.Equal(now.Add(-365*24*time.Hour)) {
		t.Fatalf("cutoffs = %v and %v", st.samplesBefore, st.analysesBefore)
	}
	var _ store.Pruner = st
}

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
