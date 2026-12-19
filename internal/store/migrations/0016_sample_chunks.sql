CREATE TABLE sample_chunks (
    tenant   text        NOT NULL,
    provider text        NOT NULL,
    repo     text        NOT NULL,
    run_id   bigint      NOT NULL,
    attempt  integer     NOT NULL,
    job_id   bigint      NOT NULL,
    t_from   timestamptz NOT NULL,
    t_to     timestamptz NOT NULL,
    n        integer     NOT NULL,
    payload  bytea       NOT NULL,
    PRIMARY KEY (provider, repo, run_id, attempt, job_id, t_from),
    CHECK (tenant = lower(split_part(repo, '/', 1))),
    CHECK (n > 0),
    CHECK (t_to >= t_from)
) PARTITION BY RANGE (t_from);
ALTER TABLE sample_chunks ALTER COLUMN payload SET STORAGE EXTERNAL;

CREATE TABLE sample_chunks_default PARTITION OF sample_chunks DEFAULT;

ALTER TABLE sample_chunks ENABLE ROW LEVEL SECURITY;
ALTER TABLE sample_chunks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sample_chunks
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE sample_chunks_default ENABLE ROW LEVEL SECURITY;
ALTER TABLE sample_chunks_default FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sample_chunks_default
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

DO $do$
BEGIN
    EXECUTE $a$
        CREATE OR REPLACE FUNCTION sample_chunks_ensure_partition(day date) RETURNS boolean
        LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, $a$ || quote_ident(current_schema()) || $b$, pg_temp
        AS $fn$
        DECLARE
            part text := 'sample_chunks_p' || to_char(day, 'YYYYMMDD');
            sch text := (SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.oid = 'sample_chunks'::regclass);
            lo timestamptz := day::timestamp AT TIME ZONE 'UTC';
            hi timestamptz := (day + 1)::timestamp AT TIME ZONE 'UTC';
        BEGIN
            PERFORM pg_advisory_xact_lock(7277740114);
            IF to_regclass(quote_ident(part)) IS NOT NULL THEN
                RETURN false;
            END IF;
            EXECUTE 'ALTER TABLE sample_chunks_default NO FORCE ROW LEVEL SECURITY';
            EXECUTE format('CREATE TABLE %I.%I (LIKE sample_chunks INCLUDING DEFAULTS INCLUDING CONSTRAINTS INCLUDING STORAGE)', sch, part);
            EXECUTE format('WITH m AS (DELETE FROM sample_chunks_default WHERE t_from >= %L AND t_from < %L RETURNING *) INSERT INTO %I SELECT * FROM m', lo, hi, part);
            EXECUTE 'ALTER TABLE sample_chunks_default FORCE ROW LEVEL SECURITY';
            EXECUTE format('ALTER TABLE sample_chunks ATTACH PARTITION %I FOR VALUES FROM (%L) TO (%L)', part, lo, hi);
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
        CREATE OR REPLACE FUNCTION sample_chunks_drop_partitions_before(cutoff timestamptz) RETURNS bigint
        LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, $a$ || quote_ident(current_schema()) || $b$, pg_temp
        AS $fn$
        DECLARE
            r record;
            n bigint;
            total bigint := 0;
        BEGIN
            PERFORM pg_advisory_xact_lock(7277740114);
            FOR r IN
                SELECT c.relname::text AS part
                FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
                WHERE i.inhparent = 'sample_chunks'::regclass AND c.relname ~ '^sample_chunks_p[0-9]{8}$'
                ORDER BY c.relname
            LOOP
                IF (to_date(substr(r.part, 16), 'YYYYMMDD') + 1)::timestamp AT TIME ZONE 'UTC' <= cutoff THEN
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

REVOKE EXECUTE ON FUNCTION sample_chunks_ensure_partition(date) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION sample_chunks_drop_partitions_before(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION sample_chunks_ensure_partition(date) TO mitoshi_app;
GRANT EXECUTE ON FUNCTION sample_chunks_drop_partitions_before(timestamptz) TO mitoshi_app;

REVOKE ALL ON sample_chunks, sample_chunks_default FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON sample_chunks TO mitoshi_app;
