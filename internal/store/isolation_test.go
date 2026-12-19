package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var createTable = regexp.MustCompile(`(?im)^\s*CREATE TABLE\s+(?:IF NOT EXISTS\s+)?([a-z_][a-z0-9_]*)`)

func migrationText(t *testing.T) string {
	t.Helper()
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, e := range entries {
		b, err := fs.ReadFile(migrationFS, "migrations/"+e.Name())
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
		all.WriteByte('\n')
	}
	return all.String()
}

func TestEveryTableForcesRowLevelSecurityWithAPolicy(t *testing.T) {
	t.Parallel()
	sql := migrationText(t)
	tables := createTable.FindAllStringSubmatch(sql, -1)
	if len(tables) < 4 {
		t.Fatalf("expected at least the four data tables, found %d", len(tables))
	}
	for _, m := range tables {
		name := m[1]
		for _, want := range []string{
			"ALTER TABLE " + name + " ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE " + name + " FORCE ROW LEVEL SECURITY",
		} {
			if !strings.Contains(sql, want) {
				t.Errorf("table %s: migrations lack %q", name, want)
			}
		}
		if !regexp.MustCompile(`(?i)CREATE POLICY \w+ ON ` + name + `\b`).MatchString(sql) {
			t.Errorf("table %s has no row-level security policy", name)
		}
	}
}

func TestAppRoleHoldsNoSchemaPrivilegesAndNoBypass(t *testing.T) {
	t.Parallel()
	sql := migrationText(t)
	for _, banned := range []string{"BYPASSRLS", "SUPERUSER", "GRANT ALL", "TO PUBLIC"} {
		if strings.Contains(strings.ToUpper(sql), banned) {
			t.Errorf("migrations contain %q", banned)
		}
	}
	if !strings.Contains(sql, "GRANT SELECT, INSERT ON audit TO va_"+"app") {
		t.Error("audit must stay insert-only for the app role")
	}
	if !strings.Contains(sql, "ALTER ROLE va_"+"app RENAME TO mitoshi_app") {
		t.Error("the app role must be renamed to mitoshi_app by a forward migration")
	}
	if strings.Contains(sql, "GRANT UPDATE") || strings.Contains(sql, "UPDATE ON audit") {
		t.Error("audit must never be updatable by the app role")
	}
}

func TestCheckIsolationPassesNonPostgresStores(t *testing.T) {
	t.Parallel()
	for _, dsn := range []string{"memory", "file:" + t.TempDir()} {
		st := mustOpen(t, dsn)
		if err := CheckIsolation(context.Background(), st); err != nil {
			t.Errorf("%s: %v", dsn, err)
		}
	}
}

func TestPostgresAppRolePassesIsolationCheck(t *testing.T) {
	p := openAppRoleStore(t)
	if err := CheckIsolation(context.Background(), p); err != nil {
		t.Fatal(err)
	}
}

func TestFileStoreRejectsTraversalAndStaysInsideItsRoot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f, err := openFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, repo := range []string{"../x/y", "a/..", "a/../b", "a/b/c", "/etc/passwd", "a\\b/c", "a/b\x00", "..", "", "o/.."} {
		if d, err := f.repoDir(repo); err == nil {
			t.Errorf("repoDir(%q) = %q, want an error", repo, d)
		}
	}
	d, err := f.repoDir("Owner/Name")
	if err != nil || !strings.HasPrefix(d, f.dir+string(filepath.Separator)) {
		t.Fatalf("repoDir = %q, %v", d, err)
	}
}

func TestFileStoreSamplesPathRejectsForgedProvider(t *testing.T) {
	t.Parallel()
	f, err := openFile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{"../../x", "a/b", "", ".."} {
		ref := model.RunRef{Provider: provider, Repo: "o/r", ID: 1, Attempt: 1}
		if p, err := f.samplesPath(ref); err == nil {
			t.Errorf("samplesPath(provider %q) = %q, want an error", provider, p)
		}
	}
}

func TestJobsTableIsSystemScopedOnly(t *testing.T) {
	t.Parallel()
	sql := migrationText(t)
	if !regexp.MustCompile(`(?s)CREATE POLICY system_only ON jobs\s+USING \(current_setting\('app\.tenant', true\) IN \('_system', '\*'\)\)\s+WITH CHECK \(current_setting\('app\.tenant', true\) IN \('_system', '\*'\)\)`).MatchString(sql) {
		t.Error("jobs must be readable and writable only in the system or maintenance scope")
	}
}
