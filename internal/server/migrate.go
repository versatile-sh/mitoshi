package server

import (
	"context"
	"io"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const migrateDSNEnv = "MITOSHI_STORE"

// MainMigrate applies the pending Postgres migrations with the schema-owner credential and exits; run it as a job before the servers start in verify mode.
func MainMigrate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("migrate", "", "Applies the pending migrations of the database with the credential of the schema owner, before the servers start.").
		Example("mitoshi migrate --config mitoshi.yaml", "run it before you start the new version of the servers")
	fs.String("config", "", "configuration `file` of the server")
	fs.String("store", "", "postgres:// `DSN` of the schema owner (default $"+migrateDSNEnv+")")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	}
	t, code, ok := targetOf(fs, stderr)
	if !ok {
		return code
	}
	applied, err := store.Migrate(ctx, t.dsn, t.direct)
	if err != nil {
		say(stderr, "mitoshi: migrate:", err)
		return 1
	}
	if t.vector {
		more, err := store.MigrateVector(ctx, t.dsn, t.direct)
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
