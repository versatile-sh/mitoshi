CREATE FUNCTION audit_is_owner() RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT current_user = pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid = 'audit'::regclass))
$$;

DROP POLICY audit_prune ON audit;
REVOKE DELETE ON audit FROM mitoshi_app;

CREATE POLICY audit_owner ON audit
    USING (audit_is_owner())
    WITH CHECK (audit_is_owner());

CREATE OR REPLACE FUNCTION audit_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('app.audit_prune', true) = 'on' AND audit_is_owner() THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'audit is append-only';
END
$$;

CREATE TABLE audit_head (
    tenant     text        PRIMARY KEY,
    seq        bigint      NOT NULL,
    hash       text        NOT NULL,
    pruned_seq bigint      NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO audit_head (tenant, seq, hash)
SELECT DISTINCT ON (tenant) tenant, id, hash FROM audit ORDER BY tenant, id DESC;

ALTER TABLE audit_head ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_head FOR SELECT
    USING (tenant = current_setting('app.tenant', true));
REVOKE ALL ON audit_head FROM PUBLIC;
GRANT SELECT ON audit_head TO mitoshi_app;

CREATE FUNCTION audit_head_advance() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    INSERT INTO audit_head (tenant, seq, hash) VALUES (NEW.tenant, NEW.id, NEW.hash)
    ON CONFLICT (tenant) DO UPDATE
        SET seq = EXCLUDED.seq, hash = EXCLUDED.hash, updated_at = now()
        WHERE audit_head.seq < EXCLUDED.seq;
    RETURN NULL;
END
$$;
CREATE TRIGGER audit_head_advance AFTER INSERT ON audit
    FOR EACH ROW EXECUTE FUNCTION audit_head_advance();

CREATE FUNCTION audit_prune(cutoff timestamptz) RETURNS bigint LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE
    removed bigint;
BEGIN
    IF cutoff IS NULL OR cutoff > now() - interval '1 day' THEN
        RAISE EXCEPTION 'audit retention floor is one day';
    END IF;
    PERFORM set_config('app.audit_prune', 'on', true);
    WITH gone AS (
        DELETE FROM audit WHERE t < cutoff RETURNING tenant, id
    ), marks AS (
        SELECT tenant, max(id) AS seq FROM gone GROUP BY tenant
    ), moved AS (
        UPDATE audit_head h SET pruned_seq = greatest(h.pruned_seq, m.seq), updated_at = now()
        FROM marks m WHERE h.tenant = m.tenant RETURNING 1
    )
    SELECT count(*) INTO removed FROM gone;
    PERFORM set_config('app.audit_prune', 'off', true);
    RETURN removed;
END
$$;
REVOKE ALL ON FUNCTION audit_prune(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION audit_prune(timestamptz) TO mitoshi_app;
