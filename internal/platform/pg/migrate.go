package pg

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	migrationLockKey  = 7277740112
	migrationLockPoll = 100 * time.Millisecond
	noTxSuffix        = ".notx.sql"
	sqlSuffix         = ".sql"
)

// Mode says what a process does about the schema at start-up.
type Mode string

const (
	// Auto applies pending migrations at start-up.
	Auto Mode = "auto"
	// Verify refuses to start until the schema holds every migration the binary carries.
	Verify Mode = "verify"
	// Off neither applies nor checks migrations.
	Off Mode = "off"
)

// ErrSchemaBehind reports a database that lacks migrations the binary needs.
var ErrSchemaBehind = errors.New("pg: schema is behind this binary; run mitoshi migrate")

// ParseMode reads a migrate mode; empty selects Auto.
func ParseMode(s string) (Mode, error) {
	switch m := Mode(s); m {
	case "":
		return Auto, nil
	case Auto, Verify, Off:
		return m, nil
	}
	return "", fmt.Errorf("pg: migrate must be auto, verify or off, got %q", s)
}

type migration struct {
	version string
	file    string
	noTx    bool
}

func migrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var out []migration
	seen := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, sqlSuffix) {
			continue
		}
		m := migration{file: name, version: strings.TrimSuffix(name, sqlSuffix)}
		if strings.HasSuffix(name, noTxSuffix) {
			m.noTx, m.version = true, strings.TrimSuffix(name, noTxSuffix)
		}
		if seen[m.version] {
			return nil, fmt.Errorf("pg: two migration files share version %s", m.version)
		}
		seen[m.version] = true
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// Versions lists the migration versions fsys carries, in order.
func Versions(fsys fs.FS) ([]string, error) {
	ms, err := migrations(fsys)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.version
	}
	return out, nil
}

func apply(ctx context.Context, conn *pgx.Conn, fsys fs.FS, m migration) error {
	body, err := fs.ReadFile(fsys, m.file)
	if err != nil {
		return err
	}
	if !m.noTx {
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING", m.version)
			return err
		})
	}
	for _, stmt := range SplitStatements(string(body)) {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	_, err = conn.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING", m.version)
	return err
}

func lockMigrations(ctx context.Context, conn *pgx.Conn) error {
	for {
		var mine bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", int64(migrationLockKey)).Scan(&mine); err != nil || mine {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(migrationLockPoll):
		}
	}
}

// Migrate applies the pending migrations of fsys over one session connection to dsn under an advisory lock and returns the versions it applied. A .notx.sql file runs statement by statement outside any transaction and must be safe to run again.
// It polls for the lock: a statement that waits for it holds a snapshot, and an index that another replica builds concurrently would wait for that snapshot.
func Migrate(ctx context.Context, dsn string, fsys fs.FS) ([]string, error) {
	clean, _, err := SplitRole(dsn)
	if err != nil {
		return nil, err
	}
	ms, err := migrations(fsys)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.Connect(ctx, clean)
	if err != nil {
		return nil, fmt.Errorf("pg: connect: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if err := lockMigrations(ctx, conn); err != nil {
		return nil, err
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", int64(migrationLockKey))
	}()
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return nil, err
	}
	var applied []string
	for _, m := range ms {
		var done bool
		if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", m.version).Scan(&done); err != nil {
			return applied, err
		}
		if done {
			continue
		}
		if err := apply(ctx, conn, fsys, m); err != nil {
			return applied, fmt.Errorf("pg: migration %s: %w", m.version, err)
		}
		applied = append(applied, m.version)
	}
	return applied, nil
}

// AppliedVersions lists the versions recorded in schema_migrations; a database that never migrated has none.
func (p *Pool) AppliedVersions(ctx context.Context) ([]string, error) {
	rows, err := p.pool.Query(ctx, "SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && (pe.Code == "42P01" || pe.Code == "42501") {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SchemaVersion is the newest applied migration version, or empty before the first.
func (p *Pool) SchemaVersion(ctx context.Context) (string, error) {
	vs, err := p.AppliedVersions(ctx)
	if err != nil || len(vs) == 0 {
		return "", err
	}
	return vs[len(vs)-1], nil
}

// Verify fails with ErrSchemaBehind, naming the missing versions, unless every migration of fsys is applied.
func (p *Pool) Verify(ctx context.Context, fsys fs.FS) error {
	want, err := Versions(fsys)
	if err != nil {
		return err
	}
	have, err := p.AppliedVersions(ctx)
	if err != nil {
		return err
	}
	var missing []string
	for _, v := range want {
		if !slices.Contains(have, v) {
			missing = append(missing, v)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w (missing %s)", ErrSchemaBehind, strings.Join(missing, ", "))
	}
	return nil
}
