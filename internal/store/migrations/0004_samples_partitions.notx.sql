BEGIN;

LOCK TABLE samples IN ACCESS EXCLUSIVE MODE;
ALTER TABLE samples NO FORCE ROW LEVEL SECURITY;
ALTER TABLE samples RENAME TO samples_legacy;
ALTER INDEX samples_run_job_t_idx RENAME TO samples_legacy_run_job_t_idx;
ALTER INDEX samples_t_idx RENAME TO samples_legacy_t_idx;

CREATE TABLE samples (
    tenant   text        NOT NULL,
    provider text        NOT NULL,
    repo     text        NOT NULL,
    run_id   bigint      NOT NULL,
    attempt  integer     NOT NULL,
    job_id   bigint      NOT NULL,
    t        timestamptz NOT NULL,
    seq      bigint      NOT NULL,
    data     jsonb       NOT NULL,
    CHECK (tenant = lower(split_part(repo, '/', 1)))
) PARTITION BY RANGE (t);
CREATE UNIQUE INDEX samples_run_job_t_idx ON samples (provider, repo, run_id, attempt, job_id, t, seq);

CREATE TABLE samples_default PARTITION OF samples DEFAULT;

DO $do$
BEGIN
    EXECUTE $a$
        CREATE OR REPLACE FUNCTION samples_ensure_partition(day date) RETURNS boolean
        LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, $a$ || quote_ident(current_schema()) || $b$, pg_temp
        AS $fn$
        DECLARE
            part text := 'samples_p' || to_char(day, 'YYYYMMDD');
            sch text := (SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.oid = 'samples'::regclass);
            lo timestamptz := day::timestamp AT TIME ZONE 'UTC';
            hi timestamptz := (day + 1)::timestamp AT TIME ZONE 'UTC';
        BEGIN
            PERFORM pg_advisory_xact_lock(7277740113);
            IF to_regclass(quote_ident(part)) IS NOT NULL THEN
                RETURN false;
            END IF;
            EXECUTE 'ALTER TABLE samples_default NO FORCE ROW LEVEL SECURITY';
            EXECUTE format('CREATE TABLE %I.%I (LIKE samples INCLUDING DEFAULTS INCLUDING CONSTRAINTS)', sch, part);
            EXECUTE format('WITH m AS (DELETE FROM samples_default WHERE t >= %L AND t < %L RETURNING *) INSERT INTO %I SELECT * FROM m', lo, hi, part);
            EXECUTE 'ALTER TABLE samples_default FORCE ROW LEVEL SECURITY';
            EXECUTE format('ALTER TABLE samples ATTACH PARTITION %I FOR VALUES FROM (%L) TO (%L)', part, lo, hi);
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
        CREATE OR REPLACE FUNCTION samples_drop_partitions_before(cutoff timestamptz) RETURNS bigint
        LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, $a$ || quote_ident(current_schema()) || $b$, pg_temp
        AS $fn$
        DECLARE
            r record;
            n bigint;
            total bigint := 0;
        BEGIN
            PERFORM pg_advisory_xact_lock(7277740113);
            FOR r IN
                SELECT c.relname::text AS part
                FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
                WHERE i.inhparent = 'samples'::regclass AND c.relname ~ '^samples_p[0-9]{8}$'
                ORDER BY c.relname
            LOOP
                IF (to_date(substr(r.part, 10), 'YYYYMMDD') + 1)::timestamp AT TIME ZONE 'UTC' <= cutoff THEN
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

REVOKE EXECUTE ON FUNCTION samples_ensure_partition(date) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION samples_drop_partitions_before(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION samples_ensure_partition(date) TO mitoshi_app;
GRANT EXECUTE ON FUNCTION samples_drop_partitions_before(timestamptz) TO mitoshi_app;

DO $do$
DECLARE
    d date;
BEGIN
    FOR d IN SELECT DISTINCT (t AT TIME ZONE 'UTC')::date FROM samples_legacy LOOP
        PERFORM samples_ensure_partition(d);
    END LOOP;
END
$do$;

INSERT INTO samples (tenant, provider, repo, run_id, attempt, job_id, t, seq, data)
    SELECT tenant, provider, repo, run_id, attempt, job_id, t, seq, data FROM samples_legacy;
DROP TABLE samples_legacy;

ALTER TABLE samples ENABLE ROW LEVEL SECURITY;
ALTER TABLE samples FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON samples
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE samples_default ENABLE ROW LEVEL SECURITY;
ALTER TABLE samples_default FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON samples_default
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON samples, samples_default FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON samples TO mitoshi_app;
GRANT SELECT ON schema_migrations TO mitoshi_app;

INSERT INTO schema_migrations (version) VALUES ('0004_samples_partitions') ON CONFLICT DO NOTHING;

COMMIT;
