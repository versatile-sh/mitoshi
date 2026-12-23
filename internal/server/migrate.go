package server

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const migrateDSNEnv = "MITOSHI_STORE"

// MainMigrate applies the pending Postgres migrations with the schema-owner credential and exits; run it as a job before the servers start in verify mode.
func MainMigrate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("migrate", "", "Applies the pending migrations of the database with the credential of the schema owner, before the servers start.").
		Example("mitoshi migrate --config mitoshi.yaml", "run it before you start the new version of the servers")
	path := fs.String("config", "", "configuration `file` of the server")
	dsn := fs.String("store", "", "postgres:// `DSN` of the schema owner (default $"+migrateDSNEnv+")")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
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
		return fs.Misuse(stderr, "it needs --config, or --store with a postgres:// address.")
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
