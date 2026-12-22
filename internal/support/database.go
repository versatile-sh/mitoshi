package support

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

const (
	databaseTimeout = 20 * time.Second

	aboutServer = `SELECT current_setting('server_version'), current_setting('max_connections')::int, pg_database_size(current_database()),
		(SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()),
		(SELECT count(*) FROM pg_locks WHERE NOT granted),
		COALESCE((SELECT extract(epoch FROM max(now() - xact_start)) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid()), 0)::bigint,
		(SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user), clock_timestamp()`

	aboutTables = `SELECT COALESCE(p.relname, c.relname), sum(greatest(c.reltuples, 0))::bigint, sum(pg_total_relation_size(c.oid))::bigint, sum(COALESCE(s.n_dead_tup, 0))::bigint,
		max(greatest(s.last_autovacuum, s.last_vacuum)), max(greatest(s.last_autoanalyze, s.last_analyze)), count(*) FILTER (WHERE c.relispartition), bool_or(COALESCE(p.relforcerowsecurity, c.relforcerowsecurity))
		FROM pg_class c LEFT JOIN pg_inherits i ON i.inhrelid = c.oid LEFT JOIN pg_class p ON p.oid = i.inhparent LEFT JOIN pg_stat_user_tables s ON s.relid = c.oid
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind IN ('r', 'p') GROUP BY 1 ORDER BY 1`
)

type table struct {
	Name       string     `json:"name"`
	Rows       int64      `json:"rows_estimate"`
	Bytes      int64      `json:"bytes"`
	Dead       int64      `json:"dead_rows"`
	Vacuumed   *time.Time `json:"vacuumed"`
	Analyzed   *time.Time `json:"analyzed"`
	Partitions int64      `json:"partitions"`
	RowPolicy  bool       `json:"row_security_forced"`
}

type database struct {
	Version       string   `json:"version"`
	MaxConns      int      `json:"max_connections"`
	Bytes         int64    `json:"bytes"`
	Conns         int64    `json:"connections"`
	Waiting       int64    `json:"locks_waiting"`
	OldestSeconds int64    `json:"oldest_transaction_seconds"`
	Bypass        bool     `json:"role_ignores_row_security"`
	ClockAhead    int64    `json:"clock_ahead_ms"`
	Applied       int      `json:"migrations_applied"`
	Missing       []string `json:"migrations_missing"`
	Newer         int      `json:"migrations_this_version_does_not_know"`
	OtherTables   int      `json:"other_tables"`
	Tables        []table  `json:"tables"`
}

func (c *collector) database(ctx context.Context) {
	if c.in.Database == "" {
		c.check("database", stateSkipped, "the server does not keep its data in Postgres")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	d, err := c.readDatabase(ctx)
	if err != nil {
		c.failed("database", err)
		return
	}
	c.json("database.json", "The version, the size and the health of the database, and the size of each table of Mitoshi. None of your rows was read.", d)
	switch {
	case len(d.Missing) > 0:
		c.check("database", stateProblem, fmt.Sprintf("%d migrations are missing", len(d.Missing)))
	case d.Newer > 0:
		c.check("database", stateProblem, fmt.Sprintf("a newer version of Mitoshi changed it: %d migrations", d.Newer))
	default:
		c.check("database", stateOK, fmt.Sprintf("%d migrations, none missing", d.Applied))
	}
}

func (c *collector) readDatabase(ctx context.Context) (*database, error) {
	dsn, role, err := pg.SplitRole(c.in.Database)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	settle := "SET default_transaction_read_only = on"
	if role != "" {
		settle += "; SET ROLE " + pgx.Identifier{role}.Sanitize()
	}
	if _, err := conn.Exec(ctx, settle); err != nil {
		return nil, err
	}
	var d database
	var there time.Time
	if err := conn.QueryRow(ctx, aboutServer).Scan(&d.Version, &d.MaxConns, &d.Bytes, &d.Conns, &d.Waiting, &d.OldestSeconds, &d.Bypass, &there); err != nil {
		return nil, err
	}
	d.ClockAhead = there.Sub(time.Now()).Milliseconds()
	if err := c.readMigrations(ctx, conn, &d); err != nil {
		return nil, err
	}
	return &d, c.readTables(ctx, conn, &d)
}

func (c *collector) readMigrations(ctx context.Context, conn *pgx.Conn, d *database) error {
	rows, err := conn.Query(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return err
	}
	applied, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	d.Applied, d.Missing = len(applied), []string{}
	for _, m := range c.in.Needed {
		if !slices.Contains(applied, m) {
			d.Missing = append(d.Missing, m)
		}
	}
	for _, m := range applied {
		if !slices.Contains(c.in.Needed, m) && !slices.Contains(c.in.Optional, m) {
			d.Newer++
		}
	}
	return nil
}

func (c *collector) readTables(ctx context.Context, conn *pgx.Conn, d *database) error {
	rows, err := conn.Query(ctx, aboutTables)
	if err != nil {
		return err
	}
	defer rows.Close()
	d.Tables = []table{}
	for rows.Next() {
		var t table
		if err := rows.Scan(&t.Name, &t.Rows, &t.Bytes, &t.Dead, &t.Vacuumed, &t.Analyzed, &t.Partitions, &t.RowPolicy); err != nil {
			return err
		}
		if slices.Contains(c.in.Tables, t.Name) {
			d.Tables = append(d.Tables, t)
		} else {
			d.OtherTables++
		}
	}
	return rows.Err()
}
