DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'va_app') THEN
        CREATE ROLE va_app NOLOGIN;
    END IF;
END
$$;

CREATE TABLE runs (
    tenant        text        NOT NULL,
    provider      text        NOT NULL,
    repo          text        NOT NULL,
    run_id        bigint      NOT NULL,
    attempt       integer     NOT NULL,
    workflow      text        NOT NULL DEFAULT '',
    workflow_path text        NOT NULL DEFAULT '',
    branch        text        NOT NULL DEFAULT '',
    status        text        NOT NULL,
    created_at    timestamptz NOT NULL,
    data          jsonb       NOT NULL,
    PRIMARY KEY (provider, repo, run_id, attempt),
    CHECK (tenant = lower(split_part(repo, '/', 1)))
);
CREATE INDEX runs_repo_created_idx ON runs (repo, created_at DESC);
CREATE INDEX runs_created_idx ON runs (created_at);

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
);
CREATE UNIQUE INDEX samples_run_job_t_idx ON samples (provider, repo, run_id, attempt, job_id, t, seq);
CREATE INDEX samples_t_idx ON samples (t);

CREATE TABLE analyses (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant   text        NOT NULL,
    provider text        NOT NULL,
    repo     text        NOT NULL,
    run_id   bigint      NOT NULL,
    attempt  integer     NOT NULL,
    at       timestamptz NOT NULL,
    data     jsonb       NOT NULL,
    CHECK (tenant = lower(split_part(repo, '/', 1)))
);
CREATE INDEX analyses_run_idx ON analyses (provider, repo, run_id, attempt, at);
CREATE INDEX analyses_at_idx ON analyses (at);

CREATE TABLE audit (
    id     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant text        NOT NULL,
    t      timestamptz NOT NULL,
    actor  text        NOT NULL,
    action text        NOT NULL,
    target text        NOT NULL,
    detail text        NOT NULL DEFAULT ''
);
CREATE INDEX audit_tenant_t_idx ON audit (tenant, t);

CREATE FUNCTION audit_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit is append-only';
END
$$;
CREATE TRIGGER audit_no_update BEFORE UPDATE OR DELETE ON audit
    FOR EACH ROW EXECUTE FUNCTION audit_immutable();
CREATE TRIGGER audit_no_truncate BEFORE TRUNCATE ON audit
    FOR EACH STATEMENT EXECUTE FUNCTION audit_immutable();

ALTER TABLE runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE runs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON runs
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE samples ENABLE ROW LEVEL SECURITY;
ALTER TABLE samples FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON samples
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE analyses ENABLE ROW LEVEL SECURITY;
ALTER TABLE analyses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON analyses
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

ALTER TABLE audit ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit
    USING (tenant = current_setting('app.tenant', true))
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON runs, samples, analyses, audit FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON runs, samples, analyses TO va_app;
GRANT SELECT, INSERT ON audit TO va_app;
