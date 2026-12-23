package backup_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/backup"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/settings"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	ownerRole  = "mb_owner"
	backupRole = "mb_backup"
	rolePass   = "mb-test-pass"
)

type cluster struct {
	super string
}

func newCluster(t *testing.T) cluster {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	for _, tool := range []string{"pg_dump", "pg_restore"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not in PATH", tool)
		}
	}
	c := cluster{super: dsn}
	c.exec(t, "postgres", fmt.Sprintf(`DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '%[1]s') THEN CREATE ROLE %[1]s LOGIN CREATEROLE; END IF;
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '%[2]s') THEN CREATE ROLE %[2]s LOGIN BYPASSRLS; END IF;
	END $$`, ownerRole, backupRole))
	c.exec(t, "postgres", fmt.Sprintf("ALTER ROLE %s PASSWORD '%s'", ownerRole, rolePass))
	c.exec(t, "postgres", fmt.Sprintf("ALTER ROLE %s PASSWORD '%s'", backupRole, rolePass))
	c.exec(t, "postgres", fmt.Sprintf("GRANT pg_read_all_data TO %s", backupRole))
	c.exec(t, "postgres", fmt.Sprintf(`DO $$ BEGIN
		IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mitoshi_app') THEN
			GRANT mitoshi_app TO %s;
		END IF;
	END $$`, ownerRole))
	return c
}

func (c cluster) dsn(t *testing.T, user, db string) string {
	t.Helper()
	u, err := url.Parse(c.super)
	if err != nil {
		t.Fatal(err)
	}
	if user != "" {
		u.User = url.UserPassword(user, rolePass)
	}
	u.Path = "/" + db
	return u.String()
}

func (c cluster) exec(t *testing.T, db, sql string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, c.dsn(t, "", db))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (c cluster) database(t *testing.T, prefix string) string {
	t.Helper()
	name := fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	c.exec(t, "postgres", fmt.Sprintf("CREATE DATABASE %s OWNER %s", name, ownerRole))
	t.Cleanup(func() { c.exec(t, "postgres", fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name)) })
	return name
}

var base = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

var releases = model.SharedBoard{ID: "releases", Name: "Releases", UpdatedAt: base, Root: model.BoardNode{Dir: "row", Size: 1, Parts: []model.BoardNode{
	{ID: "a", Panel: "cost", Size: 0.4}, {ID: "b", Panel: "repos", Repo: "acme/app", Size: 0.6},
}}}

func dashboardsOf(t *testing.T, st model.Store) store.Dashboards {
	t.Helper()
	d, ok := st.(store.Dashboards)
	if !ok {
		t.Fatal("the store keeps no shared dashboards")
	}
	return d
}

func seed(t *testing.T, c cluster, db string) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(c.dsn(t, ownerRole, db) + "&mitoshi_role=mitoshi_app")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = st.Close() }()
	for i, repo := range []string{"acme/app", "globex/api"} {
		run := model.Run{
			RunRef: model.RunRef{Provider: "github", Repo: repo, ID: int64(100 + i), Attempt: 1}, Workflow: "ci", Branch: "main",
			Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: base, UpdatedAt: base, ObservedAt: base,
		}
		if err := st.PutRun(ctx, run); err != nil {
			t.Fatal(err)
		}
		tenant := strings.SplitN(repo, "/", 2)[0]
		for n := 0; n < 3; n++ {
			e := model.AuditEntry{T: base.Add(time.Duration(n) * time.Minute), Actor: "alice", Action: "run.view", Target: repo, Detail: "allow"}
			if err := st.Audit(store.WithTenant(ctx, tenant), e); err != nil {
				t.Fatal(err)
			}
		}
	}
	qs, ok := st.(model.QuarantineStore)
	if !ok {
		t.Fatal("no quarantine store")
	}
	if added, err := qs.PutQuarantine(ctx, model.QuarantineEntry{Repo: "acme/app", Suite: "unit", Name: "TestFlaky", Reason: "flaky", Actor: "alice"}); err != nil || !added {
		t.Fatalf("quarantine: %v %v", added, err)
	}
	es, ok := st.(model.E2EStore)
	if !ok {
		t.Fatal("no end-to-end store")
	}
	if err := es.PutE2E(ctx, model.E2ERecord{
		Ref: model.RunRef{Provider: "github", Repo: "acme/app", ID: 1, Attempt: 1}, SHA: "abc", RefClass: "default", At: base,
		Runs: []model.E2ERunRecord{{Run: model.E2ERun{Framework: model.E2ECypress, Source: model.E2ESourceCypress}}},
	}); err != nil {
		t.Fatalf("end-to-end results: %v", err)
	}
	if _, err := dashboardsOf(t, st).PutDashboard(ctx, releases, 0); err != nil {
		t.Fatalf("shared dashboard: %v", err)
	}
	pool, ok := store.PostgresPool(st)
	if !ok {
		t.Fatal("not a postgres store")
	}
	ss := settings.NewPostgres(pool)
	if _, err := ss.Put(ctx, settings.Write{Scope: settings.GlobalScope, Key: settings.KeyBindings, Body: []byte(`{"bindings":[{"role":"admin","users":["alice"]}]}`), Actor: "alice"}); err != nil {
		t.Fatalf("settings: %v", err)
	}
	if _, err := ss.Put(ctx, settings.Write{Scope: "acme", Key: "thresholds", Body: []byte(`{"flaky":3}`), Actor: "alice"}); err != nil {
		t.Fatalf("settings: %v", err)
	}
}

func writeBlobs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"t/acme/logs/aa11", "t/acme/logs/bb22", "t/globex/logs/cc33"} {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("log "+f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func rowCount(t *testing.T, dsn, table string) int {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var n int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func restoreOpts(t *testing.T, c cluster, from, db, blobs string) backup.RestoreOptions {
	t.Helper()
	known, err := store.SchemaVersions()
	if err != nil {
		t.Fatal(err)
	}
	return backup.RestoreOptions{
		Announce: func(backup.Source) error { return nil }, From: from, AdminDSN: c.dsn(t, "", db), OwnerDSN: c.dsn(t, ownerRole, db), BlobsDir: blobs,
		Stderr: &bytes.Buffer{}, KnownSchema: known,
	}
}

func TestBackupRestoreRoundTripKeepsRowsAndAuditChain(t *testing.T) {
	c := newCluster(t)
	ctx := context.Background()
	src := c.database(t, "mb_src")
	seed(t, c, src)
	blobs := writeBlobs(t)
	out := filepath.Join(t.TempDir(), "bk")

	if _, err := backup.Backup(ctx, backup.BackupOptions{DSN: c.dsn(t, ownerRole, src), Out: filepath.Join(t.TempDir(), "x"), Stderr: &bytes.Buffer{}}); err == nil || !strings.Contains(err.Error(), "BYPASSRLS") {
		t.Fatalf("a dump by a role without BYPASSRLS must fail with a hint, got %v", err)
	}

	m, err := backup.Backup(ctx, backup.BackupOptions{DSN: c.dsn(t, backupRole, src), Out: out, BlobsDir: blobs, Version: "test", Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	if len(m.Schema) == 0 || m.Blobs == nil || m.Blobs.Files != 3 {
		t.Fatalf("manifest %+v", m)
	}

	dst := c.database(t, "mb_dst")
	restoredBlobs := filepath.Join(t.TempDir(), "blobs")
	sum, err := backup.Restore(ctx, restoreOpts(t, c, out, dst, restoredBlobs))
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if len(sum.Applied) != 0 {
		t.Fatalf("a dump of the current schema must apply no migration, applied %v", sum.Applied)
	}
	for table, want := range map[string][2]int{
		"runs": {2, 2}, "audit": {6, 9}, "audit_head": {2, 3}, "settings_versions": {2, 2}, "test_quarantine": {1, 1}, "e2e_runs": {1, 1},
		"shared_dashboards": {1, 1},
	} {
		if got := [2]int{rowCount(t, c.dsn(t, "", src), table), rowCount(t, c.dsn(t, "", dst), table)}; got != want {
			t.Errorf("%s: %v rows in the source and after the restore, want %v", table, got, want)
		}
	}
	restored, err := store.Open(c.dsn(t, ownerRole, dst) + "&mitoshi_role=mitoshi_app")
	if err != nil {
		t.Fatalf("open the restored database: %v", err)
	}
	board, found, err := dashboardsOf(t, restored).Dashboard(ctx, releases.ID)
	_ = restored.Close()
	if err != nil || !found || board.Name != releases.Name || !reflect.DeepEqual(board.Root, releases.Root) {
		t.Errorf("shared dashboard after restore: %+v found=%v err=%v", board, found, err)
	}
	chains := map[string]int{}
	for _, ch := range sum.Chains {
		chains[ch.Tenant] = ch.Entries
		if was := sum.Settled.Heads[ch.Tenant].Hash; !ch.OK || ch.Head == "" || ch.Head == was || (was == "") != (ch.Tenant == "_system") {
			t.Errorf("chain %+v, its head in the backup was %q", ch, was)
		}
	}
	if want := map[string]int{"_system": 1, "acme": 4, "globex": 4}; !maps.Equal(chains, want) {
		t.Errorf("rows of the chains: %v, want %v", chains, want)
	}
	if sum.BlobsFiles != 3 {
		t.Errorf("blobs restored %d", sum.BlobsFiles)
	}
	if _, err := os.Stat(filepath.Join(restoredBlobs, "t/globex/logs/cc33")); err != nil {
		t.Errorf("blob missing after restore: %v", err)
	}

	again := c.database(t, "mb_again")
	if _, err := backup.Restore(ctx, restoreOpts(t, c, out, again, "")); err != nil {
		t.Fatalf("second restore of the same backup: %v", err)
	}
	if _, err := backup.Restore(ctx, restoreOpts(t, c, out, dst, "")); !errors.Is(err, backup.ErrNotEmpty) {
		t.Fatalf("restore into a populated database must be refused, got %v", err)
	}
}

func TestRestoreRefusesDumpNewerThanBinary(t *testing.T) {
	c := newCluster(t)
	ctx := context.Background()
	src := c.database(t, "mb_new")
	seed(t, c, src)
	c.exec(t, src, "INSERT INTO schema_migrations (version) VALUES ('9999_from_the_future')")
	out := filepath.Join(t.TempDir(), "bk")
	if _, err := backup.Backup(ctx, backup.BackupOptions{DSN: c.dsn(t, backupRole, src), Out: out, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	dst := c.database(t, "mb_newdst")
	_, err := backup.Restore(ctx, restoreOpts(t, c, out, dst, ""))
	if !errors.Is(err, backup.ErrNewerSchema) || !strings.Contains(err.Error(), "9999_from_the_future") {
		t.Fatalf("want ErrNewerSchema naming the version, got %v", err)
	}
	c.exec(t, dst, "SELECT 1")
	if got := rowCount(t, c.dsn(t, "", dst), "pg_tables WHERE schemaname = 'public'"); got != 0 {
		t.Fatalf("a refused restore must leave the target empty, found %d tables", got)
	}
}

func TestRestoreRefusesDamagedDump(t *testing.T) {
	c := newCluster(t)
	ctx := context.Background()
	src := c.database(t, "mb_dmg")
	seed(t, c, src)
	out := filepath.Join(t.TempDir(), "bk")
	if _, err := backup.Backup(ctx, backup.BackupOptions{DSN: c.dsn(t, backupRole, src), Out: out, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(out, "db.dump"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("x")
	_ = f.Close()
	dst := c.database(t, "mb_dmgdst")
	if _, err := backup.Restore(ctx, restoreOpts(t, c, out, dst, "")); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("a damaged dump must be refused, got %v", err)
	}
}

func TestRestoreDetectsTamperedAuditChain(t *testing.T) {
	c := newCluster(t)
	ctx := context.Background()
	src := c.database(t, "mb_tam")
	seed(t, c, src)
	conn, err := pgx.Connect(ctx, c.dsn(t, "", src))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, stmt := range []string{
		"ALTER TABLE audit DISABLE TRIGGER audit_no_update",
		"UPDATE audit SET actor = 'mallory' WHERE id = (SELECT min(id) FROM audit WHERE tenant = 'acme')",
	} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	out := filepath.Join(t.TempDir(), "bk")
	if _, err := backup.Backup(ctx, backup.BackupOptions{DSN: c.dsn(t, backupRole, src), Out: out, Stderr: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	dst := c.database(t, "mb_tamdst")
	if _, err := backup.Restore(ctx, restoreOpts(t, c, out, dst, "")); !errors.Is(err, backup.ErrChainBroken) {
		t.Fatalf("a tampered chain must fail verification, got %v", err)
	}
}
