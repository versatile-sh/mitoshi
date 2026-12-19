CREATE TABLE blob_refs (
    tenant     text        NOT NULL,
    key        text        NOT NULL,
    sha256     text        NOT NULL,
    size       bigint      NOT NULL,
    kind       text        NOT NULL,
    state      text        NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz,
    PRIMARY KEY (tenant, key),
    CHECK (tenant = lower(tenant)),
    CHECK (starts_with(key, 't/' || tenant || '/')),
    CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    CHECK (size >= 0),
    CHECK (state IN ('active', 'deleting'))
);
CREATE INDEX blob_refs_expires_idx ON blob_refs (expires_at) WHERE expires_at IS NOT NULL;

ALTER TABLE blob_refs ENABLE ROW LEVEL SECURITY;
ALTER TABLE blob_refs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON blob_refs
    USING (tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (tenant = current_setting('app.tenant', true));

REVOKE ALL ON blob_refs FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON blob_refs TO mitoshi_app;
