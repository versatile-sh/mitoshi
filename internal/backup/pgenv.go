package backup

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

var sslParams = map[string]string{
	"sslmode":     "PGSSLMODE",
	"sslrootcert": "PGSSLROOTCERT",
	"sslcert":     "PGSSLCERT",
	"sslkey":      "PGSSLKEY",
}

type target struct {
	env      []string
	database string
}

func parseTarget(dsn string) (target, error) {
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return target{}, errors.New("backup: the store must be a postgres:// URL")
	}
	db := strings.TrimPrefix(u.Path, "/")
	if db == "" {
		return target{}, errors.New("backup: the store URL names no database")
	}
	env := os.Environ()
	set := func(k, v string) {
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	set("PGHOST", u.Hostname())
	set("PGPORT", u.Port())
	set("PGUSER", u.User.Username())
	pw, _ := u.User.Password()
	set("PGPASSWORD", pw)
	set("PGDATABASE", db)
	q := u.Query()
	for param, name := range sslParams {
		set(name, q.Get(param))
	}
	return target{env: env, database: db}, nil
}
