CREATE TABLE test_quarantine (
    tenant     text        NOT NULL,
    repo       text        NOT NULL,
    suite      text        NOT NULL,
    name       text        NOT NULL,
    file       text        NOT NULL DEFAULT '',
    reason     text        NOT NULL DEFAULT '',
    actor      text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo, suite, name),
    CHECK (tenant = lower(split_part(repo, '/', 1))),
    CHECK (name <> '' AND actor <> '')
);

ALTER TABLE test_quarantine ENABLE ROW LEVEL SECURITY;
ALTER TABLE test_quarantine FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON test_quarantine
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON test_quarantine FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON test_quarantine TO mitoshi_app;
