package store

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

func openAppRoleStore(t *testing.T) *postgres {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	pg, ok := mustOpen(t, appRoleDSN(t, dsn)).(*postgres)
	if !ok {
		t.Fatal("not a postgres store")
	}
	return pg
}

func countRepo(t *testing.T, p *postgres, tenant, table, repo string) int {
	t.Helper()
	ctx := context.Background()
	n := 0
	must(t, p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE repo = $1", repo).Scan(&n)
	}))
	return n
}

func TestPostgresAppRoleCannotBypassRLS(t *testing.T) {
	p := openAppRoleStore(t)
	var bypass bool
	must(t, p.pool.QueryRow(context.Background(), "SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user").Scan(&bypass))
	if bypass {
		t.Fatal("app role must not be superuser nor BYPASSRLS")
	}
}

func TestPostgresTenantACannotReadTenantB(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	a, b := freshOwner(), freshOwner()
	repoB := b + "/app"
	rb := mkRun(repoB, 1, 1, base)
	must(t, p.PutRun(ctx, mkRun(a+"/app", 1, 1, base)))
	must(t, p.PutRun(ctx, rb))
	must(t, p.PutSamples(ctx, rb.RunRef, []model.Sample{mkSample(1, 1, base)}))
	must(t, p.PutAnalysis(ctx, model.Analysis{Run: rb.RunRef, At: base}))
	must(t, p.Audit(WithTenant(ctx, b), model.AuditEntry{T: base, Actor: "x", Action: "y", Target: repoB}))

	for _, table := range []string{"runs", "samples", "analyses"} {
		if got := countRepo(t, p, b, table, repoB); got != 1 {
			t.Fatalf("tenant B should see its own %s row, got %d", table, got)
		}
		if got := countRepo(t, p, a, table, repoB); got != 0 {
			t.Fatalf("tenant A sees %d %s rows of tenant B", got, table)
		}
	}
	n := -1
	must(t, p.withTenant(ctx, a, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM audit WHERE tenant = $1", b).Scan(&n)
	}))
	if n != 0 {
		t.Fatalf("tenant A sees %d audit rows of tenant B", n)
	}
}

func TestPostgresNoTenantSeesNothing(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	repo := freshOwner() + "/app"
	must(t, p.PutRun(ctx, mkRun(repo, 1, 1, base)))
	var n int
	must(t, p.pool.QueryRow(ctx, "SELECT count(*) FROM runs WHERE repo = $1", repo).Scan(&n))
	if n != 0 {
		t.Fatalf("a connection without app.tenant sees %d rows", n)
	}
}

func TestPostgresWrongTenantWriteIsRejected(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	a, b := freshOwner(), freshOwner()
	const q = `INSERT INTO runs (tenant, provider, repo, run_id, attempt, status, created_at, data)
		VALUES ($1, 'github', $2, 1, 1, 'completed', now(), '{}')`
	err := p.withTenant(ctx, a, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, q, b, b+"/app")
		return err
	})
	if err == nil {
		t.Fatal("tenant A inserted a row for tenant B")
	}
	err = p.withTenant(ctx, a, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, q, a, b+"/app")
		return err
	})
	if err == nil {
		t.Fatal("a row whose tenant differs from its repo owner must violate the check")
	}
}

func TestPostgresAuditIsAppendOnly(t *testing.T) {
	p := openAppRoleStore(t)
	tenant := freshOwner()
	ctx := WithTenant(context.Background(), tenant)
	must(t, p.Audit(ctx, model.AuditEntry{T: base, Actor: "x", Action: "y", Target: "t"}))
	for _, q := range []string{"UPDATE audit SET actor = 'z'", "DELETE FROM audit", "TRUNCATE audit"} {
		err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, q)
			return err
		})
		if err == nil {
			t.Errorf("%q must fail for the app role", q)
		}
	}
}

func TestPostgresMigrationsAreIdempotent(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	mustOpen(t, dsn)
	p := mustOpen(t, dsn).(*postgres)
	rows, err := p.pool.Query(context.Background(), "SELECT version FROM schema_migrations ORDER BY version")
	must(t, err)
	defer rows.Close()
	var versions []string
	for rows.Next() {
		var v string
		must(t, rows.Scan(&v))
		versions = append(versions, v)
	}
	src, err := migrationSource()
	must(t, err)
	want, err := pg.Versions(src)
	must(t, err)
	vector, err := VectorVersions()
	must(t, err)
	versions = slices.DeleteFunc(versions, func(v string) bool { return slices.Contains(vector, v) })
	if strings.Join(versions, ",") != strings.Join(want, ",") {
		t.Fatalf("versions=%v want %v", versions, want)
	}
}

func TestMigrationVersionsStayUniqueAndTheVectorOnesDoNotClashWithTheMainOnes(t *testing.T) {
	t.Parallel()
	src, err := migrationSource()
	must(t, err)
	main, err := pg.Versions(src)
	must(t, err)
	vector, err := VectorVersions()
	must(t, err)
	if len(vector) != 1 || !strings.HasPrefix(vector[0], "0019_") {
		t.Fatalf("vector versions = %v", vector)
	}
	for _, v := range vector {
		if slices.Contains(main, v) {
			t.Fatalf("version %s exists in both migration sets", v)
		}
	}
	if !slices.IsSorted(main) {
		t.Fatalf("main versions are not sorted: %v", main)
	}
}

func TestPostgresAppRoleCannotForgePrune(t *testing.T) {
	p := openAppRoleStore(t)
	tenant := freshOwner()
	ctx := WithTenant(context.Background(), tenant)
	must(t, p.Audit(ctx, model.AuditEntry{T: base, Actor: "x", Action: "y", Target: tenant + "/web"}))
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.audit_prune', 'on', true)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM audit")
		return err
	})
	if err == nil {
		t.Fatal("the app role must not delete audit rows even with the prune flag set")
	}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE audit_head SET seq = 0")
		return err
	})
	if err == nil {
		t.Fatal("the app role must not rewrite the audit head")
	}
}

func TestPostgresPruneAuditHonoursTheFloorAndKeepsTheAnchor(t *testing.T) {
	p := openAppRoleStore(t)
	tenant := freshOwner()
	ctx := WithTenant(context.Background(), tenant)
	seedAudit(t, p, tenant, 3, time.Date(1991, 1, 1, 0, 0, 0, 0, time.UTC))
	if _, err := p.PruneAudit(context.Background(), time.Now()); err == nil {
		t.Fatal("a cutoff inside the retention floor must be refused")
	}
	if n, err := p.PruneAudit(context.Background(), time.Date(1992, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil || n < 3 {
		t.Fatalf("pruned = %d err=%v", n, err)
	}
	st, err := VerifyAudit(ctx, p, tenant)
	if err != nil || !st.OK {
		t.Fatalf("a fully pruned chain must verify: %+v err=%v", st, err)
	}
}
