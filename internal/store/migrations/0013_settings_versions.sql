CREATE TABLE settings_versions (
    scope      text        NOT NULL,
    key        text        NOT NULL,
    version    integer     NOT NULL,
    body       jsonb       NOT NULL,
    digest     text        NOT NULL,
    actor      text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (scope, key, version),
    CHECK (version >= 1),
    CHECK (scope <> '' AND key <> ''),
    CHECK (octet_length(body::text) <= 1048576)
);

ALTER TABLE settings_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE settings_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY scope_isolation ON settings_versions
    USING (
        (scope = '_global' AND current_setting('app.tenant', true) IN ('_system', '*'))
        OR (scope <> '_global' AND (scope = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*'))
    )
    WITH CHECK (
        (scope = '_global' AND current_setting('app.tenant', true) IN ('_system', '*'))
        OR (scope <> '_global' AND scope = current_setting('app.tenant', true))
    );
GRANT SELECT, INSERT ON settings_versions TO mitoshi_app;
