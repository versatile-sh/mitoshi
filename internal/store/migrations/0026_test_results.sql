CREATE TABLE test_results (
    tenant      text        NOT NULL,
    provider    text        NOT NULL,
    repo        text        NOT NULL,
    run_id      bigint      NOT NULL,
    attempt     integer     NOT NULL,
    job_id      bigint      NOT NULL,
    seq         bigint      NOT NULL,
    pkg         text        NOT NULL,
    name        text        NOT NULL DEFAULT '',
    outcome     text        NOT NULL,
    duration_ms integer     NOT NULL,
    finished_at timestamptz NOT NULL,
    output      text        NOT NULL DEFAULT '',
    PRIMARY KEY (provider, repo, run_id, attempt, job_id, seq),
    CHECK (tenant = lower(split_part(repo, '/', 1))),
    CHECK (outcome IN ('pass', 'fail', 'skip')),
    CHECK (duration_ms >= 0)
);
CREATE INDEX test_results_repo_run_idx ON test_results (repo, run_id);
CREATE INDEX test_results_finished_idx ON test_results (finished_at);

ALTER TABLE test_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE test_results FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON test_results
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON test_results FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON test_results TO mitoshi_app;
