CREATE TABLE e2e_runs (
    tenant     text        NOT NULL,
    provider   text        NOT NULL,
    repo       text        NOT NULL,
    run_id     bigint      NOT NULL,
    attempt    integer     NOT NULL,
    framework  text        NOT NULL,
    at         timestamptz NOT NULL,
    run_number integer     NOT NULL DEFAULT 0,
    workflow   text        NOT NULL DEFAULT '',
    branch     text        NOT NULL DEFAULT '',
    sha        text        NOT NULL DEFAULT '',
    ref_class  text        NOT NULL DEFAULT '',
    tests      integer     NOT NULL,
    report     json        NOT NULL,
    spec_media json        NOT NULL,
    coverage   json        NOT NULL,
    PRIMARY KEY (provider, repo, run_id, attempt, framework),
    CHECK (tenant = lower(split_part(repo, '/', 1)))
);
CREATE INDEX e2e_runs_repo_at_idx ON e2e_runs (lower(repo), at DESC);
CREATE INDEX e2e_runs_at_idx ON e2e_runs (at);

ALTER TABLE e2e_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE e2e_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON e2e_runs
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON e2e_runs FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON e2e_runs TO mitoshi_app;

CREATE TABLE e2e_tests (
    tenant     text        NOT NULL,
    provider   text        NOT NULL,
    repo       text        NOT NULL,
    run_id     bigint      NOT NULL,
    attempt    integer     NOT NULL,
    test_id    text        NOT NULL,
    framework  text        NOT NULL,
    at         timestamptz NOT NULL,
    test       json        NOT NULL,
    attempts   json        NOT NULL,
    PRIMARY KEY (provider, repo, run_id, attempt, test_id),
    CHECK (tenant = lower(split_part(repo, '/', 1)))
);
CREATE INDEX e2e_tests_test_idx ON e2e_tests (lower(repo), test_id);
CREATE INDEX e2e_tests_at_idx ON e2e_tests (at);

ALTER TABLE e2e_tests ENABLE ROW LEVEL SECURITY;
ALTER TABLE e2e_tests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON e2e_tests
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON e2e_tests FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON e2e_tests TO mitoshi_app;

CREATE TABLE e2e_media (
    tenant     text        NOT NULL,
    provider   text        NOT NULL,
    repo       text        NOT NULL,
    run_id     bigint      NOT NULL,
    attempt    integer     NOT NULL,
    media_id   text        NOT NULL,
    at         timestamptz NOT NULL,
    media      json        NOT NULL,
    location   json        NOT NULL,
    PRIMARY KEY (provider, repo, run_id, attempt, media_id),
    CHECK (tenant = lower(split_part(repo, '/', 1)))
);
CREATE INDEX e2e_media_at_idx ON e2e_media (at);

ALTER TABLE e2e_media ENABLE ROW LEVEL SECURITY;
ALTER TABLE e2e_media FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON e2e_media
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON e2e_media FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON e2e_media TO mitoshi_app;
