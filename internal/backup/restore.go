package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/platform/pg"
	"github.com/versatile-sh/mitoshi/internal/store"
)

var countedTables = []string{"runs", "audit", "settings_versions", "test_quarantine", "e2e_runs"}

// RestoreOptions selects what Restore reads, which databases it writes, and what happens to the access that comes back with the backup; Announce hears what comes back before anything changes.
// With InPlace the database at OwnerDSN holds the old state already, and From, AdminDSN, BlobsDir and Clean are not used.
type RestoreOptions struct {
	Announce     func(Source) error
	From         string
	InPlace      bool
	AdminDSN     string
	OwnerDSN     string
	DirectDSN    string
	Vector       bool
	BlobsDir     string
	Clean        bool
	KeepSessions bool
	RevokeTokens bool
	Actor        string
	Stderr       io.Writer
	KnownSchema  []string
}

// Source is what a restore is about to bring into Database: a backup with its Manifest, one dump without one (Bare), or nothing, because the database holds the old state already.
type Source struct {
	Manifest Manifest
	Bare     bool
	Database string
	dump     string
}

// Summary is what a restore proved about the database it produced, and what it ended there.
type Summary struct {
	Source
	Applied    []string
	Rows       map[string]int64
	Settled    store.Settled
	Chains     []store.ChainStatus
	BlobsFiles int
}

// ErrNewerSchema reports a dump taken by a newer binary than the one restoring it.
var ErrNewerSchema = errors.New("backup: the dump holds migrations this binary does not know")

// ErrNotEmpty reports a restore target that already holds tables.
var ErrNotEmpty = errors.New("backup: the target database is not empty; restore into a fresh database or pass --clean")

// ErrChainBroken reports an audit chain that does not verify after the restore.
var ErrChainBroken = errors.New("backup: the audit chain does not verify after the restore")

// ErrNotReady is part of every failure that leaves the data of the backup in a database that no server may use yet.
var ErrNotReady = errors.New("the database holds the old data, but this command did not end: start no server on it, and when the cause is gone run it again with --in-place")

// Restore says what it will do, checks the backup, restores its dump with opt.AdminDSN and makes the database ready for a server over opt.OwnerDSN; the blobs come last.
// The admin role needs BYPASSRLS and CREATEROLE (a superuser has both) because every table forces row-level security.
func Restore(ctx context.Context, opt RestoreOptions) (Summary, error) {
	var sum Summary
	var err error
	if sum.Source, err = openSource(opt); err != nil {
		return sum, err
	}
	if opt.Announce == nil {
		return sum, errors.New("backup: a restore needs somebody who hears what it will do")
	}
	if err := opt.Announce(sum.Source); err != nil {
		return sum, fmt.Errorf("backup: nothing was changed, because it could not be said what this will do: %w", err)
	}
	conn, err := load(ctx, opt, &sum)
	if err != nil {
		return sum, err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if err := makeReady(ctx, conn, opt, &sum); err != nil {
		return sum, fmt.Errorf("%w; %w", err, ErrNotReady)
	}
	if m := sum.Manifest; m.Blobs != nil && opt.BlobsDir != "" {
		st, err := copyTree(filepath.Join(opt.From, m.Blobs.Dir), opt.BlobsDir)
		if err != nil {
			return sum, fmt.Errorf("backup: the database is ready, but the blobs were not copied from the backup: %w", err)
		}
		if st.Files != m.Blobs.Files {
			return sum, fmt.Errorf("backup: restored %d blob files, the manifest lists %d", st.Files, m.Blobs.Files)
		}
		sum.BlobsFiles = st.Files
	}
	return sum, nil
}

func load(ctx context.Context, opt RestoreOptions, sum *Summary) (*pgx.Conn, error) {
	if opt.InPlace {
		return found(ctx, opt, sum)
	}
	if err := sum.check(); err != nil {
		return nil, err
	}
	admin, err := parseTarget(opt.AdminDSN)
	if err != nil {
		return nil, err
	}
	versions, err := dumpSchema(ctx, admin, sum.dump)
	if err != nil {
		return nil, err
	}
	if sum.Bare {
		sum.Manifest.Schema = versions
	}
	if err := refuseNewer(versions, opt.KnownSchema); err != nil {
		return nil, err
	}
	conn, err := connect(ctx, opt.AdminDSN)
	if err != nil {
		return nil, err
	}
	args := []string{"--exit-on-error", "--single-transaction", "--no-password", "--dbname=" + admin.database}
	if opt.Clean {
		args = append(args, "--clean", "--if-exists")
	}
	if err = prepareTarget(ctx, conn, opt.Clean); err == nil {
		err = run(ctx, admin, opt.Stderr, "pg_restore", append(args, sum.dump)...)
	}
	if err != nil {
		_ = conn.Close(context.Background())
		return nil, err
	}
	return conn, nil
}

func found(ctx context.Context, opt RestoreOptions, sum *Summary) (*pgx.Conn, error) {
	conn, err := connect(ctx, opt.OwnerDSN)
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(ctx, "SELECT version FROM schema_migrations ORDER BY version")
	if err == nil {
		sum.Manifest.Schema, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	switch {
	case err != nil:
		err = fmt.Errorf("backup: this does not look like the database of a Mitoshi server: %w", err)
	case len(sum.Manifest.Schema) == 0:
		err = errors.New("backup: this does not look like the database of a Mitoshi server: it holds no schema_migrations rows")
	default:
		err = refuseNewer(sum.Manifest.Schema, opt.KnownSchema)
	}
	if err != nil {
		_ = conn.Close(context.Background())
		return nil, err
	}
	return conn, nil
}

func makeReady(ctx context.Context, conn *pgx.Conn, opt RestoreOptions, sum *Summary) (err error) {
	if sum.Applied, err = migrate(ctx, opt); err != nil {
		return err
	}
	from := "in place"
	if !opt.InPlace {
		from = filepath.Base(opt.From)
	}
	sum.Settled, err = store.Settle(ctx, opt.OwnerDSN, opt.DirectDSN, store.Settlement{
		Backup: from, Actor: opt.Actor, KeepSessions: opt.KeepSessions, RevokeTokens: opt.RevokeTokens,
	})
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	if sum.Rows, err = countRows(ctx, conn); err != nil {
		return err
	}
	if sum.Chains, err = store.VerifyAuditChains(ctx, opt.OwnerDSN, opt.DirectDSN); err != nil {
		return err
	}
	return checkChains(*sum)
}

func openSource(opt RestoreOptions) (Source, error) {
	into, err := url.Parse(opt.OwnerDSN)
	if err != nil {
		return Source{}, errors.New("backup: the store must be a postgres:// URL")
	}
	src := Source{Database: strings.TrimPrefix(into.Path, "/")}
	if into.Host != "" {
		src.Database += " on " + into.Host
	}
	if opt.InPlace {
		return src, nil
	}
	info, err := os.Stat(opt.From)
	if err != nil {
		return Source{}, fmt.Errorf("backup: %w", err)
	}
	if !info.IsDir() {
		src.Bare, src.dump, src.Manifest.Dump = true, opt.From, filepath.Base(opt.From)
		return src, nil
	}
	if src.Manifest, err = readManifest(opt.From); err != nil {
		return Source{}, err
	}
	src.dump = filepath.Join(opt.From, src.Manifest.Dump)
	return src, nil
}

func (s Source) check() error {
	if s.Bare {
		return nil
	}
	hash, size, err := hashFile(s.dump)
	if err != nil {
		return err
	}
	if hash != s.Manifest.DumpSHA256 || size != s.Manifest.DumpBytes {
		return errors.New("backup: the dump does not match its manifest checksum; the backup is damaged")
	}
	return nil
}

func refuseNewer(versions, known []string) error {
	newer := newerThan(versions, known)
	if len(newer) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s; restore with the binary that wrote the dump or a newer one", ErrNewerSchema, strings.Join(newer, ", "))
}

func connect(ctx context.Context, dsn string) (*pgx.Conn, error) {
	clean, _, err := pg.SplitRole(dsn)
	if err != nil {
		return nil, fmt.Errorf("backup: %w", err)
	}
	conn, err := pgx.Connect(ctx, clean)
	if err != nil {
		return nil, fmt.Errorf("backup: connect: %w", err)
	}
	if _, err := conn.Exec(ctx, "SELECT set_config('app.tenant', '*', false)"); err != nil {
		_ = conn.Close(context.Background())
		return nil, fmt.Errorf("backup: connect: %w", err)
	}
	return conn, nil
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
