CREATE TABLE run_follows (
    tenant      text        NOT NULL,
    user_key    text        NOT NULL,
    repo        text        NOT NULL,
    name        text        NOT NULL,
    run_id      bigint      NOT NULL,
    attempt     int         NOT NULL DEFAULT 0,
    sinks       text[]      NOT NULL DEFAULT '{}',
    tell        text[]      NOT NULL DEFAULT '{}',
    followed_at timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    state       jsonb       NOT NULL,
    PRIMARY KEY (user_key, repo, run_id),
    CHECK (octet_length(user_key) = 64),
    CHECK (repo = lower(name)),
    CHECK (tenant = split_part(repo, '/', 1)),
    CHECK (octet_length(state::text) <= 65536)
);

CREATE INDEX run_follows_run_idx ON run_follows (repo, run_id);

ALTER TABLE run_follows ENABLE ROW LEVEL SECURITY;
ALTER TABLE run_follows FORCE ROW LEVEL SECURITY;
CREATE POLICY person_or_tenant ON run_follows
    USING (user_key = current_setting('app.user', true) OR tenant = current_setting('app.tenant', true) OR current_setting('app.tenant', true) = '*')
    WITH CHECK (user_key = current_setting('app.user', true) OR tenant = current_setting('app.tenant', true));

REVOKE ALL ON run_follows FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON run_follows TO mitoshi_app;
