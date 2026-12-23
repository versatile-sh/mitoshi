CREATE TABLE shared_dashboards (
    id         text        NOT NULL PRIMARY KEY,
    name       text        NOT NULL,
    version    bigint      NOT NULL,
    updated_at timestamptz NOT NULL,
    root       jsonb       NOT NULL,
    CHECK (octet_length(id) BETWEEN 1 AND 48),
    CHECK (name <> '' AND version > 0),
    CHECK (octet_length(root::text) <= 65536)
);

ALTER TABLE shared_dashboards ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared_dashboards FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON shared_dashboards
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));

REVOKE ALL ON shared_dashboards FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON shared_dashboards TO mitoshi_app;
