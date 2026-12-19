package blob_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/file"
)

type fakeRefs struct {
	mu      sync.Mutex
	refs    map[string]blob.Ref
	claimed map[string]bool
}

func newFakeRefs() *fakeRefs {
	return &fakeRefs{refs: map[string]blob.Ref{}, claimed: map[string]bool{}}
}

func (f *fakeRefs) add(r blob.Ref) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refs[r.Key] = r
}

func (f *fakeRefs) Referenced(_ context.Context, keys []string) (map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]bool{}
	for _, k := range keys {
		if _, ok := f.refs[k]; ok {
			out[k] = true
		}
	}
	return out, nil
}

func (f *fakeRefs) ClaimExpired(_ context.Context, now time.Time, limit int) ([]blob.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []blob.Ref
	for k, r := range f.refs {
		if !r.ExpiresAt.IsZero() && !r.ExpiresAt.After(now) && len(out) < limit {
			f.claimed[k] = true
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRefs) DeleteRef(_ context.Context, _, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.claimed[key] {
		delete(f.refs, key)
	}
	return nil
}

func age(t *testing.T, dir, key string, by time.Duration) {
	t.Helper()
	old := time.Now().Add(-by)
	if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(key)), old, old); err != nil {
		t.Fatal(err)
	}
}

func TestSweeperRemovesExpiredAndOrphanObjectsOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := file.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const (
		kept    = "t/acme/logs/kept"
		orphan  = "t/acme/logs/orphan"
		young   = "t/acme/logs/young"
		expired = "t/acme/logs/expired"
		foreign = "other/thing"
	)
	for _, k := range []string{kept, orphan, young, expired, foreign} {
		if _, err := store.Put(ctx, k, bytes.NewReader([]byte("x")), blob.PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []string{kept, orphan, expired, foreign} {
		age(t, dir, k, 48*time.Hour)
	}
	refs := newFakeRefs()
	refs.add(blob.Ref{Tenant: "acme", Key: kept})
	refs.add(blob.Ref{Tenant: "acme", Key: expired, ExpiresAt: time.Now().Add(-time.Minute)})
	sw := &blob.Sweeper{Store: store, Refs: refs}
	got, err := sw.Sweep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Expired != 1 || got.Orphans != 1 {
		t.Fatalf("swept = %+v, want 1 expired and 1 orphan", got)
	}
	for k, want := range map[string]bool{kept: true, young: true, foreign: true, orphan: false, expired: false} {
		_, err := store.Head(ctx, k)
		if exists := err == nil; exists != want {
			t.Errorf("%s exists = %v, want %v (%v)", k, exists, want, err)
		}
	}
	if _, ok := refs.refs[expired]; ok {
		t.Error("the expired reference was not dropped")
	}
	again, err := sw.Sweep(ctx)
	if err != nil || again.Expired != 0 || again.Orphans != 0 {
		t.Fatalf("second sweep = %+v, %v; want a no-op", again, err)
	}
}

type failingRefs struct{ *fakeRefs }

func (failingRefs) Referenced(context.Context, []string) (map[string]bool, error) {
	return nil, errors.New("database down")
}

func TestSweeperKeepsOrphanCandidatesWhenTheLookupFails(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := file.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := store.Put(ctx, "t/acme/logs/a", bytes.NewReader([]byte("x")), blob.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	age(t, dir, "t/acme/logs/a", 48*time.Hour)
	if _, err := (&blob.Sweeper{Store: store, Refs: failingRefs{newFakeRefs()}}).Sweep(ctx); err == nil {
		t.Fatal("Sweep succeeded with the reference lookup down")
	}
	if _, err := store.Head(ctx, "t/acme/logs/a"); err != nil {
		t.Fatalf("an object was deleted without a reference check: %v", err)
	}
}
