package store

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestPostgresAppRoleGetsGrantsWhenTheRoleExistedBeforeMigrating(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	must(t, err)
	defer func() { _ = admin.Close(ctx) }()
	_, err = admin.Exec(ctx, `DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mitoshi_app') THEN CREATE ROLE mitoshi_app NOLOGIN; END IF;
	END $$`)
	must(t, err)
	name := fmt.Sprintf("grants_%d", time.Now().UnixNano())
	_, err = admin.Exec(ctx, "CREATE DATABASE "+name)
	must(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	u, err := url.Parse(dsn)
	must(t, err)
	u.Path = "/" + name
	_, err = Migrate(ctx, u.String(), "")
	must(t, err)

	conn, err := pgx.Connect(ctx, u.String())
	must(t, err)
	defer func() { _ = conn.Close(ctx) }()
	for table, privs := range map[string][]string{
		"runs":     {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"samples":  {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"analyses": {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"audit":    {"SELECT", "INSERT"},
	} {
		for _, priv := range privs {
			var ok bool
			must(t, conn.QueryRow(ctx, "SELECT has_table_privilege('mitoshi_app', $1, $2)", table, priv).Scan(&ok))
			if !ok {
				t.Errorf("mitoshi_app lacks %s on %s", priv, table)
			}
		}
	}
	for _, priv := range []string{"UPDATE", "DELETE"} {
		var held bool
		must(t, conn.QueryRow(ctx, "SELECT has_table_privilege('mitoshi_app', 'audit', $1)", priv).Scan(&held))
		if held {
			t.Errorf("mitoshi_app must not hold %s on audit", priv)
		}
	}
}
