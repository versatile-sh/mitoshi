CREATE TABLE run_completions (
    tenant     text        NOT NULL,
    provider   text        NOT NULL,
    repo       text        NOT NULL,
    run_id     bigint      NOT NULL,
    attempt    integer     NOT NULL,
    claimed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, repo, run_id, attempt),
    CHECK (tenant = lower(split_part(repo, '/', 1)))
);
CREATE INDEX run_completions_claimed_idx ON run_completions (claimed_at);

ALTER TABLE run_completions ENABLE ROW LEVEL SECURITY;
ALTER TABLE run_completions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON run_completions
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON run_completions FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON run_completions TO mitoshi_app;
