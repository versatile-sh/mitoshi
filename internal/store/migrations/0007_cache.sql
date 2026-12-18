CREATE TABLE cache_entries (
    tenant    text        NOT NULL DEFAULT '_system',
    kind      text        NOT NULL,
    key       text        NOT NULL,
    etag      text        NOT NULL DEFAULT '',
    next      text        NOT NULL DEFAULT '',
    immutable boolean     NOT NULL DEFAULT false,
    body      bytea       NOT NULL,
    at        timestamptz NOT NULL,
    PRIMARY KEY (tenant, kind, key)
);
CREATE INDEX cache_entries_at_idx ON cache_entries (at);

ALTER TABLE cache_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE cache_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON cache_entries
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

GRANT SELECT, INSERT, UPDATE, DELETE ON cache_entries TO mitoshi_app;
