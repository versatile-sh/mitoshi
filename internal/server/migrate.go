package server

import (
	"context"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const migrateDSNEnv = "MITOSHI_STORE"

// MainMigrate applies the pending Postgres migrations with the schema-owner credential and exits; run it as a job before the servers start in verify mode.
func MainMigrate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", "", "path of the server config file (JSON or YAML)")
	dsn := fs.String("store", "", "postgres:// DSN; defaults to the "+migrateDSNEnv+" environment variable")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var direct string
	var vector bool
	switch {
	case *path != "":
		cfg, err := srvconfig.LoadConfig(*path)
		if err != nil {
			say(stderr, "mitoshi:", err)
			return 2
		}
		*dsn, direct = cfg.Store, cfg.Platform.Postgres.DirectDSN
		vector = cfg.AI.Enabled && cfg.AI.Retrieval.Embeddings.Enabled
	case *dsn == "":
		*dsn = os.Getenv(migrateDSNEnv)
	}
	if !strings.HasPrefix(*dsn, "postgres") {
		say(stderr, "usage: mitoshi migrate --config file | --store postgres://...")
		return 2
	}
	applied, err := store.Migrate(ctx, *dsn, direct)
	if err != nil {
		say(stderr, "mitoshi: migrate:", err)
		return 1
	}
	if vector {
		more, err := store.MigrateVector(ctx, *dsn, direct)
		if err != nil {
			say(stderr, "mitoshi: migrate:", err)
			return 1
		}
		applied = append(applied, more...)
	}
	if len(applied) == 0 {
		say(stdout, "mitoshi: schema is up to date")
		return 0
	}
	say(stdout, "mitoshi: applied", strings.Join(applied, ", "))
	return 0
}
