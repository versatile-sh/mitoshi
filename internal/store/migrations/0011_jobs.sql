CREATE TABLE jobs (
    id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    queue        text        NOT NULL,
    tenant       text        NOT NULL DEFAULT '_system',
    kind         text        NOT NULL,
    payload      jsonb       NOT NULL DEFAULT '{}',
    dedupe_key   text,
    state        text        NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'dead')),
    priority     integer     NOT NULL DEFAULT 0,
    run_at       timestamptz NOT NULL DEFAULT now(),
    attempts     integer     NOT NULL DEFAULT 0,
    max_attempts integer     NOT NULL CHECK (max_attempts >= 1),
    lease_until  timestamptz,
    locked_by    text,
    last_error   text        NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    finished_at  timestamptz,
    CONSTRAINT jobs_payload_size CHECK (octet_length(payload::text) <= 65536)
);

CREATE UNIQUE INDEX jobs_dedupe_idx ON jobs (queue, dedupe_key)
    WHERE dedupe_key IS NOT NULL AND state IN ('queued', 'running');
CREATE INDEX jobs_ready_idx ON jobs (priority, run_at, id) WHERE state = 'queued';
CREATE INDEX jobs_lease_idx ON jobs (lease_until) WHERE state = 'running';
CREATE INDEX jobs_dead_idx ON jobs (finished_at) WHERE state = 'dead';

ALTER TABLE jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON jobs
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));

GRANT SELECT, INSERT, UPDATE, DELETE ON jobs TO mitoshi_app;
