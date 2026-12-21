package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/store"
)

var countedTables = []string{"runs", "audit", "settings_versions", "test_quarantine", "e2e_runs"}

// RestoreOptions selects what Restore reads and which databases it writes.
type RestoreOptions struct {
	From        string
	AdminDSN    string
	OwnerDSN    string
	DirectDSN   string
	Vector      bool
	BlobsDir    string
	Clean       bool
	Stdout      io.Writer
	Stderr      io.Writer
	KnownSchema []string
}

// Summary is what a restore proved about the database it produced.
type Summary struct {
	Manifest   Manifest
	Applied    []string
	Rows       map[string]int64
	Chains     []store.ChainStatus
	BlobsFiles int
}

// ErrNewerSchema reports a dump taken by a newer binary than the one restoring it.
var ErrNewerSchema = errors.New("backup: the dump holds migrations this binary does not know")

// ErrNotEmpty reports a restore target that already holds tables.
var ErrNotEmpty = errors.New("backup: the target database is not empty; restore into a fresh database or pass --clean")

// ErrChainBroken reports an audit chain that does not verify after the restore.
var ErrChainBroken = errors.New("backup: the audit chain does not verify after the restore")

// Restore checks the backup, restores the dump with opt.AdminDSN, applies the migrations this binary carries over opt.OwnerDSN, verifies every audit chain and copies the blobs. The admin role needs BYPASSRLS and CREATEROLE (a superuser has both) because every table forces row-level security.
func Restore(ctx context.Context, opt RestoreOptions) (Summary, error) {
	var sum Summary
	m, err := readManifest(opt.From)
	if err != nil {
		return sum, err
	}
	sum.Manifest = m
	dump := filepath.Join(opt.From, m.Dump)
	hash, size, err := hashFile(dump)
	if err != nil {
		return sum, err
	}
	if hash != m.DumpSHA256 || size != m.DumpBytes {
		return sum, errors.New("backup: the dump does not match its manifest checksum; the backup is damaged")
	}
	admin, err := parseTarget(opt.AdminDSN)
	if err != nil {
		return sum, err
	}
	versions, err := dumpSchema(ctx, admin, dump)
	if err != nil {
		return sum, err
	}
	if newer := newerThan(versions, opt.KnownSchema); len(newer) > 0 {
		return sum, fmt.Errorf("%w: %s; restore with the binary that wrote the dump or a newer one", ErrNewerSchema, strings.Join(newer, ", "))
	}
	conn, err := pgx.Connect(ctx, opt.AdminDSN)
	if err != nil {
		return sum, fmt.Errorf("backup: connect: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if err := prepareTarget(ctx, conn, opt.Clean); err != nil {
		return sum, err
	}
	args := []string{"--exit-on-error", "--single-transaction", "--no-password", "--dbname=" + admin.database}
	if opt.Clean {
		args = append(args, "--clean", "--if-exists")
	}
	if err := run(ctx, admin, opt.Stderr, "pg_restore", append(args, dump)...); err != nil {
		return sum, err
	}
	if sum.Applied, err = migrate(ctx, opt); err != nil {
		return sum, err
	}
	if sum.Rows, err = countRows(ctx, conn); err != nil {
		return sum, err
	}
	if sum.Chains, err = store.VerifyAuditChains(ctx, opt.OwnerDSN, opt.DirectDSN); err != nil {
		return sum, err
	}
	if err := checkChains(sum); err != nil {
		return sum, err
	}
	if m.Blobs != nil && opt.BlobsDir != "" {
		st, err := copyTree(filepath.Join(opt.From, m.Blobs.Dir), opt.BlobsDir)
		if err != nil {
			return sum, fmt.Errorf("backup: blobs: %w", err)
		}
		if st.Files != m.Blobs.Files {
			return sum, fmt.Errorf("backup: restored %d blob files, the manifest lists %d", st.Files, m.Blobs.Files)
		}
		sum.BlobsFiles = st.Files
	}
	return sum, nil
}

func readManifest(dir string) (Manifest, error) {
	raw, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return Manifest{}, fmt.Errorf("backup: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("backup: manifest: %w", err)
	}
	if m.Format != ManifestFormat {
		return Manifest{}, fmt.Errorf("backup: manifest format %d is not supported (want %d)", m.Format, ManifestFormat)
	}
	if m.Dump == "" || filepath.Base(m.Dump) != m.Dump {
		return Manifest{}, errors.New("backup: manifest names an invalid dump file")
	}
	return m, nil
}

func prepareTarget(ctx context.Context, conn *pgx.Conn, clean bool) error {
	var tables int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'").Scan(&tables); err != nil {
		return err
	}
	if tables > 0 && !clean {
		return ErrNotEmpty
	}
	_, err := conn.Exec(ctx, `DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mitoshi_app') THEN CREATE ROLE mitoshi_app NOLOGIN; END IF;
	END $$`)
	return err
}

func migrate(ctx context.Context, opt RestoreOptions) ([]string, error) {
	applied, err := store.Migrate(ctx, opt.OwnerDSN, opt.DirectDSN)
	if err != nil {
		return nil, fmt.Errorf("backup: migrate: %w", err)
	}
	if opt.Vector {
		more, err := store.MigrateVector(ctx, opt.OwnerDSN, opt.DirectDSN)
		if err != nil {
			return nil, fmt.Errorf("backup: migrate: %w", err)
		}
		applied = append(applied, more...)
	}
	return applied, nil
}

func countRows(ctx context.Context, conn *pgx.Conn) (map[string]int64, error) {
	out := map[string]int64{}
	for _, t := range countedTables {
		var n int64
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{t}.Sanitize()).Scan(&n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, nil
}

func checkChains(sum Summary) error {
	var entries int64
	for _, c := range sum.Chains {
		if !c.OK {
			return fmt.Errorf("%w: tenant %s, row %d: %s", ErrChainBroken, c.Tenant, c.BrokenSeq, c.Reason)
		}
		entries += int64(c.Entries)
	}
	if entries != sum.Rows["audit"] {
		return fmt.Errorf("%w: verified %d of %d audit rows; the owner role cannot see them all", ErrChainBroken, entries, sum.Rows["audit"])
	}
	return nil
}
