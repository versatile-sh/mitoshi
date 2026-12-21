package server

import (
	"context"
	"flag"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/backup"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const restoreAdminEnv = "MITOSHI_RESTORE_ADMIN_STORE"

type backupTarget struct {
	dsn, direct, blobs string
	vector             bool
}

func loadBackupTarget(path, dsn string) (backupTarget, bool) {
	var t backupTarget
	switch {
	case path != "":
		cfg, err := srvconfig.LoadConfig(path)
		if err != nil {
			return t, false
		}
		t.dsn, t.direct = cfg.Store, cfg.Platform.Postgres.DirectDSN
		t.vector = cfg.AI.Enabled && cfg.AI.Retrieval.Embeddings.Enabled
		if cfg.Platform.Blobs.Kind == "file" {
			t.blobs = cfg.Platform.Blobs.File.Dir
		}
	case dsn == "":
		t.dsn = os.Getenv(migrateDSNEnv)
	default:
		t.dsn = dsn
	}
	return t, strings.HasPrefix(t.dsn, "postgres")
}

// MainBackup writes a backup directory: a pg_dump custom-format dump, a copy of the file blob directory and a manifest with the schema versions.
func MainBackup(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", "", "path of the server config file (JSON or YAML)")
	dsn := fs.String("store", "", "postgres:// DSN of a role with BYPASSRLS; defaults to the "+migrateDSNEnv+" environment variable")
	out := fs.String("out", "", "new directory to write the backup into")
	blobs := fs.String("blobs", "", "file blob directory to copy; defaults to platform.blobs.file.dir of the config")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	t, ok := loadBackupTarget(*path, *dsn)
	if !ok || *out == "" {
		say(stderr, "usage: mitoshi backup --out dir (--config file | --store postgres://...) [--blobs dir]")
		return 2
	}
	if *blobs != "" {
		t.blobs = *blobs
	}
	m, err := backup.Backup(ctx, backup.BackupOptions{DSN: t.dsn, Out: *out, BlobsDir: t.blobs, Version: moduleVersion(), Stdout: stdout, Stderr: stderr})
	if err != nil {
		say(stderr, "mitoshi: backup:", err)
		return 1
	}
	say(stdout, "mitoshi: backup written to", *out)
	say(stdout, "  dump:", m.Dump, m.DumpBytes, "bytes, sha256", m.DumpSHA256)
	say(stdout, "  schema:", len(m.Schema), "migrations, latest", m.Schema[len(m.Schema)-1])
	if m.Blobs != nil {
		say(stdout, "  blobs:", m.Blobs.Files, "files,", m.Blobs.Bytes, "bytes")
	} else {
		say(stdout, "  blobs: not copied (no file blob directory; protect an S3 bucket with versioning and replication)")
	}
	say(stdout, "  not included: the session key, the GitHub App key and the webhook secret; keep them in your secret store")
	return 0
}

// MainRestore restores a backup directory into an empty database, applies the pending migrations, verifies every audit chain and prints a summary; it refuses a dump from a newer schema than this binary.
func MainRestore(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", "", "path of the server config file (JSON or YAML); its store is the schema-owner DSN")
	dsn := fs.String("store", "", "postgres:// DSN of the schema owner; defaults to the "+migrateDSNEnv+" environment variable")
	admin := fs.String("admin-store", "", "postgres:// DSN of a role with BYPASSRLS and CREATEROLE that runs pg_restore; defaults to "+restoreAdminEnv+", then to the owner DSN")
	from := fs.String("from", "", "backup directory written by mitoshi backup")
	blobs := fs.String("blobs", "", "directory to restore the blobs into; defaults to platform.blobs.file.dir of the config")
	clean := fs.Bool("clean", false, "drop existing objects before restoring instead of refusing a non-empty database")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	t, ok := loadBackupTarget(*path, *dsn)
	if !ok || *from == "" {
		say(stderr, "usage: mitoshi restore --from dir (--config file | --store postgres://...) [--admin-store postgres://...] [--blobs dir] [--clean]")
		return 2
	}
	if *blobs != "" {
		t.blobs = *blobs
	}
	if *admin == "" {
		*admin = os.Getenv(restoreAdminEnv)
	}
	if *admin == "" {
		*admin = t.dsn
	}
	known, err := store.SchemaVersions()
	if err != nil {
		say(stderr, "mitoshi: restore:", err)
		return 1
	}
	sum, err := backup.Restore(ctx, backup.RestoreOptions{
		From: *from, AdminDSN: *admin, OwnerDSN: t.dsn, DirectDSN: t.direct, Vector: t.vector,
		BlobsDir: t.blobs, Clean: *clean, Stdout: stdout, Stderr: stderr, KnownSchema: known,
	})
	if err != nil {
		say(stderr, "mitoshi: restore:", err)
		return 1
	}
	printRestoreSummary(stdout, sum)
	return 0
}

func printRestoreSummary(w io.Writer, sum backup.Summary) {
	m := sum.Manifest
	say(w, "mitoshi: restore verified")
	say(w, "  backup taken:", m.CreatedAt.Format("2006-01-02T15:04:05Z"), "by", m.Binary)
	say(w, "  schema in dump:", len(m.Schema), "migrations, latest", m.Schema[len(m.Schema)-1])
	if len(sum.Applied) == 0 {
		say(w, "  migrations applied after restore: none")
	} else {
		say(w, "  migrations applied after restore:", strings.Join(sum.Applied, ", "))
	}
	say(w, "  rows: runs", sum.Rows["runs"], "audit", sum.Rows["audit"], "settings_versions", sum.Rows["settings_versions"], "test_quarantine", sum.Rows["test_quarantine"], "e2e_runs", sum.Rows["e2e_runs"])
	for _, c := range sum.Chains {
		say(w, "  audit chain", c.Tenant+":", c.Entries, "entries, ok, anchored head", shortHash(c.Head))
	}
	if sum.BlobsFiles > 0 {
		say(w, "  blobs restored:", sum.BlobsFiles, "files")
	}
	say(w, "  next: the restore is only as new as the backup; compare each anchored head above with the head you recorded outside the database")
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func moduleVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "unknown"
}
