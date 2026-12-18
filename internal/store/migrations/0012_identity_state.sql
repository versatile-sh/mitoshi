CREATE TABLE sessions (
    id            text        PRIMARY KEY,
    login         text        NOT NULL DEFAULT '',
    sub           text        NOT NULL DEFAULT '',
    email         text        NOT NULL DEFAULT '',
    token_enc     bytea,
    data          jsonb       NOT NULL DEFAULT '{}',
    exp           timestamptz NOT NULL,
    seen          timestamptz NOT NULL,
    rotated_to    text        NOT NULL DEFAULT '',
    rotated_sid   bytea,
    rotated_until timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (octet_length(id) = 64),
    CHECK (jsonb_typeof(data) = 'object'),
    CHECK (octet_length(data::text) <= 65536)
);
CREATE INDEX sessions_exp_idx ON sessions (exp);
CREATE INDEX sessions_login_idx ON sessions (lower(login));
CREATE INDEX sessions_sub_idx ON sessions (lower(sub));
CREATE INDEX sessions_email_idx ON sessions (email);

ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON sessions
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON sessions TO mitoshi_app;

CREATE TABLE login_states (
    id   text        PRIMARY KEY,
    data bytea       NOT NULL,
    exp  timestamptz NOT NULL,
    CHECK (octet_length(id) = 64)
);
CREATE INDEX login_states_exp_idx ON login_states (exp);

ALTER TABLE login_states ENABLE ROW LEVEL SECURITY;
ALTER TABLE login_states FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON login_states
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON login_states TO mitoshi_app;

CREATE TABLE identity_links (
    sub        text        PRIMARY KEY,
    login      text        NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE identity_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_links FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON identity_links
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON identity_links TO mitoshi_app;

CREATE TABLE identity_revocations (
    subject text        PRIMARY KEY,
    until   timestamptz NOT NULL
);
CREATE INDEX identity_revocations_until_idx ON identity_revocations (until);

ALTER TABLE identity_revocations ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_revocations FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON identity_revocations
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON identity_revocations TO mitoshi_app;

CREATE TABLE mcp_sessions (
    id           text        PRIMARY KEY,
    owner        text        NOT NULL,
    client       text        NOT NULL DEFAULT '',
    version      text        NOT NULL DEFAULT '',
    protocol     text        NOT NULL DEFAULT '',
    connected_at timestamptz NOT NULL,
    last_call_at timestamptz,
    last_tool    text        NOT NULL DEFAULT '',
    calls        integer     NOT NULL DEFAULT 0,
    seen         timestamptz NOT NULL,
    CHECK (octet_length(id) = 64)
);
CREATE INDEX mcp_sessions_seen_idx ON mcp_sessions (seen);

ALTER TABLE mcp_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE mcp_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON mcp_sessions
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON mcp_sessions TO mitoshi_app;

CREATE TABLE webhook_deliveries (
    id          text        PRIMARY KEY,
    received_at timestamptz NOT NULL
);
CREATE INDEX webhook_deliveries_received_idx ON webhook_deliveries (received_at);

ALTER TABLE webhook_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON webhook_deliveries
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON webhook_deliveries TO mitoshi_app;

CREATE TABLE device_flows (
    handle      text        PRIMARY KEY,
    code_enc    bytea       NOT NULL,
    interval_ms bigint      NOT NULL,
    expires     timestamptz NOT NULL,
    next_at     timestamptz NOT NULL,
    CHECK (octet_length(handle) = 64)
);
CREATE INDEX device_flows_expires_idx ON device_flows (expires);

ALTER TABLE device_flows ENABLE ROW LEVEL SECURITY;
ALTER TABLE device_flows FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON device_flows
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));
GRANT SELECT, INSERT, UPDATE, DELETE ON device_flows TO mitoshi_app;
