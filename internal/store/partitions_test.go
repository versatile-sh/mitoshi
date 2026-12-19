package store

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

func partitionNames(t *testing.T, p *postgres) []string {
	t.Helper()
	rows, err := p.pool.Query(context.Background(), `SELECT c.relname FROM pg_inherits i
		JOIN pg_class c ON c.oid = i.inhrelid WHERE i.inhparent = 'samples'::regclass ORDER BY c.relname`)
	must(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		must(t, rows.Scan(&n))
		out = append(out, n)
	}
	must(t, rows.Err())
	return out
}

func hasPartition(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}

func sampleTable(t *testing.T, p *postgres, tenant, repo string) string {
	t.Helper()
	ctx := context.Background()
	var table string
	must(t, p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT tableoid::regclass::text FROM samples WHERE repo = $1 LIMIT 1", repo).Scan(&table)
	}))
	return table
}

func TestSwapKeepsEverySampleOfThePartitionedTable(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	must(t, err)
	defer func() { _ = admin.Close(ctx) }()
	schema := fmt.Sprintf("swap_%d", time.Now().UnixNano())
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+schema)
	must(t, err)
	defer func() { _, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") }()
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	scoped := dsn + sep + "search_path=" + schema

	src, err := migrationSource()
	must(t, err)
	before := fstest.MapFS{}
	all, err := fs.ReadDir(src, ".")
	must(t, err)
	for _, e := range all {
		if !strings.HasPrefix(e.Name(), "0004_") {
			b, err := fs.ReadFile(src, e.Name())
			must(t, err)
			before[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	_, err = pg.Migrate(ctx, scoped, before)
	must(t, err)

	conn, err := pgx.Connect(ctx, scoped)
	must(t, err)
	defer func() { _ = conn.Close(ctx) }()
	owner := freshOwner()
	repo := owner + "/app"
	must(t, pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant', $1, true)", owner); err != nil {
			return err
		}
		for i := range 30 {
			at := base.AddDate(0, 0, i%3).Add(time.Duration(i) * time.Second)
			if _, err := tx.Exec(ctx, `INSERT INTO samples (tenant, provider, repo, run_id, attempt, job_id, t, seq, data)
				VALUES ($1, 'github', $2, 1, 1, 1, $3, $4, '{}')`, owner, repo, at, int64(i)); err != nil {
				return err
			}
		}
		return nil
	}))

	_, err = pg.Migrate(ctx, scoped, src)
	must(t, err)

	var n int
	must(t, pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant', $1, true)", owner); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM samples WHERE repo = $1", repo).Scan(&n)
	}))
	if n != 30 {
		t.Fatalf("samples after the swap = %d, want 30", n)
	}
	var parts int
	must(t, conn.QueryRow(ctx, `SELECT count(*) FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = 'samples'::regclass AND c.relname ~ '^samples_p[0-9]{8}$'`).Scan(&parts))
	if parts != 3 {
		t.Fatalf("daily partitions = %d, want 3", parts)
	}
	var forced bool
	must(t, conn.QueryRow(ctx, `SELECT bool_and(relforcerowsecurity) FROM pg_class
		WHERE relkind IN ('r', 'p') AND relnamespace = (SELECT oid FROM pg_namespace WHERE nspname = current_schema())
		AND (relname = 'samples' OR relname LIKE 'samples\_p%' OR relname = 'samples_default')`).Scan(&forced))
	if !forced {
		t.Fatal("the parent and every partition must force row-level security")
	}
}

func TestSampleOutsideEveryPartitionRoutesToTheDefaultPartition(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	repo := freshOwner() + "/app"
	ref := mkRun(repo, 1, 1, base).RunRef
	must(t, p.PutSamples(ctx, ref, []model.Sample{mkSample(1, 1, base)}))
	owner, _, _ := splitRepo(repo)
	if got := sampleTable(t, p, owner, repo); got != "samples_default" {
		t.Fatalf("a sample on a day with no partition landed in %q, want samples_default", got)
	}
}

func TestMaintainerCreatesAheadAndDropsExpiredPartitions(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	now := time.Date(2090, 3, 10, 9, 0, 0, 0, time.UTC)
	repo := freshOwner() + "/app"
	owner, _, _ := splitRepo(repo)
	ref := mkRun(repo, 1, 1, now).RunRef

	_, err := p.MaintainSamples(ctx, now, time.Time{})
	must(t, err)
	names := partitionNames(t, p)
	for i := 0; i <= p.ahead; i++ {
		want := "samples_p" + now.AddDate(0, 0, i).Format("20060102")
		if !hasPartition(names, want) {
			t.Fatalf("partition %s missing from %v", want, names)
		}
	}
	again, err := p.EnsureSamplePartitions(ctx, now)
	must(t, err)
	if again != 0 {
		t.Fatalf("a second run created %d partitions, want 0", again)
	}

	must(t, p.PutSamples(ctx, ref, []model.Sample{mkSample(1, 1, now), mkSample(1, 2, now.Add(time.Second))}))
	if got := sampleTable(t, p, owner, repo); got != "samples_p20900310" {
		t.Fatalf("sample landed in %q, want samples_p20900310", got)
	}

	dropped, err := p.MaintainSamples(ctx, now.AddDate(0, 0, 2), time.Date(2090, 3, 11, 12, 0, 0, 0, time.UTC))
	must(t, err)
	if dropped < 2 {
		t.Fatalf("dropped %d rows, want at least the 2 of the expired day", dropped)
	}
	if hasPartition(partitionNames(t, p), "samples_p20900310") {
		t.Fatal("the expired partition is still attached")
	}
	if !hasPartition(partitionNames(t, p), "samples_p20900311") {
		t.Fatal("the partition of the cutoff day must stay until it ends")
	}
	got, err := p.Samples(WithTenant(ctx, owner), ref)
	must(t, err)
	if len(got) != 0 {
		t.Fatalf("samples of the dropped day are still readable: %v", got)
	}
}

func TestTenantACannotReadTenantBSamplesInAPartition(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	now := time.Date(2090, 5, 1, 9, 0, 0, 0, time.UTC)
	_, err := p.EnsureSamplePartitions(ctx, now)
	must(t, err)
	a, b := freshOwner(), freshOwner()
	repoB := b + "/app"
	must(t, p.PutSamples(ctx, mkRun(repoB, 1, 1, now).RunRef, []model.Sample{mkSample(1, 1, now)}))
	if got := countRepo(t, p, b, "samples", repoB); got != 1 {
		t.Fatalf("tenant B sees %d of its own samples, want 1", got)
	}
	if got := countRepo(t, p, a, "samples", repoB); got != 0 {
		t.Fatalf("tenant A sees %d samples of tenant B", got)
	}
}

func TestSamplesSizeReport(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	now := time.Date(2090, 7, 1, 9, 0, 0, 0, time.UTC)
	_, err := p.EnsureSamplePartitions(ctx, now)
	must(t, err)
	repo := freshOwner() + "/app"
	owner, _, _ := splitRepo(repo)
	ref := mkRun(repo, 1, 1, now).RunRef
	const n = 240
	batch := make([]model.Sample, n)
	for i := range batch {
		s := mkSample(1, int64(i+1), now.Add(time.Duration(i)*2*time.Second))
		s.Top = []model.Proc{{Name: "go", CPUPct: 50}, {Name: "node", CPUPct: 22.5}, {Name: "postgres", CPUPct: 4.25}}
		batch[i] = s
	}
	must(t, p.PutSamples(ctx, ref, batch))
	var rowBytes, jsonBytes int64
	must(t, p.withTenant(ctx, owner, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT sum(pg_column_size(s.*)), sum(length(s.data::text))
			FROM samples s WHERE repo = $1`, repo).Scan(&rowBytes, &jsonBytes)
	}))
	perRow := rowBytes / n
	t.Logf("samples size report: %d rows, %d bytes per row (%d bytes of JSON), %d bytes per 8-minute job", n, perRow, jsonBytes/n, rowBytes)
	if perRow < 100 || perRow > 2048 {
		t.Fatalf("bytes per row = %d, outside the 100 to 2048 range the capacity plan assumes", perRow)
	}
}
