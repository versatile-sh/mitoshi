# shellcheck shell=bash disable=SC2034
needs='/usr/lib/postgresql/17/bin/pg_dump /usr/lib/postgresql/17/bin/pg_restore /usr/lib/postgresql/17/bin/psql'

install() {
  sudo apt-get update
  sudo apt-get install -y --no-install-recommends postgresql-common
  sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y
  sudo apt-get install -y --no-install-recommends postgresql-client-17
}
