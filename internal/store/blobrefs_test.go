package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/file"
)

func refTable(t *testing.T, p *postgres) *BlobRefTable {
	t.Helper()
	tbl, ok := BlobRefs(p)
	if !ok {
		t.Fatal("no blob reference table")
	}
	return tbl
}

func blobRef(tenant, name string, expires time.Time) blob.Ref {
	sum := strings.Repeat("ab", 32)
	return blob.Ref{Tenant: tenant, Key: "t/" + tenant + "/logs/" + name, SHA256: sum, Kind: "logs", Size: 5, ExpiresAt: expires}
}

func TestBlobRefsOfOtherMemoryStoresDoNotExist(t *testing.T) {
	t.Parallel()
	for _, dsn := range []string{"memory", "file:" + t.TempDir()} {
		if _, ok := BlobRefs(mustOpen(t, dsn)); ok {
			t.Errorf("%s offers a blob reference table", dsn)
		}
		if _, ok := LogIndex(mustOpen(t, dsn)); ok {
			t.Errorf("%s offers a log index", dsn)
		}
	}
}

func TestBlobRefsAreTenantIsolatedAndExpiryOnlyGrows(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	a, b := freshOwner(), freshOwner()
	tbl := refTable(t, p)
	soon, later := time.Now().Add(24*time.Hour).UTC().Truncate(time.Second), time.Now().Add(240*time.Hour).UTC().Truncate(time.Second)
	ref := blobRef(a, "one", later)
	must(t, tbl.Put(ctx, ref))
	ref.ExpiresAt = soon
	must(t, tbl.Put(ctx, ref))
	got, ok, err := tbl.Get(ctx, a, ref.Key)
	must(t, err)
	if !ok || !got.ExpiresAt.Equal(later) {
		t.Fatalf("Get = %+v, %v; want the later expiry kept", got, ok)
	}
	if _, ok, err := tbl.Get(ctx, b, ref.Key); err != nil || ok {
		t.Fatalf("tenant B read tenant A's reference: %v, %v", ok, err)
	}
	n := -1
	must(t, p.withTenant(ctx, b, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM blob_refs WHERE key = $1", ref.Key).Scan(&n)
	}))
	if n != 0 {
		t.Fatalf("tenant B counts %d of tenant A's references", n)
	}
	if err := tbl.Put(WithTenant(ctx, b), ref); !errors.Is(err, ErrTenantMismatch) {
		t.Fatalf("Put across tenants: %v, want ErrTenantMismatch", err)
	}
	if err := p.withTenant(ctx, b, func(tx pgx.Tx) error { return putBlobRefTx(ctx, tx, ref) }); err == nil {
		t.Fatal("the database accepted a reference for another tenant")
	}
	if _, err := tbl.Referenced(WithTenant(ctx, a), []string{ref.Key}); !errors.Is(err, ErrNeedsMaintenanceScope) {
		t.Fatalf("Referenced in a tenant scope: %v", err)
	}
	forever := blobRef(a, "forever", time.Time{})
	must(t, tbl.Put(ctx, forever))
	forever.ExpiresAt = later
	must(t, tbl.Put(ctx, forever))
	if g, _, _ := tbl.Get(ctx, a, forever.Key); !g.ExpiresAt.IsZero() {
		t.Fatalf("a reference that never expires gained an expiry: %v", g.ExpiresAt)
	}
}

func TestSweeperRemovesOrphansOlderThanADayAndKeepsReferencedObjects(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	owner := freshOwner()
	dir := t.TempDir()
	store, err := file.New(dir)
	must(t, err)
	tbl := refTable(t, p)
	keep, orphan, young := blobRef(owner, "keep", time.Time{}), blobRef(owner, "orphan", time.Time{}), blobRef(owner, "young", time.Time{})
	for _, r := range []blob.Ref{keep, orphan, young} {
		_, err := store.Put(ctx, r.Key, bytes.NewReader([]byte("x")), blob.PutOptions{})
		must(t, err)
	}
	must(t, tbl.Put(ctx, keep))
	for _, r := range []blob.Ref{keep, orphan} {
		old := time.Now().Add(-30 * time.Hour)
		must(t, os.Chtimes(filepath.Join(dir, filepath.FromSlash(r.Key)), old, old))
	}
	swept, err := (&blob.Sweeper{Store: store, Refs: tbl}).Sweep(ctx)
	must(t, err)
	if swept.Orphans != 1 {
		t.Fatalf("swept = %+v, want exactly the one old orphan", swept)
	}
	for r, want := range map[string]bool{keep.Key: true, young.Key: true, orphan.Key: false} {
		if _, err := store.Head(ctx, r); (err == nil) != want {
			t.Errorf("%s exists = %v, want %v", r, err == nil, want)
		}
	}
}

func TestSweeperDeletesExpiredObjectsAndTheirReferences(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	owner := freshOwner()
	store, err := file.New(t.TempDir())
	must(t, err)
	tbl := refTable(t, p)
	now := time.Date(2098, 1, 10, 0, 0, 0, 0, time.UTC)
	gone := blobRef(owner, "gone", now.Add(-time.Hour))
	alive := blobRef(owner, "alive", now.Add(time.Hour))
	for _, r := range []blob.Ref{gone, alive} {
		_, err := store.Put(ctx, r.Key, bytes.NewReader([]byte("x")), blob.PutOptions{})
		must(t, err)
		must(t, tbl.Put(ctx, r))
	}
	swept, err := (&blob.Sweeper{Store: store, Refs: tbl, Now: func() time.Time { return now }}).Sweep(ctx)
	must(t, err)
	if swept.Expired < 1 {
		t.Fatalf("swept = %+v, want the expired object", swept)
	}
	if _, err := store.Head(ctx, gone.Key); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("expired object still stored: %v", err)
	}
	if _, ok, _ := tbl.Get(ctx, owner, gone.Key); ok {
		t.Fatal("expired reference still present")
	}
	if _, err := store.Head(ctx, alive.Key); err != nil {
		t.Fatalf("live object removed: %v", err)
	}
	if _, ok, _ := tbl.Get(ctx, owner, alive.Key); !ok {
		t.Fatal("live reference removed")
	}
}
