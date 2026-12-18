package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

func TestFilePersistsAcrossReopen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx := context.Background()
	s1 := mustOpen(t, "file:"+dir)
	r := mkRun("acme/app", 9, 1, base)
	must(t, s1.PutRun(ctx, r))
	must(t, s1.PutSamples(ctx, r.RunRef, []model.Sample{mkSample(1, 1, base)}))
	s2 := mustOpen(t, "file:"+dir)
	if _, ok, err := s2.GetRun(ctx, r.RunRef); !ok || err != nil {
		t.Fatalf("run lost after reopen: %v %v", ok, err)
	}
	if got, _ := s2.Samples(ctx, r.RunRef); len(got[1]) != 1 {
		t.Fatal("samples lost after reopen")
	}
}

func TestFilePermissionsAndLayout(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}
	dir := t.TempDir()
	ctx := context.Background()
	s := mustOpen(t, "file:"+dir)
	r := mkRun("acme/app", 9, 1, base)
	must(t, s.PutRun(ctx, r))
	must(t, s.PutSamples(ctx, r.RunRef, []model.Sample{mkSample(1, 1, base)}))
	must(t, s.PutAnalysis(ctx, model.Analysis{Run: r.RunRef, At: base}))
	must(t, s.Audit(WithTenant(ctx, "acme"), model.AuditEntry{T: base, Actor: "a", Action: "x", Target: "acme/app"}))
	files := []string{
		filepath.Join(dir, "acme", "app", "runs.jsonl"),
		filepath.Join(dir, "acme", "app", "samples", "github-9-1.ndjson"),
		filepath.Join(dir, "acme", "app", "analyses.jsonl"),
		filepath.Join(dir, "audit.jsonl"),
	}
	for _, path := range files {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("%s mode %v", path, st.Mode().Perm())
		}
	}
	for _, d := range []string{filepath.Join(dir, "acme"), filepath.Join(dir, "acme", "app"), filepath.Join(dir, "acme", "app", "samples")} {
		st, err := os.Stat(d)
		if err != nil || st.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v %v", d, st, err)
		}
	}
}

func TestFileKeepsLatestVersionAndCompacts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx := context.Background()
	s := mustOpen(t, "file:"+dir)
	r := mkRun("acme/app", 1, 1, base.AddDate(0, 6, 0))
	for i := 0; i < 4; i++ {
		r.Title = string(rune('a' + i))
		must(t, s.PutRun(ctx, r))
	}
	path := filepath.Join(dir, "acme", "app", "runs.jsonl")
	raw, _ := os.ReadFile(path)
	if n := bytes.Count(raw, []byte("\n")); n != 4 {
		t.Fatalf("append-only lines=%d want 4", n)
	}
	_, err := s.(Pruner).PruneAnalyses(ctx, base)
	must(t, err)
	raw, _ = os.ReadFile(path)
	if n := bytes.Count(raw, []byte("\n")); n != 1 {
		t.Fatalf("compacted lines=%d want 1", n)
	}
	got, _, _ := mustOpen(t, "file:"+dir).GetRun(ctx, r.RunRef)
	if got.Title != "d" {
		t.Fatalf("latest version lost: %q", got.Title)
	}
}

func TestFileIgnoresTornLine(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx := context.Background()
	s := mustOpen(t, "file:"+dir)
	must(t, s.PutRun(ctx, mkRun("acme/app", 1, 1, base)))
	fh, err := os.OpenFile(filepath.Join(dir, "acme", "app", "runs.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	must(t, err)
	_, err = fh.WriteString(`{"provider":"github","repo":"acme/app","id":2,"att`)
	must(t, err)
	must(t, fh.Close())
	list, err := mustOpen(t, "file:"+dir).ListRuns(ctx, "acme/app", model.ListOptions{})
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%d err=%v", len(list), err)
	}
}

func TestFilePruneRemovesEmptySampleFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx := context.Background()
	s := mustOpen(t, "file:"+dir)
	ref := model.RunRef{Provider: "github", Repo: "acme/app", ID: 1, Attempt: 1}
	must(t, s.PutSamples(ctx, ref, []model.Sample{mkSample(1, 1, base)}))
	n, err := s.Prune(ctx, base.Add(time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "acme", "app", "samples", "github-1-1.ndjson")); !os.IsNotExist(err) {
		t.Fatalf("empty sample file kept: %v", err)
	}
}
