SELECT set_config('app.tenant', '_system', true);

ALTER TABLE sessions ADD COLUMN provider     text        NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN provider_sid text        NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN opened       timestamptz NOT NULL DEFAULT now();
ALTER TABLE sessions ADD COLUMN hint_enc     bytea;

UPDATE sessions SET provider = data->>'provider' WHERE data ? 'cap' AND data->>'provider' <> 'github';
UPDATE sessions SET opened = (data->>'since')::timestamptz WHERE data ? 'since';

CREATE INDEX sessions_provider_idx ON sessions (provider, provider_sid) WHERE provider <> '';

CREATE TABLE audit_marks (
    stream text        NOT NULL,
    tenant text        NOT NULL,
    seq    bigint      NOT NULL DEFAULT 0,
    hash   text        NOT NULL DEFAULT '',
    at     timestamptz NOT NULL DEFAULT now(),
    note   text        NOT NULL DEFAULT '',
    PRIMARY KEY (stream, tenant)
);

ALTER TABLE audit_marks ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_marks FORCE ROW LEVEL SECURITY;
CREATE POLICY system_only ON audit_marks
    USING (current_setting('app.tenant', true) IN ('_system', '*'))
    WITH CHECK (current_setting('app.tenant', true) IN ('_system', '*'));

REVOKE ALL ON audit_marks FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON audit_marks TO mitoshi_app;

CREATE FUNCTION audit_tails() RETURNS TABLE (tenant text, seq bigint, hash text, pruned_seq bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT h.tenant, h.seq, h.hash, h.pruned_seq FROM audit_head h ORDER BY h.tenant
$$;
REVOKE ALL ON FUNCTION audit_tails() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION audit_tails() TO mitoshi_app;
