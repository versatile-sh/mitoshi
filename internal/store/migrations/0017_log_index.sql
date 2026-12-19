CREATE TABLE job_logs (
    tenant        text        NOT NULL,
    provider      text        NOT NULL,
    repo          text        NOT NULL,
    run_id        bigint      NOT NULL,
    attempt       integer     NOT NULL,
    job_id        bigint      NOT NULL,
    blob_key      text        NOT NULL,
    size          bigint      NOT NULL,
    skipped_lines integer     NOT NULL DEFAULT 0,
    truncated     boolean     NOT NULL DEFAULT false,
    indexed       boolean     NOT NULL DEFAULT false,
    stored_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, repo, run_id, attempt, job_id),
    CHECK (tenant = lower(split_part(repo, '/', 1))),
    CHECK (starts_with(blob_key, 't/' || tenant || '/'))
);
CREATE INDEX job_logs_stored_idx ON job_logs (stored_at);

ALTER TABLE job_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE job_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON job_logs
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON job_logs FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON job_logs TO mitoshi_app;

CREATE TABLE log_chunks (
    tenant   text        NOT NULL,
    repo     text        NOT NULL,
    run_id   bigint      NOT NULL,
    attempt  integer     NOT NULL,
    workflow text        NOT NULL,
    job_id   bigint      NOT NULL,
    job      text        NOT NULL,
    step     text        NOT NULL,
    seq      integer     NOT NULL,
    t        timestamptz NOT NULL,
    level    text        NOT NULL,
    text     text        NOT NULL,
    tsv      tsvector    GENERATED ALWAYS AS (to_tsvector('simple', text)) STORED,
    PRIMARY KEY (tenant, repo, run_id, attempt, job_id, seq, t),
    CHECK (tenant = lower(split_part(repo, '/', 1)))
) PARTITION BY RANGE (t);
CREATE INDEX log_chunks_tsv_idx ON log_chunks USING gin (tsv);
CREATE INDEX log_chunks_repo_t_idx ON log_chunks (repo, t DESC);

CREATE TABLE log_chunks_default PARTITION OF log_chunks DEFAULT;

ALTER TABLE log_chunks ENABLE ROW LEVEL SECURITY;
ALTER TABLE log_chunks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON log_chunks
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE log_chunks_default ENABLE ROW LEVEL SECURITY;
ALTER TABLE log_chunks_default FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON log_chunks_default
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

DO $do$
BEGIN
    EXECUTE $a$
        CREATE OR REPLACE FUNCTION log_chunks_ensure_partition(day date) RETURNS boolean
        LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, $a$ || quote_ident(current_schema()) || $b$, pg_temp
        AS $fn$
        DECLARE
            part text := 'log_chunks_p' || to_char(day, 'YYYYMMDD');
            sch text := (SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.oid = 'log_chunks'::regclass);
            lo timestamptz := day::timestamp AT TIME ZONE 'UTC';
            hi timestamptz := (day + 1)::timestamp AT TIME ZONE 'UTC';
        BEGIN
            PERFORM pg_advisory_xact_lock(7277740115);
            IF to_regclass(quote_ident(part)) IS NOT NULL THEN
                RETURN false;
            END IF;
            EXECUTE 'ALTER TABLE log_chunks_default NO FORCE ROW LEVEL SECURITY';
            EXECUTE format('CREATE TABLE %I.%I (LIKE log_chunks INCLUDING DEFAULTS INCLUDING CONSTRAINTS INCLUDING GENERATED)', sch, part);
            EXECUTE format('WITH m AS (DELETE FROM log_chunks_default WHERE t >= %L AND t < %L RETURNING tenant, repo, run_id, attempt, workflow, job_id, job, step, seq, t, level, text) INSERT INTO %I (tenant, repo, run_id, attempt, workflow, job_id, job, step, seq, t, level, text) SELECT tenant, repo, run_id, attempt, workflow, job_id, job, step, seq, t, level, text FROM m', lo, hi, part);
            EXECUTE 'ALTER TABLE log_chunks_default FORCE ROW LEVEL SECURITY';
            EXECUTE format('ALTER TABLE log_chunks ATTACH PARTITION %I FOR VALUES FROM (%L) TO (%L)', part, lo, hi);
            EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', part);
            EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', part);
            EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
                USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
                WITH CHECK (tenant = current_setting('app.tenant', true))$p$, part);
            RETURN true;
        END
        $fn$ $b$;
END
$do$;

DO $do$
BEGIN
    EXECUTE $a$
        CREATE OR REPLACE FUNCTION log_chunks_drop_partitions_before(cutoff timestamptz) RETURNS bigint
        LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, $a$ || quote_ident(current_schema()) || $b$, pg_temp
        AS $fn$
        DECLARE
            r record;
            n bigint;
            total bigint := 0;
        BEGIN
            PERFORM pg_advisory_xact_lock(7277740115);
            FOR r IN
                SELECT c.relname::text AS part
                FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
                WHERE i.inhparent = 'log_chunks'::regclass AND c.relname ~ '^log_chunks_p[0-9]{8}$'
                ORDER BY c.relname
            LOOP
                IF (to_date(substr(r.part, 13), 'YYYYMMDD') + 1)::timestamp AT TIME ZONE 'UTC' <= cutoff THEN
                    EXECUTE format('ALTER TABLE %I NO FORCE ROW LEVEL SECURITY', r.part);
                    EXECUTE format('SELECT count(*) FROM %I', r.part) INTO n;
                    EXECUTE format('DROP TABLE %I', r.part);
                    total := total + n;
                END IF;
            END LOOP;
            RETURN total;
        END
        $fn$ $b$;
END
$do$;

REVOKE EXECUTE ON FUNCTION log_chunks_ensure_partition(date) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION log_chunks_drop_partitions_before(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION log_chunks_ensure_partition(date) TO mitoshi_app;
GRANT EXECUTE ON FUNCTION log_chunks_drop_partitions_before(timestamptz) TO mitoshi_app;

REVOKE ALL ON log_chunks, log_chunks_default FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON log_chunks TO mitoshi_app;
