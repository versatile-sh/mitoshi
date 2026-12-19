CREATE EXTENSION IF NOT EXISTS vector;

BEGIN;

CREATE TABLE IF NOT EXISTS chunk_embeddings (
    tenant    text        NOT NULL,
    repo      text        NOT NULL,
    run_id    bigint      NOT NULL,
    attempt   integer     NOT NULL,
    job_id    bigint      NOT NULL,
    seq       integer     NOT NULL,
    t         timestamptz NOT NULL,
    model     text        NOT NULL,
    dim       integer     NOT NULL,
    embedding vector      NOT NULL,
    PRIMARY KEY (tenant, repo, run_id, attempt, job_id, seq, t, model, dim),
    CHECK (tenant = lower(split_part(repo, '/', 1))),
    CHECK (dim BETWEEN 1 AND 2000),
    CHECK (vector_dims(embedding) = dim)
);
CREATE INDEX IF NOT EXISTS chunk_embeddings_tenant_model_idx ON chunk_embeddings (tenant, model, dim, repo);

ALTER TABLE chunk_embeddings ENABLE ROW LEVEL SECURITY;
ALTER TABLE chunk_embeddings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON chunk_embeddings;
CREATE POLICY tenant_isolation ON chunk_embeddings
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON chunk_embeddings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON chunk_embeddings TO mitoshi_app;

DO $do$
DECLARE
    ext text;
BEGIN
    SELECT quote_ident(n.nspname) INTO ext FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace WHERE e.extname = 'vector';
    EXECUTE $a$
        CREATE OR REPLACE FUNCTION chunk_embeddings_ensure_index(m text, d integer) RETURNS text
        LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, $a$ || quote_ident(current_schema()) || ', ' || ext || $b$, pg_temp
        AS $fn$
        DECLARE
            idx text := 'chunk_embeddings_hnsw_' || substr(md5(m || ':' || d), 1, 12);
        BEGIN
            IF d < 1 OR d > 2000 OR length(m) > 128 OR m !~ '^[A-Za-z0-9][A-Za-z0-9._:/-]*$' THEN
                RAISE EXCEPTION 'invalid embedding model or dimension';
            END IF;
            PERFORM pg_advisory_xact_lock(7277740117);
            IF to_regclass(quote_ident(idx)) IS NOT NULL THEN
                RETURN idx;
            END IF;
            EXECUTE format('CREATE INDEX %I ON chunk_embeddings USING hnsw ((embedding::vector(%s)) vector_cosine_ops) WHERE model = %L AND dim = %s', idx, d, m, d);
            RETURN idx;
        END
        $fn$ $b$;
END
$do$;

REVOKE EXECUTE ON FUNCTION chunk_embeddings_ensure_index(text, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION chunk_embeddings_ensure_index(text, integer) TO mitoshi_app;

COMMIT;
