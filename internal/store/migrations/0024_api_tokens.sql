CREATE TABLE api_tokens (
    id           text        PRIMARY KEY,
    hash         text        NOT NULL UNIQUE,
    name         text        NOT NULL,
    owner_kind   text        NOT NULL,
    owner        text        NOT NULL,
    scopes       text[]      NOT NULL,
    repos        text[]      NOT NULL DEFAULT '{}',
    hint         text        NOT NULL DEFAULT '',
    created_by   text        NOT NULL,
    created_at   timestamptz NOT NULL,
    expires_at   timestamptz NOT NULL,
    last_used_at timestamptz,
    revoked_at   timestamptz,
    CHECK (octet_length(hash) = 64),
    CHECK (owner_kind IN ('user', 'service')),
    CHECK (cardinality(scopes) > 0),
    CHECK (expires_at > created_at),
    CHECK (name <> '' AND owner <> '' AND created_by <> '')
);
CREATE INDEX api_tokens_owner_idx ON api_tokens (owner_kind, owner);
CREATE INDEX api_tokens_expires_idx ON api_tokens (expires_at);

ALTER TABLE api_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_tokens FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON api_tokens
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
REVOKE ALL ON api_tokens FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON api_tokens TO mitoshi_app;

CREATE TABLE service_accounts (
    name        text        PRIMARY KEY,
    description text        NOT NULL DEFAULT '',
    role        text        NOT NULL,
    repos       text[]      NOT NULL DEFAULT '{}',
    created_by  text        NOT NULL,
    created_at  timestamptz NOT NULL,
    CHECK (name <> '' AND role <> '' AND created_by <> '')
);

ALTER TABLE service_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_accounts FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON service_accounts
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
REVOKE ALL ON service_accounts FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON service_accounts TO mitoshi_app;
