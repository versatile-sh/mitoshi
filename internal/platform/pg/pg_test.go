package pg

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
)

var schemaSeq atomic.Int64

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	return dsn
}

func scratchDSN(t *testing.T) string {
	t.Helper()
	dsn := testDSN(t)
	name := fmt.Sprintf("pgtest_%d_%d", time.Now().UnixNano(), schemaSeq.Add(1))
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), "DROP SCHEMA "+name+" CASCADE")
		_ = conn.Close(context.Background())
	})
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "search_path=" + name
}

func files(v ...string) fs.FS {
	m := fstest.MapFS{}
	for i := 0; i+1 < len(v); i += 2 {
		m[v[i]] = &fstest.MapFile{Data: []byte(v[i+1])}
	}
	return m
}

var schema = files(
	"0001_init.sql", "CREATE TABLE t (a int, b int);",
	"0002_index.notx.sql", "-- built outside a transaction\nCREATE INDEX CONCURRENTLY IF NOT EXISTS t_a_idx ON t (a);",
)

func TestMigrateAppliesAndRecordsANoTxFile(t *testing.T) {
	dsn := scratchDSN(t)
	ctx := context.Background()
	applied, err := Migrate(ctx, dsn, schema)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(applied, []string{"0001_init", "0002_index"}) {
		t.Fatalf("applied %v", applied)
	}
	p, err := Open(ctx, dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var n int
	if err := p.Raw().QueryRow(ctx, "SELECT count(*) FROM pg_indexes WHERE indexname = 't_a_idx' AND schemaname = current_schema()").Scan(&n); err != nil || n != 1 {
		t.Fatalf("index count %d, err %v", n, err)
	}
	if v, err := p.SchemaVersion(ctx); err != nil || v != "0002_index" {
		t.Fatalf("version %q, err %v", v, err)
	}
}

func TestMigrateTwiceIsANoOp(t *testing.T) {
	dsn := scratchDSN(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, dsn, schema); err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(ctx, dsn, schema)
	if err != nil || len(applied) != 0 {
		t.Fatalf("second run applied %v, err %v", applied, err)
	}
}

func TestConcurrentMigrateAppliesEachVersionOnce(t *testing.T) {
	dsn := scratchDSN(t)
	ctx := context.Background()
	var mu sync.Mutex
	counts := map[string]int{}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			applied, err := Migrate(ctx, dsn, schema)
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			for _, v := range applied {
				counts[v]++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	for _, v := range []string{"0001_init", "0002_index"} {
		if counts[v] != 1 {
			t.Errorf("version %s applied %d times", v, counts[v])
		}
	}
}

func TestVerifyRefusesASchemaOneVersionBehind(t *testing.T) {
	dsn := scratchDSN(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, dsn, files("0001_init.sql", "CREATE TABLE t (a int);")); err != nil {
		t.Fatal(err)
	}
	p, err := Open(ctx, dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	next := files("0001_init.sql", "CREATE TABLE t (a int);", "0002_more.sql", "ALTER TABLE t ADD COLUMN b int;")
	if err := p.Verify(ctx, next); !errors.Is(err, ErrSchemaBehind) {
		t.Fatalf("verify = %v, want ErrSchemaBehind", err)
	}
	if _, err := Migrate(ctx, dsn, next); err != nil {
		t.Fatal(err)
	}
	if err := p.Verify(ctx, next); err != nil {
		t.Fatal(err)
	}
}

func TestInTxScopesTheTenantToTheTransaction(t *testing.T) {
	dsn := scratchDSN(t)
	ctx := context.Background()
	p, err := Open(ctx, dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var got string
	if err := p.InTx(ctx, "acme", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT current_setting('app.tenant', true)").Scan(&got)
	}); err != nil || got != "acme" {
		t.Fatalf("tenant %q, err %v", got, err)
	}
	if err := p.Raw().QueryRow(ctx, "SELECT coalesce(current_setting('app.tenant', true), '')").Scan(&got); err != nil || got != "" {
		t.Fatalf("tenant leaked outside the transaction: %q, %v", got, err)
	}
}

func TestDirectFallsBackToTheMainDSN(t *testing.T) {
	dsn := scratchDSN(t)
	ctx := context.Background()
	p, err := Open(ctx, dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	conn, err := p.Direct(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var one int
	if err := conn.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Fatalf("direct query %d, %v", one, err)
	}
}
