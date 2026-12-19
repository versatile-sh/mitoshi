package backup

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseSchemaCopyReadsVersionsFromCopyBlock(t *testing.T) {
	t.Parallel()
	text := "SET x;\nCOPY public.schema_migrations (version, applied_at) FROM stdin;\n0002_b\t2026-01-01\n0001_a\t2026-01-01\n\\.\n\nCOPY public.other (a) FROM stdin;\nzzz\n\\.\n"
	got := parseSchemaCopy(text)
	if want := []string{"0001_a", "0002_b"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNewerThanListsOnlyUnknownVersions(t *testing.T) {
	t.Parallel()
	got := newerThan([]string{"0001", "0002", "0030"}, []string{"0001", "0002"})
	if want := []string{"0030"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := newerThan([]string{"0001"}, []string{"0001", "0002"}); len(got) != 0 {
		t.Fatalf("an older dump must pass, got %v", got)
	}
}

func TestParseTargetKeepsThePasswordOutOfArguments(t *testing.T) {
	t.Setenv("PGPASSWORD", "")
	tg, err := parseTarget("postgres://own:s3cret@db.example:6543/mitoshi?sslmode=verify-full&mitoshi_role=mitoshi_app")
	if err != nil {
		t.Fatal(err)
	}
	if tg.database != "mitoshi" {
		t.Fatalf("database %q", tg.database)
	}
	env := strings.Join(tg.env, "\n")
	for _, want := range []string{"PGHOST=db.example", "PGPORT=6543", "PGUSER=own", "PGPASSWORD=s3cret", "PGSSLMODE=verify-full"} {
		if !strings.Contains(env, want) {
			t.Errorf("env lacks %s", want)
		}
	}
}

func TestParseTargetRejectsNonPostgres(t *testing.T) {
	t.Parallel()
	for _, dsn := range []string{"memory", "file:/x", "postgres://h/", "mysql://h/db"} {
		if _, err := parseTarget(dsn); err == nil {
			t.Errorf("parseTarget(%q) succeeded", dsn)
		}
	}
}

func TestCopyTreeCopiesFilesAndSkipsTempAndSymlinks(t *testing.T) {
	t.Parallel()
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "out")
	write := func(rel, body string) {
		p := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("t/acme/logs/aa", "one")
	write("t/acme/logs/.tmp-partial", "half")
	if err := os.Symlink("/etc/passwd", filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	st, err := copyTree(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if st.Files != 1 || st.Bytes != 3 {
		t.Fatalf("stats %+v", st)
	}
	if _, err := os.Stat(filepath.Join(dst, "link")); err == nil {
		t.Fatal("symlink was copied")
	}
	if _, err := os.Stat(filepath.Join(dst, "t/acme/logs/.tmp-partial")); err == nil {
		t.Fatal("temp file was copied")
	}
}
