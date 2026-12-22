CREATE TABLE interface_runs (
    tenant    text        NOT NULL,
    provider  text        NOT NULL,
    repo      text        NOT NULL,
    run_id    bigint      NOT NULL,
    attempt   integer     NOT NULL,
    at        timestamptz NOT NULL,
    workflow  text        NOT NULL DEFAULT '',
    branch    text        NOT NULL DEFAULT '',
    sha       text        NOT NULL DEFAULT '',
    ref_class text        NOT NULL DEFAULT '',
    summary   json        NOT NULL,
    report    bytea       NOT NULL,
    PRIMARY KEY (provider, repo, run_id, attempt),
    CHECK (tenant = lower(split_part(repo, '/', 1)))
);
ALTER TABLE interface_runs ALTER COLUMN report SET STORAGE EXTERNAL;
CREATE INDEX interface_runs_repo_at_idx ON interface_runs (lower(repo), at DESC);
CREATE INDEX interface_runs_at_idx ON interface_runs (at);

ALTER TABLE interface_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE interface_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON interface_runs
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON interface_runs FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON interface_runs TO mitoshi_app;
